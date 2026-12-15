package app

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"familyshop-hub/internal/inventory/domain"
	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/audit"
	"familyshop-hub/internal/platform/permission"
	"familyshop-hub/internal/platform/tenant"
)

// CountInput is a confirmed count form: a reason and the counted lines.
type CountInput struct {
	Reason string
	Lines  []domain.CountLineInput
}

// CountStock records a stock count (UC-14). Each line carries the stock the
// user saw when the count was opened; if any stock moved since, nothing is
// written and the error is STOCK_CHANGED with the current stock of those
// lines (Q6). Otherwise, in one transaction, it sets every stock to its
// count, adds an ADJUSTMENT movement for each line that differs (BR-37),
// records the reason in the audit log (BR-26) and marks the store and the
// products as having transactions (BR-08, Q20).
//
// Like ReceiveStock it is idempotent by the client's id (Q7).
func (s *Service) CountStock(ctx context.Context, scope tenant.Scope, id uuid.UUID, in CountInput) (view StockCountView, created bool, err error) {
	if err := require(scope, permission.StockAdjust); err != nil {
		return StockCountView{}, false, err
	}
	if err := checkDocumentID(id); err != nil {
		return StockCountView{}, false, err
	}
	draft, err := domain.NewCountDraft(id, scope.HouseholdID, scope.StoreID, scope.UserID, in.Reason, in.Lines)
	if err != nil {
		return StockCountView{}, false, err
	}
	err = s.tx.InTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		existing, err := r.Counts.Get(ctx, scope.HouseholdID, scope.StoreID, id)
		if err == nil {
			view = existing
			return nil
		}
		if !errors.Is(err, ErrNotFound) {
			return err
		}
		if err := s.count(ctx, r, scope, draft); err != nil {
			return err
		}
		created = true
		view, err = r.Counts.Get(ctx, scope.HouseholdID, scope.StoreID, id)
		return err
	})
	if errors.Is(err, ErrDuplicate) {
		// A request with the same id committed first; see ReceiveStock.
		created = false
		err = s.tx.InReadTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
			var err error
			view, err = r.Counts.Get(ctx, scope.HouseholdID, scope.StoreID, id)
			return notFound(err, domain.ErrDocumentIDTaken)
		})
	}
	return view, created, err
}

// countAudit is one line of the audit entry of a count: only lines that
// changed the stock are listed.
type countAudit struct {
	ProductID  uuid.UUID `json:"productId"`
	SystemQty  string    `json:"systemQty"`
	CountedQty string    `json:"countedQty"`
	Delta      string    `json:"delta"`
}

func (s *Service) count(ctx context.Context, r Repos, scope tenant.Scope, draft domain.CountDraft) error {
	st, err := quantityStore(ctx, r, scope)
	if err != nil {
		return err
	}
	if st.ReadOnly != nil {
		return st.ReadOnly
	}
	ids := draft.ProductIDs()
	if err := checkCountProducts(ctx, r, scope, ids); err != nil {
		return err
	}
	now := s.clock.Now()
	levels, err := r.Stock.Lock(ctx, scope.HouseholdID, scope.StoreID, ids, now)
	if err != nil {
		return err
	}
	// Q7: a concurrent request with the same id may have waited on the lock
	// above while the first one recorded the count and moved the stock.
	// Comparing with the stock it saw would then answer STOCK_CHANGED, so
	// look for the id again first: each statement of a READ COMMITTED
	// transaction sees what committed before it started.
	if _, err := r.Counts.Get(ctx, scope.HouseholdID, scope.StoreID, draft.ID()); err == nil {
		return ErrDuplicate
	} else if !errors.Is(err, ErrNotFound) {
		return err
	}
	count, moves, err := draft.Confirm(levels, now)
	if err != nil {
		return err
	}
	// The count goes before the stock changes: two requests that reach this
	// point together collide on the primary key, and the loser gets
	// ErrDuplicate.
	if err := r.Counts.Create(ctx, count); err != nil {
		return err
	}
	if err := r.Stock.AddMovements(ctx, scope.HouseholdID, scope.StoreID, moves); err != nil {
		return err
	}
	if err := r.Stock.Save(ctx, scope.HouseholdID, scope.StoreID, levels, now); err != nil {
		return err
	}
	cs := count.State()
	changed := []countAudit{}
	for _, l := range cs.Lines {
		if l.Delta != 0 {
			changed = append(changed, countAudit{ProductID: l.ProductID, SystemQty: l.SystemQty.String(),
				CountedQty: l.CountedQty.String(), Delta: l.Delta.String()})
		}
	}
	if err := r.Audit.Record(ctx, audit.Entry{
		HouseholdID: scope.HouseholdID, StoreID: scope.StoreID, ActorID: scope.UserID,
		Action: "stock_count.confirmed", TargetType: "stock_count", TargetID: cs.ID,
		After: map[string]any{"lines": changed}, Reason: cs.Reason,
	}); err != nil {
		return err
	}
	// A count is a stock transaction even when nothing differed: its lines
	// refer to the products, which can no longer be deleted (Q20, BR-06).
	if err := r.Stores.MarkCostingLocked(ctx, scope.HouseholdID, scope.StoreID, now); err != nil {
		return err
	}
	if err := r.Stores.MarkHasTransactions(ctx, scope.HouseholdID, scope.StoreID); err != nil {
		return err
	}
	return r.Products.MarkHaveTransactions(ctx, scope.HouseholdID, scope.StoreID, ids)
}

// checkCountProducts accepts QUANTITY products of the store, on sale or
// not: discontinued goods may still be on the shelf.
func checkCountProducts(ctx context.Context, r Repos, scope tenant.Scope, ids []uuid.UUID) error {
	products, err := r.Products.Products(ctx, scope.HouseholdID, scope.StoreID, ids)
	if err != nil {
		return err
	}
	var fields []kernel.FieldError
	for i, id := range ids {
		p, ok := products[id]
		switch {
		case !ok:
			fields = append(fields, kernel.FieldError{Field: fmt.Sprintf("lines[%d].productId", i), Message: "Sản phẩm không thuộc cửa hàng này"})
		case !p.QuantityStock:
			fields = append(fields, kernel.FieldError{Field: fmt.Sprintf("lines[%d].productId", i),
				Message: "Chỉ kiểm kê sản phẩm theo dõi tồn theo số lượng"})
		}
	}
	if len(fields) > 0 {
		return kernel.NewValidationError(fields...)
	}
	return nil
}

// StockCountPage is one page of stock counts, newest first.
type StockCountPage = Page[StockCountView]

// StockCounts returns a page of the store's counts, newest first.
func (s *Service) StockCounts(ctx context.Context, scope tenant.Scope, before *uuid.UUID, limit int) (StockCountPage, error) {
	if err := require(scope, permission.StockAdjust); err != nil {
		return StockCountPage{}, err
	}
	limit, err := pageLimit(limit)
	if err != nil {
		return StockCountPage{}, err
	}
	var page StockCountPage
	err = s.tx.InReadTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		if _, err := quantityStore(ctx, r, scope); err != nil {
			return err
		}
		items, err := r.Counts.List(ctx, scope.HouseholdID, scope.StoreID, before, limit+1)
		page = cutPage(items, limit, func(v StockCountView) uuid.UUID { return v.ID })
		return err
	})
	return page, err
}

// StockCount returns one count with its lines.
func (s *Service) StockCount(ctx context.Context, scope tenant.Scope, id uuid.UUID) (StockCountView, error) {
	if err := require(scope, permission.StockAdjust); err != nil {
		return StockCountView{}, err
	}
	var view StockCountView
	err := s.tx.InReadTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		if _, err := quantityStore(ctx, r, scope); err != nil {
			return err
		}
		var err error
		view, err = r.Counts.Get(ctx, scope.HouseholdID, scope.StoreID, id)
		return notFound(err, domain.ErrStockCountNotFound)
	})
	return view, err
}
