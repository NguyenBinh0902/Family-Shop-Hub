package postgres

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"familyshop-hub/internal/inventory/adapter/postgres/sqlcgen"
	"familyshop-hub/internal/inventory/app"
	"familyshop-hub/internal/inventory/domain"
	"familyshop-hub/internal/kernel"
)

// Receipts stores purchase receipts.
type Receipts struct{ q *sqlcgen.Queries }

// NewReceipts returns Receipts on a transaction.
func NewReceipts(tx pgx.Tx) Receipts { return Receipts{sqlcgen.New(tx)} }

// Create implements app.ReceiptRepository.
func (r Receipts) Create(ctx context.Context, receipt domain.PurchaseReceipt) error {
	s := receipt.State()
	if err := r.q.InsertPurchaseReceipt(ctx, sqlcgen.InsertPurchaseReceiptParams{
		ID: s.ID, HouseholdID: s.HouseholdID, StoreID: s.StoreID, SupplierID: s.SupplierID, ReceivedAt: s.ReceivedAt,
		CreatedBy: s.CreatedBy, Note: s.Note, Total: int64(s.Total), PaymentMethod: paymentCode[s.PaymentMethod],
		PaymentAccountID: s.PaymentAccountID,
	}); err != nil {
		return wrap("insert purchase receipt", err)
	}
	p := sqlcgen.InsertPurchaseReceiptLinesParams{HouseholdID: s.HouseholdID, StoreID: s.StoreID, ReceiptID: s.ID}
	for _, l := range s.Lines {
		p.LineNos = append(p.LineNos, int32(l.LineNo)) //nolint:gosec // at most 200 lines
		p.ProductIds = append(p.ProductIds, l.ProductID)
		p.Quantities = append(p.Quantities, int64(l.Quantity))
		p.UnitCosts = append(p.UnitCosts, int64(l.UnitCost))
		p.LineTotals = append(p.LineTotals, int64(l.LineTotal))
	}
	return wrap("insert purchase receipt lines", r.q.InsertPurchaseReceiptLines(ctx, p))
}

// receiptHeader has the columns of both GetPurchaseReceiptRow and
// ListPurchaseReceiptsRow, in the same order, so either converts to it.
type receiptHeader struct {
	ID               uuid.UUID
	HouseholdID      uuid.UUID
	StoreID          uuid.UUID
	SupplierID       *uuid.UUID
	ReceivedAt       time.Time
	CreatedBy        uuid.UUID
	Note             string
	Total            int64
	PaymentMethod    string
	PaymentAccountID *uuid.UUID
	SupplierName     *string
}

func toView(h receiptHeader) (app.ReceiptView, error) {
	method, err := decode(paymentCode, h.PaymentMethod)
	if err != nil {
		return app.ReceiptView{}, err
	}
	return app.ReceiptView{
		ReceiptState: domain.ReceiptState{
			ID: h.ID, HouseholdID: h.HouseholdID, StoreID: h.StoreID, SupplierID: h.SupplierID, ReceivedAt: h.ReceivedAt,
			CreatedBy: h.CreatedBy, Note: h.Note, Total: kernel.Money(h.Total), PaymentMethod: method,
			PaymentAccountID: h.PaymentAccountID,
		},
		SupplierName: value(h.SupplierName),
	}, nil
}

// Get implements app.ReceiptRepository.
func (r Receipts) Get(ctx context.Context, householdID, storeID, id uuid.UUID) (app.ReceiptView, error) {
	row, err := r.q.GetPurchaseReceipt(ctx, sqlcgen.GetPurchaseReceiptParams{HouseholdID: householdID, StoreID: storeID, ID: id})
	if err != nil {
		return app.ReceiptView{}, wrap("get purchase receipt", err)
	}
	view, err := toView(receiptHeader(row))
	if err != nil {
		return app.ReceiptView{}, err
	}
	lines, err := r.q.ListPurchaseReceiptLines(ctx, sqlcgen.ListPurchaseReceiptLinesParams{
		HouseholdID: householdID, StoreID: storeID, ReceiptID: id,
	})
	if err != nil {
		return app.ReceiptView{}, wrap("list purchase receipt lines", err)
	}
	// UC-13: the units each line brought in, by serial.
	units, err := r.q.ListReceiptUnits(ctx, sqlcgen.ListReceiptUnitsParams{HouseholdID: householdID, StoreID: storeID, ReceiptID: id})
	if err != nil {
		return app.ReceiptView{}, wrap("list receipt units", err)
	}
	byProduct := map[uuid.UUID][]domain.ReceiptSerial{}
	for _, u := range units {
		byProduct[u.ProductID] = append(byProduct[u.ProductID], domain.ReceiptSerial{
			Serial: kernel.Serial(u.Serial), UnitCost: kernel.Money(u.UnitCost)})
	}
	for _, l := range lines {
		view.Lines = append(view.Lines, domain.ReceiptLine{
			LineNo: int(l.LineNo), ProductID: l.ProductID, Quantity: kernel.Quantity(l.Quantity),
			UnitCost: kernel.Money(l.UnitCost), LineTotal: kernel.Money(l.LineTotal), Serials: byProduct[l.ProductID],
		})
		view.Products = append(view.Products, app.LineProduct{Name: l.ProductName, Unit: l.Unit})
	}
	return view, nil
}

// List implements app.ReceiptRepository.
func (r Receipts) List(ctx context.Context, householdID, storeID uuid.UUID, f app.ReceiptFilter) ([]app.ReceiptView, error) {
	rows, err := r.q.ListPurchaseReceipts(ctx, sqlcgen.ListPurchaseReceiptsParams{
		HouseholdID: householdID, StoreID: storeID, CreatedBy: f.CreatedBy, Before: f.Before,
		RowLimit: int32(f.Limit), //nolint:gosec // the use case caps it at 101
	})
	if err != nil {
		return nil, wrap("list purchase receipts", err)
	}
	out := make([]app.ReceiptView, 0, len(rows))
	for _, row := range rows {
		view, err := toView(receiptHeader(row))
		if err != nil {
			return nil, err
		}
		out = append(out, view)
	}
	return out, nil
}
