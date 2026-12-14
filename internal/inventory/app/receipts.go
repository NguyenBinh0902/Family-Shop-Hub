package app

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"familyshop-hub/internal/inventory/domain"
	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/permission"
	"familyshop-hub/internal/platform/tenant"
)

// Page sizes of history lists (backend-go.md §8).
const (
	DefaultPageSize = 20
	MaxPageSize     = 100
)

// ReceiptPage is one page of receipts, newest first. NextCursor is nil on
// the last page.
type ReceiptPage struct {
	Items      []ReceiptView
	NextCursor *uuid.UUID
}

// ReceiveStock records a purchase receipt (UC-12). In one transaction it
// stores the receipt, receives every line into stock with a RECEIPT
// movement (BR-09, BR-37), records the payment in the cashbook (BR-32) and
// marks the store and products as having transactions (BR-04, BR-06,
// BR-08).
//
// The client generates id. Sending the same id again returns the receipt
// already recorded, with created false, and changes nothing (Q7), so a
// retry after a lost response cannot receive the goods twice.
func (s *Service) ReceiveStock(ctx context.Context, scope tenant.Scope, id uuid.UUID, in domain.ReceiptInput) (view ReceiptView, created bool, err error) {
	if err := require(scope, permission.StockReceive); err != nil {
		return ReceiptView{}, false, err
	}
	if err := checkDocumentID(id); err != nil {
		return ReceiptView{}, false, err
	}
	now := s.clock.Now()
	receipt, err := domain.NewPurchaseReceipt(id, scope.HouseholdID, scope.StoreID, scope.UserID, in, now)
	if err != nil {
		return ReceiptView{}, false, err
	}
	err = s.tx.InTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		existing, err := r.Receipts.Get(ctx, scope.HouseholdID, scope.StoreID, id)
		if err == nil {
			view = existing
			return nil
		}
		if !errors.Is(err, ErrNotFound) {
			return err
		}
		if err := s.receive(ctx, r, scope, receipt); err != nil {
			return err
		}
		created = true
		view, err = r.Receipts.Get(ctx, scope.HouseholdID, scope.StoreID, id)
		return err
	})
	if errors.Is(err, ErrDuplicate) {
		// Another request with the same id committed first, while this one
		// waited on the receipt's primary key. Its transaction rolled back;
		// return what the first one recorded.
		created = false
		err = s.tx.InReadTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
			var err error
			view, err = r.Receipts.Get(ctx, scope.HouseholdID, scope.StoreID, id)
			return notFound(err, domain.ErrDocumentIDTaken)
		})
	}
	return view, created, err
}

func (s *Service) receive(ctx context.Context, r Repos, scope tenant.Scope, receipt domain.PurchaseReceipt) error {
	st, err := quantityStore(ctx, r, scope)
	if err != nil {
		return err
	}
	if st.ReadOnly != nil {
		return st.ReadOnly
	}
	rs := receipt.State()
	if err := s.checkReceiptRefs(ctx, r, scope, receipt); err != nil {
		return err
	}
	ids := receipt.ProductIDs()
	levels, err := r.Stock.Lock(ctx, scope.HouseholdID, scope.StoreID, ids, rs.ReceivedAt)
	if err != nil {
		return err
	}
	moves, err := receipt.Apply(levels)
	if err != nil {
		return err
	}
	// The receipt goes first: a concurrent request with the same id waits
	// here and then fails with ErrDuplicate.
	if err := r.Receipts.Create(ctx, receipt); err != nil {
		return err
	}
	if err := r.Stock.AddMovements(ctx, scope.HouseholdID, scope.StoreID, moves); err != nil {
		return err
	}
	if err := r.Stock.Save(ctx, scope.HouseholdID, scope.StoreID, levels, rs.ReceivedAt); err != nil {
		return err
	}
	// A receipt of free goods moves no money, and a cash entry cannot be 0.
	if rs.Total > 0 {
		if err := r.Cash.RecordPurchasePayment(ctx, PurchasePayment{
			HouseholdID: scope.HouseholdID, StoreID: scope.StoreID, ReceiptID: rs.ID, Amount: rs.Total,
			Method: rs.PaymentMethod, AccountID: rs.PaymentAccountID, CreatedBy: scope.UserID,
		}); err != nil {
			return err
		}
	}
	if err := r.Stores.MarkCostingLocked(ctx, scope.HouseholdID, scope.StoreID, rs.ReceivedAt); err != nil {
		return err
	}
	if err := r.Stores.MarkHasTransactions(ctx, scope.HouseholdID, scope.StoreID); err != nil {
		return err
	}
	return r.Products.MarkHaveTransactions(ctx, scope.HouseholdID, scope.StoreID, ids)
}

// checkReceiptRefs checks what the receipt refers to: QUANTITY products of
// the store, a supplier of the household, an active account of the store's
// business entity that suits the payment method (Q23). All problems are
// reported together.
func (s *Service) checkReceiptRefs(ctx context.Context, r Repos, scope tenant.Scope, receipt domain.PurchaseReceipt) error {
	rs := receipt.State()
	var fields []kernel.FieldError
	if rs.SupplierID != nil {
		_, err := r.Suppliers.Get(ctx, scope.HouseholdID, *rs.SupplierID)
		if errors.Is(err, ErrNotFound) {
			fields = append(fields, kernel.FieldError{Field: "supplierId", Message: "Không tìm thấy nhà cung cấp"})
		} else if err != nil {
			return err
		}
	}
	if rs.PaymentAccountID != nil {
		accounts, err := r.Stores.PaymentAccounts(ctx, scope.HouseholdID, scope.StoreID)
		if err != nil {
			return err
		}
		if !hasAccount(accounts, *rs.PaymentAccountID, rs.PaymentMethod) {
			fields = append(fields, kernel.FieldError{Field: "paymentAccountId",
				Message: "Hãy chọn tài khoản hoặc ví đang dùng của chủ thể, đúng hình thức trả tiền"})
		}
	}
	products, err := r.Products.Products(ctx, scope.HouseholdID, scope.StoreID, receipt.ProductIDs())
	if err != nil {
		return err
	}
	for i, l := range rs.Lines {
		p, ok := products[l.ProductID]
		switch {
		case !ok:
			fields = append(fields, kernel.FieldError{Field: fmt.Sprintf("lines[%d].productId", i), Message: "Sản phẩm không thuộc cửa hàng này"})
		case !p.QuantityStock:
			fields = append(fields, kernel.FieldError{Field: fmt.Sprintf("lines[%d].productId", i),
				Message: "Chỉ nhập kho sản phẩm theo dõi tồn theo số lượng"})
		}
	}
	if len(fields) > 0 {
		return kernel.NewValidationError(fields...)
	}
	return nil
}

func hasAccount(accounts []PaymentAccount, id uuid.UUID, method domain.PaymentMethod) bool {
	for _, a := range accounts {
		if a.ID == id {
			return a.Method == method
		}
	}
	return false
}

// seesAllReceipts: staff see only the receipts they made, managers and the
// owner see all of them (Q25).
func seesAllReceipts(scope tenant.Scope) bool { return scope.Role != tenant.RoleStaff }

// Receipts returns a page of the store's receipts, newest first. limit 0
// means DefaultPageSize.
func (s *Service) Receipts(ctx context.Context, scope tenant.Scope, before *uuid.UUID, limit int) (ReceiptPage, error) {
	if err := require(scope, permission.StockReceive); err != nil {
		return ReceiptPage{}, err
	}
	if limit == 0 {
		limit = DefaultPageSize
	}
	if limit < 1 || limit > MaxPageSize {
		return ReceiptPage{}, kernel.NewValidationError(kernel.FieldError{
			Field: "limit", Message: fmt.Sprintf("Từ 1 đến %d", MaxPageSize)})
	}
	f := ReceiptFilter{Before: before, Limit: limit + 1} // one more tells whether a next page exists
	if !seesAllReceipts(scope) {
		f.CreatedBy = &scope.UserID
	}
	var page ReceiptPage
	err := s.tx.InReadTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		if _, err := quantityStore(ctx, r, scope); err != nil {
			return err
		}
		items, err := r.Receipts.List(ctx, scope.HouseholdID, scope.StoreID, f)
		if err != nil {
			return err
		}
		if len(items) > limit {
			items = items[:limit]
			next := items[limit-1].ID
			page.NextCursor = &next
		}
		page.Items = items
		return nil
	})
	return page, err
}

// Receipt returns one receipt with its lines. Staff only find their own.
func (s *Service) Receipt(ctx context.Context, scope tenant.Scope, id uuid.UUID) (ReceiptView, error) {
	if err := require(scope, permission.StockReceive); err != nil {
		return ReceiptView{}, err
	}
	var view ReceiptView
	err := s.tx.InReadTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		if _, err := quantityStore(ctx, r, scope); err != nil {
			return err
		}
		var err error
		view, err = r.Receipts.Get(ctx, scope.HouseholdID, scope.StoreID, id)
		if err == nil && !seesAllReceipts(scope) && view.CreatedBy != scope.UserID {
			err = ErrNotFound
		}
		return notFound(err, domain.ErrReceiptNotFound)
	})
	return view, err
}
