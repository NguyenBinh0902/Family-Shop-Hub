package postgres

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"familyshop-hub/internal/catalog/adapter/postgres/sqlcgen"
	"familyshop-hub/internal/catalog/app"
	"familyshop-hub/internal/catalog/domain"
	"familyshop-hub/internal/kernel"
)

// Products implements app.ProductRepository.
type Products struct{ q *sqlcgen.Queries }

// NewProducts returns the product repository on tx.
func NewProducts(tx pgx.Tx) Products { return Products{sqlcgen.New(tx)} }

// Codes as stored in the database (CHECK constraints in 0006).
var (
	trackingCode = map[domain.StockTracking]string{
		domain.StockTrackingNone: "NONE", domain.StockTrackingQuantity: "QUANTITY", domain.StockTrackingSerial: "SERIAL",
	}
	statusCode = map[domain.ProductStatus]string{
		domain.ProductStatusActive: "ACTIVE", domain.ProductStatusDiscontinued: "DISCONTINUED",
	}
)

// decode finds the key of code in m, or reports an unknown database value.
func decode[K comparable](m map[K]string, code, what string) (K, error) {
	for k, c := range m {
		if c == code {
			return k, nil
		}
	}
	var zero K
	return zero, fmt.Errorf("unknown %s %q in database", what, code)
}

func toProduct(row sqlcgen.Product) (domain.Product, error) {
	tracking, err := decode(trackingCode, row.StockTracking, "stock tracking")
	if err != nil {
		return domain.Product{}, err
	}
	status, err := decode(statusCode, row.Status, "product status")
	if err != nil {
		return domain.Product{}, err
	}
	var attrs domain.Attributes
	if err := json.Unmarshal(row.Attributes, &attrs); err != nil {
		return domain.Product{}, fmt.Errorf("product %s attributes: %w", row.ID, err)
	}
	info := domain.ProductInfo{
		CategoryID: row.CategoryID, Name: row.Name, SKU: value(row.Sku), Unit: row.Unit,
		SellPrice: kernel.Money(row.SellPrice), IsSellable: row.IsSellable, Attributes: attrs,
	}
	if row.MinStock != nil {
		q := kernel.Quantity(*row.MinStock)
		info.MinStock = &q
	}
	if row.WarrantyMonths != nil {
		m := int(*row.WarrantyMonths)
		info.WarrantyMonths = &m
	}
	return domain.RestoreProduct(domain.ProductState{
		ID: row.ID, HouseholdID: row.HouseholdID, StoreID: row.StoreID, Info: info, StockTracking: tracking,
		Status: status, HasTransactions: row.HasTransactions, CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}), nil
}

// columns converts the editable fields to their column values.
func columns(i domain.ProductInfo) (minStock *int64, warranty *int32, attrs []byte, err error) {
	if i.MinStock != nil {
		v := int64(*i.MinStock)
		minStock = &v
	}
	if i.WarrantyMonths != nil {
		v := int32(*i.WarrantyMonths) // 0 to 120 (BR-12)
		warranty = &v
	}
	if i.Attributes == nil {
		i.Attributes = domain.Attributes{}
	}
	attrs, err = json.Marshal(i.Attributes)
	return minStock, warranty, attrs, err
}

// Create implements app.ProductRepository.
func (r Products) Create(ctx context.Context, p domain.Product) error {
	s := p.State()
	minStock, warranty, attrs, err := columns(s.Info)
	if err != nil {
		return err
	}
	return wrap("create product", r.q.CreateProduct(ctx, sqlcgen.CreateProductParams{
		ID: s.ID, HouseholdID: s.HouseholdID, StoreID: s.StoreID, CategoryID: s.Info.CategoryID, Name: s.Info.Name,
		Sku: nullable(s.Info.SKU), Unit: s.Info.Unit, SellPrice: int64(s.Info.SellPrice), IsSellable: s.Info.IsSellable,
		StockTracking: trackingCode[s.StockTracking], MinStock: minStock, WarrantyMonths: warranty, Attributes: attrs,
		Status:          statusCode[s.Status],
		HasTransactions: s.HasTransactions, CreatedAt: s.CreatedAt, UpdatedAt: s.UpdatedAt,
	}))
}

// Get implements app.ProductRepository.
func (r Products) Get(ctx context.Context, householdID, storeID, id uuid.UUID) (domain.Product, error) {
	row, err := r.q.GetProduct(ctx, sqlcgen.GetProductParams{HouseholdID: householdID, StoreID: storeID, ID: id})
	if err != nil {
		return domain.Product{}, wrap("get product", err)
	}
	return toProduct(row)
}

// GetMany implements app.ProductRepository.
func (r Products) GetMany(ctx context.Context, householdID, storeID uuid.UUID, ids []uuid.UUID) ([]domain.Product, error) {
	rows, err := r.q.GetProductsByIDs(ctx, sqlcgen.GetProductsByIDsParams{HouseholdID: householdID, StoreID: storeID, Ids: ids})
	if err != nil {
		return nil, wrap("get products", err)
	}
	out := make([]domain.Product, 0, len(rows))
	for _, row := range rows {
		p, err := toProduct(row)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

// GetForUpdate implements app.ProductRepository.
func (r Products) GetForUpdate(ctx context.Context, householdID, storeID, id uuid.UUID) (domain.Product, error) {
	row, err := r.q.GetProductForUpdate(ctx, sqlcgen.GetProductForUpdateParams{HouseholdID: householdID, StoreID: storeID, ID: id})
	if err != nil {
		return domain.Product{}, wrap("lock product", err)
	}
	return toProduct(row)
}

// List implements app.ProductRepository.
func (r Products) List(ctx context.Context, householdID, storeID uuid.UUID, f app.ProductFilter) ([]domain.Product, error) {
	params := sqlcgen.ListProductsParams{
		HouseholdID: householdID, StoreID: storeID, CategoryID: f.CategoryID,
		Uncategorised: f.Uncategorised, IsSellable: f.IsSellable, Q: nullable(f.Query),
	}
	if f.Status != nil {
		params.Status = nullable(statusCode[*f.Status])
	}
	if f.StockTracking != nil {
		params.StockTracking = nullable(trackingCode[*f.StockTracking])
	}
	rows, err := r.q.ListProducts(ctx, params)
	if err != nil {
		return nil, wrap("list products", err)
	}
	out := make([]domain.Product, 0, len(rows))
	for _, row := range rows {
		p, err := toProduct(row)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, nil
}

// Update implements app.ProductRepository.
func (r Products) Update(ctx context.Context, p domain.Product) error {
	s := p.State()
	minStock, warranty, attrs, err := columns(s.Info)
	if err != nil {
		return err
	}
	n, err := r.q.UpdateProduct(ctx, sqlcgen.UpdateProductParams{
		HouseholdID: s.HouseholdID, StoreID: s.StoreID, ID: s.ID, CategoryID: s.Info.CategoryID, Name: s.Info.Name,
		Sku: nullable(s.Info.SKU), Unit: s.Info.Unit, SellPrice: int64(s.Info.SellPrice), IsSellable: s.Info.IsSellable,
		MinStock: minStock, WarrantyMonths: warranty, Attributes: attrs, Status: statusCode[s.Status], UpdatedAt: s.UpdatedAt,
	})
	return exactlyOne("update product", n, err)
}

// Delete implements app.ProductRepository. The DELETE itself requires no
// transactions, so it finds no row when one was recorded since the product
// was read (BR-06).
func (r Products) Delete(ctx context.Context, householdID, storeID, id uuid.UUID) error {
	n, err := r.q.DeleteProduct(ctx, sqlcgen.DeleteProductParams{HouseholdID: householdID, StoreID: storeID, ID: id})
	if err == nil && n == 0 {
		return domain.ErrProductHasTransactions
	}
	return wrap("delete product", err)
}

// MarkHaveTransactions implements app.ProductRepository.
func (r Products) MarkHaveTransactions(ctx context.Context, householdID, storeID uuid.UUID, ids []uuid.UUID) error {
	return wrap("mark products have transactions", r.q.MarkProductsHaveTransactions(ctx, sqlcgen.MarkProductsHaveTransactionsParams{
		HouseholdID: householdID, StoreID: storeID, Ids: ids,
	}))
}
