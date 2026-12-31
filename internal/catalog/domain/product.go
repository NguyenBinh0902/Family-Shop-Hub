package domain

import (
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	"familyshop-hub/internal/kernel"
)

// StockTracking is how a product's stock is followed (BR-07). The zero value
// is invalid.
type StockTracking int

// Stock tracking kinds.
const (
	StockTrackingUnknown  StockTracking = iota
	StockTrackingNone                   // no stock: drinks made to order, services
	StockTrackingQuantity               // counted in units (inv.quantity)
	StockTrackingSerial                 // one unit per IMEI or frame number (inv.serial)
)

// ProductStatus is whether a product is on sale. The zero value is invalid.
type ProductStatus int

// Product statuses.
const (
	ProductStatusUnknown ProductStatus = iota
	ProductStatusActive
	ProductStatusDiscontinued
)

// maxSellPrice keeps prices far from int64 limits, so that order totals can
// be summed without overflow checks; 100 billion đồng is beyond any shop.
const maxSellPrice kernel.Money = 100_000_000_000

// StoreRules is what the catalog must know about a product's store: which
// stock tracking kinds its capabilities allow, and its dynamic fields. The
// app fills it from setup.
type StoreRules struct {
	QuantityStock bool // capability inv.quantity
	SerialStock   bool // capability inv.serial
	Warranty      bool // capability serial.warranty
	OptionGroups  bool // capability fnb.options (UC-10)
	Recipes       bool // capability fnb.recipe (UC-11)
	Attributes    []AttributeDef
}

// Allows reports whether a product of the store may use t (BR-07): NONE
// always, the others only with their capability.
func (r StoreRules) Allows(t StockTracking) bool {
	switch t {
	case StockTrackingNone:
		return true
	case StockTrackingQuantity:
		return r.QuantityStock
	case StockTrackingSerial:
		return r.SerialStock
	}
	return false
}

// ProductInput is a product form as the user filled it in. MinStock is the
// decimal text of a Quantity, "" for none.
type ProductInput struct {
	CategoryID *uuid.UUID
	Name       string
	SKU        string
	Unit       string
	SellPrice  int64
	IsSellable bool
	MinStock   string
	// WarrantyMonths is how long a unit sold is under warranty, nil for
	// none; serial products of stores with serial.warranty only (BR-12).
	WarrantyMonths *int
	Attributes     Attributes
}

// ProductInfo is the validated, editable description of a product.
type ProductInfo struct {
	CategoryID *uuid.UUID
	Name       string
	SKU        string // "" when none
	Unit       string
	SellPrice  kernel.Money
	IsSellable bool
	MinStock   *kernel.Quantity // low stock threshold, QUANTITY only (UC-15)
	// WarrantyMonths applies to units sold from now on: a unit sold keeps
	// the warranty it was sold with (BR-12).
	WarrantyMonths *int
	Attributes     Attributes
}

// parseInfo validates in against the store rules and the product's stock
// tracking, reporting every problem at once.
func parseInfo(in ProductInput, tracking StockTracking, rules StoreRules) (ProductInfo, error) {
	var f fieldErrors
	info := ProductInfo{
		CategoryID: in.CategoryID,
		Name:       f.text("name", in.Name, 1, 120),
		SKU:        f.text("sku", in.SKU, 0, 60),
		Unit:       f.text("unit", in.Unit, 1, 20),
		SellPrice:  kernel.Money(in.SellPrice),
		IsSellable: in.IsSellable,
	}
	if info.SellPrice < 0 || info.SellPrice > maxSellPrice {
		f.add("sellPrice", "Giá bán từ 0 đến 100 tỷ đồng")
	}
	if raw := strings.TrimSpace(in.MinStock); raw != "" {
		q, err := kernel.ParseQuantity(raw)
		switch {
		case tracking != StockTrackingQuantity:
			f.add("minStock", "Chỉ đặt ngưỡng tồn thấp cho sản phẩm theo dõi tồn theo số lượng")
		case err != nil:
			f.add("minStock", "Số lượng tối đa 3 chữ số thập phân")
		case q < 0:
			f.add("minStock", "Ngưỡng tồn thấp không được âm")
		default:
			info.MinStock = &q
		}
	}
	if m := in.WarrantyMonths; m != nil {
		switch {
		case tracking != StockTrackingSerial || !rules.Warranty:
			f.add("warrantyMonths", "Chỉ đặt bảo hành cho hàng có số serial ở cửa hàng có bảo hành")
		case *m < 0 || *m > 120:
			f.add("warrantyMonths", "Bảo hành từ 0 đến 120 tháng")
		default:
			info.WarrantyMonths = m
		}
	}
	attrs, err := ValidateAttributes(rules.Attributes, in.Attributes)
	var invalid *kernel.Error
	if errors.As(err, &invalid) {
		f = append(f, invalid.Fields...)
	}
	info.Attributes = attrs
	if err := f.err(); err != nil {
		return ProductInfo{}, err
	}
	return info, nil
}

// ProductState is the stored form of a Product.
type ProductState struct {
	ID              uuid.UUID
	HouseholdID     uuid.UUID
	StoreID         uuid.UUID
	Info            ProductInfo
	StockTracking   StockTracking
	Status          ProductStatus
	HasTransactions bool
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// Product is something a store sells or uses as an ingredient.
type Product struct{ s ProductState }

// NewProduct creates an active product. The stock tracking kind must be one
// the store's capabilities allow, and is fixed from now on (BR-07).
func NewProduct(id, householdID, storeID uuid.UUID, tracking StockTracking, in ProductInput, rules StoreRules, now time.Time) (Product, error) {
	if !rules.Allows(tracking) {
		return Product{}, ErrStockTrackingNotAllowed
	}
	info, err := parseInfo(in, tracking, rules)
	if err != nil {
		return Product{}, err
	}
	return Product{ProductState{
		ID: id, HouseholdID: householdID, StoreID: storeID, Info: info, StockTracking: tracking,
		Status: ProductStatusActive, CreatedAt: now, UpdatedAt: now,
	}}, nil
}

// RestoreProduct rebuilds a stored product.
func RestoreProduct(s ProductState) Product { return Product{s} }

// State returns the stored form.
func (p *Product) State() ProductState { return p.s }

// Input returns the current values as a form, the starting point of a
// partial edit.
func (p *Product) Input() ProductInput {
	i := p.s.Info
	in := ProductInput{
		CategoryID: i.CategoryID, Name: i.Name, SKU: i.SKU, Unit: i.Unit,
		SellPrice: int64(i.SellPrice), IsSellable: i.IsSellable, WarrantyMonths: i.WarrantyMonths, Attributes: i.Attributes,
	}
	if i.MinStock != nil {
		in.MinStock = i.MinStock.String()
	}
	return in
}

// Edit describes what Update changed, for the audit log (BR-26).
type Edit struct {
	Changed                       bool
	PriceBefore                   kernel.Money
	PriceAfter                    kernel.Money
	WarrantyBefore, WarrantyAfter *int
}

// WarrantyChanged reports whether the warranty changed (M6 plan Q14).
func (e Edit) WarrantyChanged() bool { return !equalPtr(e.WarrantyBefore, e.WarrantyAfter) }

// PriceChanged reports whether the sell price changed. Orders keep the price
// they were sold at (BR-16), so only later orders use the new one.
func (e Edit) PriceChanged() bool { return e.PriceBefore != e.PriceAfter }

// Update replaces the editable fields. The stock tracking kind is not among
// them (BR-07); the unit is locked once the product has transactions,
// because the quantities already recorded are in the old unit.
func (p *Product) Update(in ProductInput, rules StoreRules, now time.Time) (Edit, error) {
	info, err := parseInfo(in, p.s.StockTracking, rules)
	if err != nil {
		return Edit{}, err
	}
	if p.s.HasTransactions && info.Unit != p.s.Info.Unit {
		return Edit{}, kernel.NewValidationError(kernel.FieldError{
			Field: "unit", Message: "Sản phẩm đã có giao dịch, không đổi được đơn vị tính",
		})
	}
	edit := Edit{PriceBefore: p.s.Info.SellPrice, PriceAfter: info.SellPrice,
		WarrantyBefore: p.s.Info.WarrantyMonths, WarrantyAfter: info.WarrantyMonths}
	if info.equal(p.s.Info) {
		return edit, nil
	}
	p.s.Info, p.s.UpdatedAt = info, now
	edit.Changed = true
	return edit, nil
}

// CheckStockTracking rejects a request to change the stock tracking kind
// (BR-07). An edit that repeats the current kind is fine.
func (p *Product) CheckStockTracking(requested StockTracking) error {
	if requested != p.s.StockTracking {
		return ErrStockTrackingImmutable
	}
	return nil
}

// Discontinue takes the product off sale: hidden from the POS, still shown
// in history and reports (UC-09). It reports whether anything changed.
func (p *Product) Discontinue(now time.Time) bool {
	if p.s.Status == ProductStatusDiscontinued {
		return false
	}
	p.s.Status, p.s.UpdatedAt = ProductStatusDiscontinued, now
	return true
}

// Reactivate puts a discontinued product back on sale ("Bán lại"). Another
// product on sale with the same name makes the database refuse it
// (ErrNameTaken).
func (p *Product) Reactivate(now time.Time) bool {
	if p.s.Status == ProductStatusActive {
		return false
	}
	p.s.Status, p.s.UpdatedAt = ProductStatusActive, now
	return true
}

// CheckDeletable allows deleting only a product without transactions
// (BR-06). The repository repeats the condition in its DELETE, so a
// transaction recorded at the same moment still wins.
func (p *Product) CheckDeletable() error {
	if p.s.HasTransactions {
		return ErrProductHasTransactions
	}
	return nil
}

func (i ProductInfo) equal(o ProductInfo) bool {
	return equalPtr(i.CategoryID, o.CategoryID) && i.Name == o.Name && i.SKU == o.SKU && i.Unit == o.Unit &&
		i.SellPrice == o.SellPrice && i.IsSellable == o.IsSellable && equalPtr(i.MinStock, o.MinStock) &&
		equalPtr(i.WarrantyMonths, o.WarrantyMonths) && equalAttributes(i.Attributes, o.Attributes)
}

func equalPtr[T comparable](a, b *T) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// equalAttributes compares by JSON encoding: values read back from the
// database are []any where freshly validated ones are []string, and
// encoding/json sorts map keys, so equal content gives equal bytes.
func equalAttributes(a, b Attributes) bool {
	if len(a) == 0 && len(b) == 0 {
		return true // nil and empty mean the same
	}
	ja, errA := json.Marshal(a)
	jb, errB := json.Marshal(b)
	return errA == nil && errB == nil && string(ja) == string(jb)
}
