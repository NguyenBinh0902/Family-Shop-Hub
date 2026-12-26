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

// ReceiptPage is one page of receipts, newest first.
type ReceiptPage = Page[ReceiptView]

// ReceiveStock records a purchase receipt (UC-12, UC-13). In one
// transaction it stores the receipt, receives every quantity line into
// stock and every serial unit as a unit in stock, each with a RECEIPT
// movement (BR-09, BR-37), records the payment in the cashbook (BR-32) and
// marks the store and products as having transactions (BR-04, BR-06,
// BR-08). A serial already in the household's stock is BR-11, and nothing
// is recorded.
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
	st, err := stockStore(ctx, r, scope)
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
	if err := checkSerialsFree(ctx, r, scope, receipt); err != nil {
		return err
	}
	ids := receipt.ProductIDs()
	levels := map[uuid.UUID]*domain.StockLevel{}
	if qids := receipt.QuantityProductIDs(); len(qids) > 0 {
		if levels, err = r.Stock.Lock(ctx, scope.HouseholdID, scope.StoreID, qids, rs.ReceivedAt); err != nil {
			return err
		}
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
	units, unitMoves := receipt.SerialUnits()
	if len(units) > 0 {
		// The unique index waits for a receipt of the same serial being
		// written at the same time, then refuses this one (BR-11).
		if err := r.Serials.Insert(ctx, units); errors.Is(err, ErrSerialTaken) {
			return domain.ErrSerialTaken
		} else if err != nil {
			return err
		}
	}
	if err := r.Stock.AddMovements(ctx, scope.HouseholdID, scope.StoreID, append(moves, unitMoves...)); err != nil {
		return err
	}
	if len(levels) > 0 {
		if err := r.Stock.Save(ctx, scope.HouseholdID, scope.StoreID, levels, rs.ReceivedAt); err != nil {
			return err
		}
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

// checkReceiptRefs checks what the receipt refers to: products of the
// store that keep stock, a quantity line for a QUANTITY product and units
// for a SERIAL one (UC-13), a supplier of the household, an active account
// of the store's business entity that suits the payment method (Q23). All
// problems are reported together.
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
		case !p.QuantityStock && !p.SerialStock:
			fields = append(fields, kernel.FieldError{Field: fmt.Sprintf("lines[%d].productId", i),
				Message: "Chỉ nhập kho sản phẩm có theo dõi tồn"})
		case p.SerialStock && !l.IsSerial():
			fields = append(fields, kernel.FieldError{Field: fmt.Sprintf("lines[%d].serials", i),
				Message: "Hàng có số serial nhập theo từng máy (IMEI/số khung)"})
		case p.QuantityStock && l.IsSerial():
			fields = append(fields, kernel.FieldError{Field: fmt.Sprintf("lines[%d].serials", i),
				Message: "Sản phẩm này nhập theo số lượng, không theo serial"})
		}
	}
	if len(fields) > 0 {
		return kernel.NewValidationError(fields...)
	}
	return nil
}

// checkSerialsFree refuses serials already in the household's stock, at
// this store or another (BR-11), naming each one. A serial sold before may
// come in again (UC-13).
func checkSerialsFree(ctx context.Context, r Repos, scope tenant.Scope, receipt domain.PurchaseReceipt) error {
	var serials []kernel.Serial
	for _, l := range receipt.State().Lines {
		for _, s := range l.Serials {
			serials = append(serials, s.Serial)
		}
	}
	if len(serials) == 0 {
		return nil
	}
	matches, err := r.Serials.Find(ctx, scope.HouseholdID, serials)
	if err != nil {
		return err
	}
	live := map[kernel.Serial]bool{}
	for _, m := range matches {
		if m.Status == domain.SerialInStock || m.Status == domain.SerialReserved {
			live[m.Serial] = true
		}
	}
	var fields []kernel.FieldError
	for i, l := range receipt.State().Lines {
		for j, s := range l.Serials {
			if live[s.Serial] {
				fields = append(fields, kernel.FieldError{Field: fmt.Sprintf("lines[%d].serials[%d].serial", i, j),
					Message: "Máy " + s.Serial.String() + " đang có trong kho"})
			}
		}
	}
	if fields != nil {
		return domain.ErrSerialTaken.WithFields(fields...)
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
	limit, err := pageLimit(limit)
	if err != nil {
		return ReceiptPage{}, err
	}
	f := ReceiptFilter{Before: before, Limit: limit + 1} // one more tells whether a next page exists
	if !seesAllReceipts(scope) {
		f.CreatedBy = &scope.UserID
	}
	var page ReceiptPage
	err = s.tx.InReadTx(ctx, scope.HouseholdID, func(ctx context.Context, r Repos) error {
		if _, err := stockStore(ctx, r, scope); err != nil {
			return err
		}
		items, err := r.Receipts.List(ctx, scope.HouseholdID, scope.StoreID, f)
		page = cutPage(items, limit, func(v ReceiptView) uuid.UUID { return v.ID })
		return err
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
		if _, err := stockStore(ctx, r, scope); err != nil {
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
