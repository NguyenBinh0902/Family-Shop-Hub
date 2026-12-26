package app

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"familyshop-hub/internal/cashbook/domain"
	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/audit"
	"familyshop-hub/internal/platform/tenant"
)

func (s *Service) author(scope tenant.Scope) domain.Author {
	return domain.Author{HouseholdID: scope.HouseholdID, StoreID: scope.StoreID, UserID: scope.UserID, Now: s.clock.Now()}
}

// CreateEntry records a manual cash entry (UC-26). It returns created =
// false when the entry was already recorded with this id and the same
// content (BR-17).
func (s *Service) CreateEntry(ctx context.Context, scope tenant.Scope, id uuid.UUID, in domain.ManualEntryInput) (view EntryView, created bool, err error) {
	if err := require(scope); err != nil {
		return EntryView{}, false, err
	}
	if err := checkDocumentID(id); err != nil {
		return EntryView{}, false, err
	}
	entry, err := domain.NewManualEntry(id, in, s.author(scope))
	if err != nil {
		return EntryView{}, false, err
	}
	err = s.tx.InTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		existing, err := storedEntry(ctx, r, scope, entry)
		if err == nil {
			view = existing
			return nil
		}
		if !errors.Is(err, ErrNotFound) {
			return err
		}
		if err := writableStore(ctx, r, scope); err != nil {
			return err
		}
		accounts, err := r.Stores.PaymentAccounts(ctx, scope.HouseholdID, scope.StoreID)
		if err != nil {
			return err
		}
		if err := checkAccount(entry.Method, entry.AccountID, accounts); err != nil {
			return err
		}
		if err := r.Entries.Insert(ctx, entry); err != nil {
			return err
		}
		if view, err = r.Entries.Get(ctx, scope.HouseholdID, scope.StoreID, id); err != nil {
			return err
		}
		created = true
		return nil
	})
	if errors.Is(err, ErrDuplicate) {
		// Another request with the same id committed first; this one's
		// transaction rolled back. Answer with what the first recorded.
		created = false
		err = s.tx.InReadTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
			var err error
			view, err = storedEntry(ctx, r, scope, entry)
			return notFound(err, domain.ErrDocumentIDTaken)
		})
	}
	if err != nil {
		return EntryView{}, false, err
	}
	return view, created, nil
}

// storedEntry returns the entry already recorded at the store with the
// sent entry's id, or ErrNotFound.
func storedEntry(ctx context.Context, r Repos, scope tenant.Scope, sent domain.Entry) (EntryView, error) {
	v, err := r.Entries.Get(ctx, scope.HouseholdID, scope.StoreID, sent.ID)
	if err != nil {
		return EntryView{}, err
	}
	if err := v.CheckResend(sent); err != nil {
		return EntryView{}, err
	}
	return v, nil
}

// checkAccount checks where a transfer or e-wallet payment went, as for
// orders (M4 plan Q4): an active account of the method's kind, required
// when the business entity has one.
func checkAccount(m domain.Method, accountID *uuid.UUID, accounts []PaymentAccount) error {
	has := false // cash matches no account, and the form refused one with it
	for _, a := range accounts {
		if a.Method != m {
			continue
		}
		has = true
		if accountID != nil && a.ID == *accountID {
			return nil
		}
	}
	switch {
	case accountID == nil && has:
		return kernel.NewValidationError(kernel.FieldError{Field: "accountId", Message: "Hãy chọn tài khoản"})
	case accountID == nil:
		return nil
	default:
		return kernel.NewValidationError(kernel.FieldError{Field: "accountId", Message: "Tài khoản không còn dùng hoặc không đúng hình thức"})
	}
}

// EntryDetail is an entry with its adjustments.
type EntryDetail struct {
	Entry       EntryView
	Adjustments []EntryView // oldest first
	Total       kernel.Money
	Adjustable  bool
}

func detail(ctx context.Context, r Repos, scope tenant.Scope, id uuid.UUID) (EntryDetail, error) {
	v, err := r.Entries.Get(ctx, scope.HouseholdID, scope.StoreID, id)
	if err != nil {
		return EntryDetail{}, err
	}
	d := EntryDetail{Entry: v, Total: v.Amount, Adjustable: v.Adjustable()}
	if d.Adjustments, err = r.Entries.Adjustments(ctx, scope.HouseholdID, scope.StoreID, id); err != nil {
		return EntryDetail{}, err
	}
	for _, a := range d.Adjustments {
		d.Total += a.Amount
	}
	return d, nil
}

// Entry returns an entry of the store with its adjustments.
func (s *Service) Entry(ctx context.Context, scope tenant.Scope, id uuid.UUID) (EntryDetail, error) {
	if err := require(scope); err != nil {
		return EntryDetail{}, err
	}
	var d EntryDetail
	err := s.tx.InReadTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		if _, err := cashStore(ctx, r, scope); err != nil {
			return err
		}
		var err error
		d, err = detail(ctx, r, scope, id)
		return notFound(err, domain.ErrEntryNotFound)
	})
	return d, err
}

// AdjustEntry corrects a manual entry by a signed amount, for a reason
// (UC-26, M5 plan Q4): the entry keeps its amount (BR-23), the adjustment
// carries the difference, and the change goes to the audit log (BR-26). It
// returns the entry with all its adjustments, and created = false when the
// adjustment was already recorded with this id (BR-17).
func (s *Service) AdjustEntry(ctx context.Context, scope tenant.Scope, entryID, id uuid.UUID, in domain.AdjustmentInput) (d EntryDetail, created bool, err error) {
	if err := require(scope); err != nil {
		return EntryDetail{}, false, err
	}
	if err := checkDocumentID(id); err != nil {
		return EntryDetail{}, false, err
	}
	by := s.author(scope)
	err = s.tx.InTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		existing, err := storedAdjustment(ctx, r, scope, entryID, id, in)
		if err == nil {
			d = existing
			return nil
		}
		if !errors.Is(err, ErrNotFound) {
			return err
		}
		if err := writableStore(ctx, r, scope); err != nil {
			return err
		}
		// Locking the entry queues its adjustments, so each sees the ones
		// before it when checking the sum stays at or above zero. A second
		// request with the same id waits here too, and checking again once
		// it goes on answers it with the first (BR-17).
		original, err := r.Entries.Lock(ctx, scope.HouseholdID, scope.StoreID, entryID)
		if err != nil {
			return notFound(err, domain.ErrEntryNotFound)
		}
		if _, err := r.Entries.Get(ctx, scope.HouseholdID, scope.StoreID, id); err == nil {
			return ErrDuplicate
		} else if !errors.Is(err, ErrNotFound) {
			return err
		}
		views, err := r.Entries.Adjustments(ctx, scope.HouseholdID, scope.StoreID, entryID)
		if err != nil {
			return err
		}
		earlier := make([]domain.Entry, len(views))
		before := original.Amount
		for i, v := range views {
			earlier[i] = v.Entry
			before += v.Amount
		}
		adjustment, err := domain.Adjust(id, original, earlier, in, by)
		if err != nil {
			return err
		}
		if err := r.Entries.Insert(ctx, adjustment); err != nil {
			return err
		}
		if err := r.Audit.Record(ctx, audit.Entry{
			HouseholdID: scope.HouseholdID, StoreID: scope.StoreID, ActorID: scope.UserID,
			Action: "cash_entry.adjusted", TargetType: "cash_entry", TargetID: entryID,
			Before: map[string]any{"total": before},
			After:  map[string]any{"total": before + adjustment.Amount, "adjustmentId": id, "amount": adjustment.Amount},
			Reason: adjustment.Note,
		}); err != nil {
			return err
		}
		if d, err = detail(ctx, r, scope, entryID); err != nil {
			return err
		}
		created = true
		return nil
	})
	if errors.Is(err, ErrDuplicate) {
		created = false
		err = s.tx.InReadTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
			var err error
			d, err = storedAdjustment(ctx, r, scope, entryID, id, in)
			return notFound(err, domain.ErrDocumentIDTaken)
		})
	}
	if err != nil {
		return EntryDetail{}, false, err
	}
	return d, created, nil
}

// storedAdjustment returns the entry with its adjustments when an
// adjustment with id is already recorded at the store, or ErrNotFound.
func storedAdjustment(ctx context.Context, r Repos, scope tenant.Scope, entryID, id uuid.UUID, in domain.AdjustmentInput) (EntryDetail, error) {
	stored, err := r.Entries.Get(ctx, scope.HouseholdID, scope.StoreID, id)
	if err != nil {
		return EntryDetail{}, err
	}
	original, err := r.Entries.Get(ctx, scope.HouseholdID, scope.StoreID, entryID)
	if errors.Is(err, ErrNotFound) {
		return EntryDetail{}, domain.ErrDocumentIDTaken // the id is taken, by something else
	}
	if err != nil {
		return EntryDetail{}, err
	}
	if err := domain.CheckAdjustmentResend(stored.Entry, original.Entry, in); err != nil {
		return EntryDetail{}, err
	}
	return detail(ctx, r, scope, entryID)
}

// BookQuery selects a page of the cash book. Nil dates mean the first of
// this month and today, in Vietnam.
type BookQuery struct {
	From, To *kernel.Date
	Category *string
	Cursor   *uuid.UUID
	Limit    int
}

// Book is a page of the cash book with the totals of its range.
type Book struct {
	From, To kernel.Date
	Totals
	Page[EntryView]
}

// Book returns the store's cash book over a range of days, newest first,
// with what came in and went out over the whole range (UC-26, M5 plan Q12).
func (s *Service) Book(ctx context.Context, scope tenant.Scope, q BookQuery) (Book, error) {
	if err := require(scope); err != nil {
		return Book{}, err
	}
	limit, err := pageLimit(q.Limit)
	if err != nil {
		return Book{}, err
	}
	today := kernel.BusinessDate(s.clock.Now())
	f := BookFilter{From: kernel.Date{Year: today.Year, Month: today.Month, Day: 1}, To: today, Before: q.Cursor, Limit: limit + 1}
	if q.From != nil {
		f.From = *q.From
	}
	if q.To != nil {
		f.To = *q.To
	}
	var fields []kernel.FieldError
	if f.From.Compare(f.To) > 0 {
		fields = append(fields, kernel.FieldError{Field: "from", Message: "Từ ngày phải trước đến ngày"})
	}
	if q.Category != nil {
		c := domain.Category(*q.Category)
		if !c.Valid() {
			fields = append(fields, kernel.FieldError{Field: "category", Message: "Danh mục không hợp lệ"})
		}
		f.Category = &c
	}
	if fields != nil {
		return Book{}, kernel.NewValidationError(fields...)
	}
	b := Book{From: f.From, To: f.To}
	err = s.tx.InReadTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		if _, err := cashStore(ctx, r, scope); err != nil {
			return err
		}
		items, err := r.Entries.List(ctx, scope.HouseholdID, scope.StoreID, f)
		if err != nil {
			return err
		}
		b.Page = cutPage(items, limit, func(v EntryView) uuid.UUID { return v.ID })
		b.Totals, err = r.Entries.Totals(ctx, scope.HouseholdID, scope.StoreID, f)
		return err
	})
	return b, err
}
