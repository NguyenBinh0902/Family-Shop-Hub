package domain_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"familyshop-hub/internal/catalog/domain"
	"familyshop-hub/internal/kernel"
)

var (
	now     = time.Date(2026, 12, 7, 3, 0, 0, 0, time.UTC)
	later   = now.Add(time.Hour)
	milkTea = domain.StoreRules{QuantityStock: true}                    // fnb.milk_tea
	bakery  = domain.StoreRules{QuantityStock: true}                    // fnb.bakery: no inv.serial
	phone   = domain.StoreRules{QuantityStock: true, SerialStock: true} // serial.phone
	bike    = domain.StoreRules{SerialStock: true}                      // serial.motorbike: no inv.quantity
)

func milk() domain.ProductInput {
	return domain.ProductInput{Name: "Sữa tươi", Unit: "ml", SellPrice: 0, MinStock: "3000"}
}

func newProduct(t *testing.T, tracking domain.StockTracking, in domain.ProductInput, rules domain.StoreRules) domain.Product {
	t.Helper()
	p, err := domain.NewProduct(kernel.NewID(), kernel.NewID(), kernel.NewID(), tracking, in, rules, now)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestNewProduct_BR07_StockTrackingNeedsCapability(t *testing.T) {
	tests := []struct {
		store    string
		rules    domain.StoreRules
		tracking domain.StockTracking
		allowed  bool
	}{
		{"bakery", bakery, domain.StockTrackingNone, true},
		{"bakery", bakery, domain.StockTrackingQuantity, true},
		{"bakery", bakery, domain.StockTrackingSerial, false},
		{"motorbike", bike, domain.StockTrackingQuantity, false},
		{"motorbike", bike, domain.StockTrackingSerial, true},
		{"motorbike", bike, domain.StockTrackingNone, true},
		{"phone", phone, domain.StockTrackingSerial, true},
		{"phone", phone, domain.StockTrackingQuantity, true},
		{"phone", phone, domain.StockTrackingUnknown, false},
	}
	for _, tt := range tests {
		in := domain.ProductInput{Name: "Hàng", Unit: "cái"}
		_, err := domain.NewProduct(kernel.NewID(), kernel.NewID(), kernel.NewID(), tt.tracking, in, tt.rules, now)
		if tt.allowed && err != nil {
			t.Errorf("%s, tracking %d: %v", tt.store, tt.tracking, err)
		}
		if !tt.allowed && !errors.Is(err, domain.ErrStockTrackingNotAllowed) {
			t.Errorf("%s, tracking %d: err = %v, want BR-07", tt.store, tt.tracking, err)
		}
	}
}

func TestNewProduct_Validation(t *testing.T) {
	tests := []struct {
		name       string
		tracking   domain.StockTracking
		edit       func(*domain.ProductInput)
		wantFields []string
	}{
		{"valid", domain.StockTrackingQuantity, func(*domain.ProductInput) {}, nil},
		{"blank name and unit", domain.StockTrackingQuantity, func(in *domain.ProductInput) { in.Name, in.Unit = " ", "" }, []string{"name", "unit"}},
		{"name too long", domain.StockTrackingQuantity, func(in *domain.ProductInput) { in.Name = strings.Repeat("ữ", 121) }, []string{"name"}},
		{"negative price", domain.StockTrackingQuantity, func(in *domain.ProductInput) { in.SellPrice = -1 }, []string{"sellPrice"}},
		{"price too high", domain.StockTrackingQuantity, func(in *domain.ProductInput) { in.SellPrice = 100_000_000_001 }, []string{"sellPrice"}},
		{"negative min stock", domain.StockTrackingQuantity, func(in *domain.ProductInput) { in.MinStock = "-0.001" }, []string{"minStock"}},
		{"zero min stock", domain.StockTrackingQuantity, func(in *domain.ProductInput) { in.MinStock = "0" }, nil},
		{"BR-34 four decimals", domain.StockTrackingQuantity, func(in *domain.ProductInput) { in.MinStock = "0.0005" }, []string{"minStock"}},
		{"min stock on NONE", domain.StockTrackingNone, func(*domain.ProductInput) {}, []string{"minStock"}},
		{"unknown attribute too", domain.StockTrackingQuantity, func(in *domain.ProductInput) {
			in.Name = ""
			in.Attributes = domain.Attributes{"x": "y"}
		}, []string{"attributes.x", "name"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := milk()
			tt.edit(&in)
			_, err := domain.NewProduct(kernel.NewID(), kernel.NewID(), kernel.NewID(), tt.tracking, in, milkTea, now)
			if fields := fieldsOf(t, err); !slices.Equal(fields, tt.wantFields) {
				t.Errorf("fields = %v, want %v", fields, tt.wantFields)
			}
		})
	}
}

func TestNewProduct_Values(t *testing.T) {
	cat := uuid.New()
	in := domain.ProductInput{
		CategoryID: &cat, Name: "  Sữa tươi ", SKU: " ST01 ", Unit: "ml", SellPrice: 0, IsSellable: false, MinStock: "0.5",
	}
	p := newProduct(t, domain.StockTrackingQuantity, in, milkTea)
	s := p.State()
	if s.Info.Name != "Sữa tươi" || s.Info.SKU != "ST01" || *s.Info.CategoryID != cat {
		t.Errorf("info = %+v", s.Info)
	}
	if s.Info.MinStock == nil || *s.Info.MinStock != 500 {
		t.Errorf("BR-34: min stock = %v, want 500 thousandths", s.Info.MinStock)
	}
	if s.Status != domain.ProductStatusActive || s.HasTransactions || !s.CreatedAt.Equal(now) {
		t.Errorf("state = %+v", s)
	}
	if got := p.Input().MinStock; got != "0.5" {
		t.Errorf("Input().MinStock = %q, want 0.5", got)
	}
}

func TestProduct_Update_BR26_PriceChange(t *testing.T) {
	p := newProduct(t, domain.StockTrackingNone, domain.ProductInput{Name: "Trà sữa", Unit: "ly", SellPrice: 25000, IsSellable: true}, milkTea)

	in := p.Input()
	edit, err := p.Update(in, milkTea, later)
	if err != nil || edit.Changed || edit.PriceChanged() {
		t.Fatalf("unchanged form: edit %+v, err %v", edit, err)
	}
	if !p.State().UpdatedAt.Equal(now) {
		t.Error("an unchanged form moved updated_at")
	}

	in.SellPrice = 28000
	edit, err = p.Update(in, milkTea, later)
	if err != nil || !edit.Changed || !edit.PriceChanged() || edit.PriceBefore != 25000 || edit.PriceAfter != 28000 {
		t.Fatalf("new price: edit %+v, err %v", edit, err)
	}
	if p.State().Info.SellPrice != 28000 || !p.State().UpdatedAt.Equal(later) {
		t.Errorf("state = %+v", p.State())
	}

	in.Name = "Trà sữa trân châu"
	if edit, _ := p.Update(in, milkTea, later); !edit.Changed || edit.PriceChanged() {
		t.Errorf("rename: edit %+v, want changed without a price change", edit)
	}

	// Every editable field on its own counts as a change.
	for name, change := range map[string]func(*domain.ProductInput){
		"category":   func(in *domain.ProductInput) { c := uuid.New(); in.CategoryID = &c },
		"sku":        func(in *domain.ProductInput) { in.SKU = "TS99" },
		"unit":       func(in *domain.ProductInput) { in.Unit = "cốc" },
		"sellable":   func(in *domain.ProductInput) { in.IsSellable = !in.IsSellable },
		"attributes": func(in *domain.ProductInput) { in.Attributes = domain.Attributes{"origin": "Đà Lạt"} },
	} {
		in := p.Input()
		change(&in)
		rules := domain.StoreRules{QuantityStock: true, Attributes: []domain.AttributeDef{{Key: "origin", Type: domain.AttrText}}}
		if edit, err := p.Update(in, rules, later); err != nil || !edit.Changed {
			t.Errorf("%s: edit %+v, err %v", name, edit, err)
		}
	}
}

func TestProduct_Update_Q9_UnitLockedAfterTransactions(t *testing.T) {
	p := newProduct(t, domain.StockTrackingQuantity, milk(), milkTea)
	in := p.Input()
	in.Unit = "l"
	if _, err := p.Update(in, milkTea, later); err != nil {
		t.Fatalf("unit change before any transaction: %v", err)
	}

	s := p.State()
	s.HasTransactions = true
	p = domain.RestoreProduct(s)
	in.Unit = "ml"
	_, err := p.Update(in, milkTea, later)
	if fields := fieldsOf(t, err); !slices.Equal(fields, []string{"unit"}) {
		t.Errorf("unit change after transactions: fields %v", fields)
	}
	in.Unit = "l"
	in.Name = "Sữa tươi Đà Lạt"
	if _, err := p.Update(in, milkTea, later); err != nil {
		t.Errorf("other edits after transactions: %v", err)
	}
}

func TestProduct_Update_AttributesFromDatabase(t *testing.T) {
	rules := domain.StoreRules{QuantityStock: true, Attributes: phoneAttrs}
	in := domain.ProductInput{Name: "Ốp lưng", Unit: "cái", Attributes: domain.Attributes{"color": "Đen", "features": []any{"5G"}}}
	p := newProduct(t, domain.StockTrackingQuantity, in, rules)
	// As read back from jsonb: lists come back as []any.
	s := p.State()
	s.Info.Attributes = domain.Attributes{"color": "Đen", "features": []any{"5G"}}
	p = domain.RestoreProduct(s)
	if edit, err := p.Update(p.Input(), rules, later); err != nil || edit.Changed {
		t.Errorf("same attributes after a round trip: edit %+v, err %v", edit, err)
	}
}

func TestProduct_CheckStockTracking_BR07(t *testing.T) {
	p := newProduct(t, domain.StockTrackingQuantity, milk(), milkTea)
	if err := p.CheckStockTracking(domain.StockTrackingQuantity); err != nil {
		t.Errorf("same kind: %v", err)
	}
	for _, other := range []domain.StockTracking{domain.StockTrackingNone, domain.StockTrackingSerial} {
		if err := p.CheckStockTracking(other); !errors.Is(err, domain.ErrStockTrackingImmutable) {
			t.Errorf("change to %d: err = %v, want BR-07", other, err)
		}
	}
}

func TestProduct_DiscontinueAndReactivate(t *testing.T) {
	p := newProduct(t, domain.StockTrackingQuantity, milk(), milkTea)
	if p.Reactivate(later) {
		t.Error("reactivating an active product changed it")
	}
	if !p.Discontinue(later) || p.State().Status != domain.ProductStatusDiscontinued || !p.State().UpdatedAt.Equal(later) {
		t.Errorf("discontinue: %+v", p.State())
	}
	if p.Discontinue(later) {
		t.Error("discontinuing twice changed it again")
	}
	if !p.Reactivate(later) || p.State().Status != domain.ProductStatusActive {
		t.Errorf("reactivate: %+v", p.State())
	}
}

func TestProduct_CheckDeletable_BR06(t *testing.T) {
	p := newProduct(t, domain.StockTrackingQuantity, milk(), milkTea)
	if err := p.CheckDeletable(); err != nil {
		t.Errorf("product without transactions: %v", err)
	}
	s := p.State()
	s.HasTransactions = true
	p = domain.RestoreProduct(s)
	if err := p.CheckDeletable(); !errors.Is(err, domain.ErrProductHasTransactions) {
		t.Errorf("product with transactions: err = %v, want BR-06", err)
	}
}

func TestParseCategoryName(t *testing.T) {
	if name, err := domain.ParseCategoryName("  Topping "); err != nil || name != "Topping" {
		t.Errorf("got %q, %v", name, err)
	}
	for _, bad := range []string{"", "   ", strings.Repeat("ữ", 121), "Trà\nsữa"} {
		if _, err := domain.ParseCategoryName(bad); fieldsOf(t, err) == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}

// TestProduct_BR12_Warranty: months of warranty for serial products of a
// store with serial.warranty only (M6 plan Q14).
func TestProduct_BR12_Warranty(t *testing.T) {
	warranty := domain.StoreRules{QuantityStock: true, SerialStock: true, Warranty: true}
	// A phone: no low-stock threshold, which serial products cannot have.
	plain := domain.ProductInput{Name: "iPhone", Unit: "máy", SellPrice: 21000000}
	months := func(m int) domain.ProductInput {
		in := plain
		in.WarrantyMonths = &m
		return in
	}
	p := newProduct(t, domain.StockTrackingSerial, months(12), warranty)
	if got := p.State().Info.WarrantyMonths; got == nil || *got != 12 {
		t.Fatalf("warranty = %v", got)
	}
	if got := p.Input().WarrantyMonths; got == nil || *got != 12 {
		t.Errorf("input warranty = %v", got)
	}
	for name, c := range map[string]struct {
		tracking domain.StockTracking
		in       domain.ProductInput
		rules    domain.StoreRules
	}{
		"no serial.warranty": {domain.StockTrackingSerial, months(12), phone},
		"by quantity":        {domain.StockTrackingQuantity, months(12), warranty},
		"negative":           {domain.StockTrackingSerial, months(-1), warranty},
		"over 120":           {domain.StockTrackingSerial, months(121), warranty},
	} {
		_, err := domain.NewProduct(kernel.NewID(), kernel.NewID(), kernel.NewID(), c.tracking, c.in, c.rules, now)
		var e *kernel.Error
		if !errors.As(err, &e) || len(e.Fields) != 1 || e.Fields[0].Field != "warrantyMonths" {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	for _, m := range []int{0, 120} {
		newProduct(t, domain.StockTrackingSerial, months(m), warranty)
	}

	// BR-26: the change is reported for the audit log; units sold keep theirs.
	edit, err := p.Update(months(24), warranty, now)
	if err != nil || !edit.Changed || !edit.WarrantyChanged() || *edit.WarrantyBefore != 12 || *edit.WarrantyAfter != 24 || edit.PriceChanged() {
		t.Errorf("edit = %+v, %v", edit, err)
	}
	if edit, _ := p.Update(months(24), warranty, now); edit.Changed || edit.WarrantyChanged() {
		t.Errorf("same warranty again = %+v", edit)
	}
	if edit, _ := p.Update(plain, warranty, now); !edit.Changed || !edit.WarrantyChanged() || edit.WarrantyAfter != nil {
		t.Errorf("warranty removed = %+v", edit)
	}
}
