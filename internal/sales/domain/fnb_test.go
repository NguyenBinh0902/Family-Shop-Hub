package domain_test

import (
	"bytes"
	"errors"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/sales/domain"
)

// A milk tea shop (UC-10, UC-11): a drink made to order with a recipe,
// Size (required, one of M +0, L +6.000) and Topping (up to 3, pearls
// +5.000 taking 30 g of pearls).
var (
	milkTea, milk, teaLeaves, pearls   = kernel.NewID(), kernel.NewID(), kernel.NewID(), kernel.NewID()
	sizeM, sizeL, pearl, jelly, cheese = kernel.NewID(), kernel.NewID(), kernel.NewID(), kernel.NewID(), kernel.NewID()
	sugar, lessSugar, pudding          = kernel.NewID(), kernel.NewID(), kernel.NewID()

	teaShop = map[uuid.UUID]domain.Product{
		milkTea: {ID: milkTea, Name: "Trà sữa", Unit: "ly", SellPrice: 25000, Sellable: true, Tracking: domain.TrackingNone,
			OptionGroups: []domain.OptionGroup{
				{ID: kernel.NewID(), Name: "Size", Required: true, Options: []domain.Option{
					{ID: sizeM, Name: "M"}, {ID: sizeL, Name: "L", PriceDelta: 6000}}},
				{ID: kernel.NewID(), Name: "Topping", Multi: true, MaxSelect: 3, Options: []domain.Option{
					{ID: pearl, Name: "Trân châu", PriceDelta: 5000}, {ID: jelly, Name: "Thạch", PriceDelta: 5000},
					{ID: cheese, Name: "Kem cheese", PriceDelta: 8000}, {ID: pudding, Name: "Pudding", PriceDelta: 6000}}},
				{ID: sugar, Name: "Mức đường", Options: []domain.Option{{ID: lessSugar, Name: "Ít đường"}}},
			},
			Recipe: []domain.Ingredient{{ProductID: milk, Quantity: kernel.QuantityOf(200)}, {ProductID: teaLeaves, Quantity: kernel.QuantityOf(15)}}},
		milk:   {ID: milk, Name: "Sữa", Unit: "ml", Tracking: domain.TrackingQuantity},
		pearls: {ID: pearls, Name: "Trân châu", Unit: "g", SellPrice: 3000, Sellable: true, Tracking: domain.TrackingQuantity},
	}
	optionIngredients = map[uuid.UUID][]domain.Ingredient{pearl: {{ProductID: pearls, Quantity: kernel.QuantityOf(30)}}}
)

func teaLine(q string, price int64, options ...uuid.UUID) domain.LineInput {
	return domain.LineInput{ProductID: milkTea, Quantity: q, UnitPrice: price, OptionIDs: options}
}

// TestPrice_UC10_Options: L + pearls makes 36.000 a cup, and the line keeps
// both options as they were, in display order (BR-16).
func TestPrice_UC10_Options(t *testing.T) {
	p, err := draft(t, domain.OrderInput{Lines: []domain.LineInput{teaLine("2", 36000, pearl, sizeL)},
		Payments: []domain.PaymentInput{cash(72000, 100000)}}).Price(teaShop, 0)
	if err != nil {
		t.Fatal(err)
	}
	l := p.Lines()[0]
	want := []domain.LineOption{
		{OptionID: sizeL, Group: "Size", Name: "L", PriceDelta: 6000},
		{OptionID: pearl, Group: "Topping", Name: "Trân châu", PriceDelta: 5000},
	}
	if l.UnitPrice != 36000 || l.LineTotal != 72000 || !slices.Equal(l.Options, want) || p.Total() != 72000 {
		t.Errorf("line = %+v", l)
	}
}

func TestPrice_UC10_OptionRules(t *testing.T) {
	tests := []struct {
		name string
		line domain.LineInput
	}{
		{"required size missing", teaLine("1", 25000)},
		{"two sizes", teaLine("1", 31000, sizeM, sizeL)},
		{"four toppings when three at most", teaLine("1", 49000, sizeM, pearl, jelly, cheese, pudding)},
		{"an option of another product", teaLine("1", 25000, sizeM, kernel.NewID())},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := draft(t, domain.OrderInput{Lines: []domain.LineInput{tt.line},
				Payments: []domain.PaymentInput{cash(100000, 100000)}}).Price(teaShop, 0)
			if got := fieldsOf(t, err, kernel.CodeValidation); !slices.Equal(got, []string{"lines[0].optionIds"}) {
				t.Errorf("fields = %v", got)
			}
		})
	}
	// Three toppings is the most; the price without the options is old.
	_, err := draft(t, domain.OrderInput{Lines: []domain.LineInput{teaLine("1", 25000, sizeM, pearl, jelly, cheese)},
		Payments: []domain.PaymentInput{cash(25000, 25000)}}).Price(teaShop, 0)
	if got := fieldsOf(t, err, "PRICE_CHANGED"); !slices.Equal(got, []string{"lines[0].unitPrice"}) {
		t.Errorf("fields = %v", got)
	}
	var e *kernel.Error
	if errors.As(err, &e); e.Fields[0].Message != "Giá mới: 43000" {
		t.Errorf("message = %q", e.Fields[0].Message)
	}
	// Options on a product without groups.
	_, err = draft(t, domain.OrderInput{Lines: []domain.LineInput{{ProductID: bread, Quantity: "1", UnitPrice: 15000, OptionIDs: []uuid.UUID{pearl}}},
		Payments: []domain.PaymentInput{cash(15000, 15000)}}).Price(catalog, 0)
	if got := fieldsOf(t, err, kernel.CodeValidation); !slices.Equal(got, []string{"lines[0].optionIds"}) {
		t.Errorf("fields = %v", got)
	}
}

// TestOrderDraft_UC10_OptionLines: the same drink with other options is
// another line; with the same options, in any order, it is the same line.
func TestOrderDraft_UC10_OptionLines(t *testing.T) {
	pay := []domain.PaymentInput{cash(10, 10)}
	if _, err := domain.NewOrderDraft(kernel.NewID(), domain.OrderInput{Payments: pay,
		Lines: []domain.LineInput{teaLine("1", 25000, sizeM), teaLine("1", 31000, sizeL)}}); err != nil {
		t.Errorf("two sizes, two lines: %v", err)
	}
	_, err := domain.NewOrderDraft(kernel.NewID(), domain.OrderInput{Payments: pay,
		Lines: []domain.LineInput{teaLine("1", 36000, sizeL, pearl), teaLine("1", 36000, pearl, sizeL)}})
	if got := fieldsOf(t, err, kernel.CodeValidation); !slices.Equal(got, []string{"lines[1].productId"}) {
		t.Errorf("same options twice: fields = %v", got)
	}
	_, err = domain.NewOrderDraft(kernel.NewID(), domain.OrderInput{Payments: pay,
		Lines: []domain.LineInput{teaLine("1", 36000, pearl, pearl), {ProductID: bread, Quantity: "1", OptionIDs: make([]uuid.UUID, 21)}}})
	if got := fieldsOf(t, err, kernel.CodeValidation); !slices.Equal(got, []string{"lines[0].optionIds", "lines[1].optionIds"}) {
		t.Errorf("an option twice, too many: fields = %v", got)
	}
}

// TestOrderDraft_BR17_OptionsInHash: options are part of the order; an
// order without them hashes as before (TestOrderDraft_BR17_CustomerInHash).
func TestOrderDraft_BR17_OptionsInHash(t *testing.T) {
	id := kernel.NewID()
	l, m := mustDraft(t, id, teaLine("1", 36000, sizeL, pearl)), mustDraft(t, id, teaLine("1", 36000, sizeL, jelly))
	if bytes.Equal(l.Hash(), m.Hash()) || bytes.Equal(l.Hash(), mustDraft(t, id, teaLine("1", 36000)).Hash()) {
		t.Error("options are not in the hash")
	}
}

func mustDraft(t *testing.T, id uuid.UUID, l domain.LineInput) domain.OrderDraft {
	t.Helper()
	d, err := domain.NewOrderDraft(id, domain.OrderInput{Lines: []domain.LineInput{l}, Payments: []domain.PaymentInput{cash(36000, 36000)}})
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// TestIngredientNeeds_UC11_BR14: 3 cups take 600 ml of milk and 45 g of tea
// leaves; 2 cups with pearls take 60 g of pearls besides (UC-10).
func TestIngredientNeeds_UC11_BR14(t *testing.T) {
	p, err := draft(t, domain.OrderInput{
		Lines:    []domain.LineInput{teaLine("3", 25000, sizeM), teaLine("2", 36000, sizeL, pearl), line(pearls, "0.5", 3000)},
		Payments: []domain.PaymentInput{cash(148500, 148500)}}).Price(teaShop, 0)
	if err != nil {
		t.Fatal(err)
	}
	needs, err := p.IngredientNeeds(optionIngredients)
	if err != nil {
		t.Fatal(err)
	}
	want := []domain.IngredientNeed{
		{LineNo: 1, ProductID: milk, PerServing: 200_000, Quantity: 600_000},
		{LineNo: 1, ProductID: teaLeaves, PerServing: 15_000, Quantity: 45_000},
		{LineNo: 2, ProductID: milk, PerServing: 200_000, Quantity: 400_000},
		{LineNo: 2, ProductID: teaLeaves, PerServing: 15_000, Quantity: 30_000},
		{LineNo: 2, ProductID: pearls, PerServing: 30_000, Quantity: 60_000},
	}
	if !slices.Equal(needs, want) {
		t.Errorf("needs = %+v", needs)
	}

	// BR-10: 200 ml × 30 đ + 15 g × 400 đ = 12.000 đ a cup, kept on the line;
	// the pearls sold as such cost what they cost.
	o, err := p.Complete(domain.Completion{HouseholdID: household, StoreID: store, By: seller, At: soldAt, Seq: 1,
		Costs:       map[int]domain.LineCost{3: {UnitCost: 1500}},
		Ingredients: map[int]domain.LineCost{1: {UnitCost: 12000}, 2: {UnitCost: 13500}}})
	if err != nil {
		t.Fatal(err)
	}
	ls := o.State().Lines
	if ls[0].UnitCost != 12000 || ls[1].UnitCost != 13500 || ls[2].UnitCost != 1500 || ls[0].CostMissing {
		t.Errorf("costs = %d, %d, %d", ls[0].UnitCost, ls[1].UnitCost, ls[2].UnitCost)
	}
}

// TestIngredientNeeds_UC10_SameIngredientAddsUp: an option taking what the
// recipe takes adds to it; an amount that rounds to nothing takes nothing.
func TestIngredientNeeds_UC10_SameIngredientAddsUp(t *testing.T) {
	extra := map[uuid.UUID][]domain.Ingredient{
		pearl: {{ProductID: milk, Quantity: kernel.QuantityOf(50)}, {ProductID: pearls, Quantity: 1}},
	}
	p, err := draft(t, domain.OrderInput{Lines: []domain.LineInput{teaLine("0.4", 30000, sizeM, pearl)},
		Payments: []domain.PaymentInput{cash(12000, 12000)}}).Price(teaShop, 0)
	if err != nil {
		t.Fatal(err)
	}
	needs, err := p.IngredientNeeds(extra)
	if err != nil {
		t.Fatal(err)
	}
	want := []domain.IngredientNeed{
		{LineNo: 1, ProductID: milk, PerServing: 250_000, Quantity: 100_000},
		{LineNo: 1, ProductID: teaLeaves, PerServing: 15_000, Quantity: 6_000},
	}
	if !slices.Equal(needs, want) {
		t.Errorf("needs = %+v", needs)
	}
}

func TestIngredientNeeds_Overflow(t *testing.T) {
	huge := map[uuid.UUID][]domain.Ingredient{pearl: {{ProductID: pearls, Quantity: 1 << 62}}}
	p, err := draft(t, domain.OrderInput{Lines: []domain.LineInput{teaLine("2", 30000, sizeM, pearl)},
		Payments: []domain.PaymentInput{cash(60000, 60000)}}).Price(teaShop, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.IngredientNeeds(huge); !slices.Equal(fieldsOf(t, err, "ORDER_OVERFLOW"), []string{"lines[0].quantity"}) {
		t.Errorf("err = %v", err)
	}
}

// TestComplete_BR28_IngredientCosts: an ingredient without a cost leaves
// the line without one; costs must match the lines taking ingredients.
func TestComplete_BR28_IngredientCosts(t *testing.T) {
	p, err := draft(t, domain.OrderInput{Lines: []domain.LineInput{teaLine("1", 25000, sizeM), line(bread, "1", 15000)},
		Payments: []domain.PaymentInput{cash(40000, 40000)}}).Price(mergeCatalogs(), 0)
	if err != nil {
		t.Fatal(err)
	}
	c := domain.Completion{HouseholdID: household, StoreID: store, By: seller, At: soldAt, Seq: 1,
		Costs: map[int]domain.LineCost{2: {UnitCost: 9000}}, Ingredients: map[int]domain.LineCost{1: {Missing: true}}}
	if _, err := p.Complete(c); err == nil {
		t.Error("completed before IngredientNeeds")
	}
	if _, err := p.IngredientNeeds(nil); err != nil {
		t.Fatal(err)
	}
	o, err := p.Complete(c)
	if err != nil {
		t.Fatal(err)
	}
	if l := o.State().Lines[0]; !l.CostMissing || l.UnitCost != 0 {
		t.Errorf("line = %+v", l)
	}
	for name, ing := range map[string]map[int]domain.LineCost{
		"missing":             nil,
		"for a line without":  {1: {UnitCost: 1}, 2: {UnitCost: 1}},
		"negative":            {1: {UnitCost: -1}},
		"missing with a cost": {1: {UnitCost: 1, Missing: true}},
	} {
		c.Ingredients = ing
		if _, err := p.Complete(c); err == nil {
			t.Errorf("%s: completed", name)
		}
	}
}

func mergeCatalogs() map[uuid.UUID]domain.Product {
	out := map[uuid.UUID]domain.Product{}
	for _, m := range []map[uuid.UUID]domain.Product{catalog, teaShop} {
		for k, v := range m {
			out[k] = v
		}
	}
	return out
}

// An open order at table 3 (UC-17).
var (
	table3, table1 = kernel.NewID(), kernel.NewID()
	opened         = time.Date(2026, 12, 1, 11, 0, 0, 0, time.UTC)
	pho, iceTea    = kernel.NewID(), kernel.NewID()
	restaurant     = map[uuid.UUID]domain.Product{
		pho:    {ID: pho, Name: "Phở bò", Unit: "tô", SellPrice: 50000, Sellable: true, Tracking: domain.TrackingNone},
		iceTea: {ID: iceTea, Name: "Trà đá", Unit: "ly", SellPrice: 5000, Sellable: true, Tracking: domain.TrackingNone},
		phone:  catalog[phone],
	}
)

func openLine(p uuid.UUID, q string, price int64) domain.OpenLineInput {
	return domain.OpenLineInput{ProductID: p, Quantity: q, UnitPrice: price}
}

func openAt(t *testing.T, table uuid.UUID, lines ...domain.OpenLineInput) domain.OpenOrder {
	t.Helper()
	o := domain.NewOpenOrder(kernel.NewID(), household, store, &table, seller, opened)
	priced, err := domain.PriceOpenLines(lines, nil, restaurant)
	if err != nil {
		t.Fatal(err)
	}
	if err := o.Update(domain.OpenOrderChange{Lines: priced}, opened); err != nil {
		t.Fatal(err)
	}
	return o
}

// TestOpenOrder_UC17_BR35: adding a drink to 2 phở keeps the order open
// with the saved price of the phở, and every change is a new version.
func TestOpenOrder_UC17_BR35(t *testing.T) {
	o := openAt(t, table3, openLine(pho, "2", 50000))
	if s := o.State(); s.Version != 2 || len(s.Lines) != 1 || s.Lines[0].ProductName != "Phở bò" || s.Lines[0].LineNo != 1 {
		t.Fatalf("state = %+v", s)
	}
	if err := o.CheckVersion(1); !errors.Is(err, domain.ErrVersionConflict) {
		t.Errorf("stale version: %v", err)
	}
	if err := o.CheckVersion(3); !errors.Is(err, domain.ErrVersionConflict) {
		t.Errorf("a version to come: %v", err)
	}
	if err := o.CheckVersion(2); err != nil {
		t.Errorf("current version: %v", err)
	}

	// The phở costs more now and is no longer sold: the saved line keeps
	// its price; a new phở line is priced now.
	now := map[uuid.UUID]domain.Product{pho: {ID: pho, Name: "Phở bò", Unit: "tô", SellPrice: 55000, Tracking: domain.TrackingNone},
		iceTea: restaurant[iceTea]}
	priced, err := domain.PriceOpenLines([]domain.OpenLineInput{
		{LineNo: ptr(1), ProductID: pho, Quantity: "2", UnitPrice: 50000}, openLine(iceTea, "1", 5000),
	}, o.State().Lines, now)
	if err != nil {
		t.Fatal(err)
	}
	later := opened.Add(time.Minute)
	if err := o.Update(domain.OpenOrderChange{Lines: priced, Note: " ít hành "}, later); err != nil {
		t.Fatal(err)
	}
	s := o.State()
	if s.Version != 3 || len(s.Lines) != 2 || s.Lines[0].UnitPrice != 50000 || s.Lines[1].LineNo != 2 ||
		s.Lines[1].UnitPrice != 5000 || s.Note != "ít hành" || !s.UpdatedAt.Equal(later) || !s.CreatedAt.Equal(opened) {
		t.Errorf("state = %+v", s)
	}
	_, err = domain.PriceOpenLines([]domain.OpenLineInput{openLine(pho, "1", 50000)}, s.Lines, now)
	if got := fieldsOf(t, err, kernel.CodeValidation); !slices.Equal(got, []string{"lines[0].productId"}) {
		t.Errorf("a new line of a product no longer sold: %v", got)
	}
}

func TestPriceOpenLines_UC17_Invalid(t *testing.T) {
	saved := openAt(t, table3, openLine(pho, "2", 50000)).State().Lines
	tests := []struct {
		name  string
		lines []domain.OpenLineInput
		code  string
		want  []string
	}{
		{"unknown saved line", []domain.OpenLineInput{{LineNo: ptr(2), ProductID: pho, Quantity: "1"}}, kernel.CodeValidation, []string{"lines[0].lineNo"}},
		{"saved line of another product", []domain.OpenLineInput{{LineNo: ptr(1), ProductID: iceTea, Quantity: "1"}}, kernel.CodeValidation, []string{"lines[0].lineNo"}},
		{"saved line twice", []domain.OpenLineInput{{LineNo: ptr(1), ProductID: pho, Quantity: "1"}, {LineNo: ptr(1), ProductID: pho, Quantity: "1"}}, kernel.CodeValidation, []string{"lines[1].lineNo"}},
		{"saved line with other options", []domain.OpenLineInput{{LineNo: ptr(1), ProductID: pho, Quantity: "1", OptionIDs: []uuid.UUID{pearl}}}, kernel.CodeValidation, []string{"lines[0].lineNo"}},
		{"zero", []domain.OpenLineInput{openLine(iceTea, "0", 5000)}, kernel.CodeValidation, []string{"lines[0].quantity"}},
		{"bad quantity", []domain.OpenLineInput{{LineNo: ptr(1), ProductID: pho, Quantity: "x"}}, kernel.CodeValidation, []string{"lines[0].quantity"}},
		{"too much", []domain.OpenLineInput{{LineNo: ptr(1), ProductID: pho, Quantity: "9000000000"}}, kernel.CodeValidation, []string{"lines[0].quantity"}},
		{"a phone", []domain.OpenLineInput{openLine(phone, "1", 5000000)}, kernel.CodeValidation, []string{"lines[0].productId"}},
		{"unknown product", []domain.OpenLineInput{openLine(kernel.NewID(), "1", 1)}, kernel.CodeValidation, []string{"lines[0].productId"}},
		{"price moved", []domain.OpenLineInput{openLine(iceTea, "1", 4000)}, "PRICE_CHANGED", []string{"lines[0].unitPrice"}},
		{"too many lines", slices.Repeat([]domain.OpenLineInput{openLine(iceTea, "1", 5000)}, 201), kernel.CodeValidation, []string{"lines"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := domain.PriceOpenLines(tt.lines, saved, restaurant)
			if got := fieldsOf(t, err, tt.code); !slices.Equal(got, tt.want) {
				t.Errorf("fields = %v, want %v", got, tt.want)
			}
		})
	}
	// The same dish twice is fine at a table: merged tables have it so.
	if _, err := domain.PriceOpenLines([]domain.OpenLineInput{openLine(iceTea, "1", 5000), openLine(iceTea, "2", 5000)}, nil, restaurant); err != nil {
		t.Errorf("same dish twice: %v", err)
	}
}

func TestOpenOrder_UC17_MoveAndMerge(t *testing.T) {
	a := openAt(t, table1, openLine(pho, "1", 50000))
	b := openAt(t, table3, openLine(iceTea, "2", 5000), openLine(pho, "1", 50000))
	if err := b.MoveTo(table3, opened); err == nil {
		t.Error("moved to its own table")
	}
	other := kernel.NewID()
	if err := b.MoveTo(other, opened); err != nil || *b.State().TableID != other || b.State().Version != 3 {
		t.Errorf("move: %v, %+v", err, b.State())
	}

	cust := kernel.NewID()
	bs := b.State()
	bs.CustomerID, bs.Note = &cust, "khách quen"
	b = domain.RestoreOpenOrder(bs)
	if err := a.Absorb(a, opened); err == nil {
		t.Error("merged into itself")
	}
	if err := a.Absorb(b, opened); err != nil {
		t.Fatal(err)
	}
	s := a.State()
	got := make([]uuid.UUID, 0, len(s.Lines))
	for i, l := range s.Lines {
		if l.LineNo != i+1 {
			t.Errorf("line %d numbered %d", i, l.LineNo)
		}
		got = append(got, l.ProductID)
	}
	if !slices.Equal(got, []uuid.UUID{pho, iceTea, pho}) || *s.CustomerID != cust || s.Note != "khách quen" || s.Version != 3 ||
		*s.TableID != table1 {
		t.Errorf("merged = %+v", s)
	}
	if len(b.State().Lines) != 2 || b.State().Lines[0].LineNo != 1 {
		t.Error("merging changed the source")
	}

	big := openAt(t, table1, slices.Repeat([]domain.OpenLineInput{openLine(iceTea, "1", 5000)}, 199)...)
	if err := big.Absorb(b, opened); err == nil {
		t.Error("merged past 200 lines")
	}
}

// TestOpenOrder_UC17_Split: one of 3 phở goes to a new order without a
// table, to be paid on its own (M7 plan Q4).
func TestOpenOrder_UC17_Split(t *testing.T) {
	cust := kernel.NewID()
	o := openAt(t, table3, openLine(pho, "3", 50000), openLine(iceTea, "2", 5000))
	s := o.State()
	s.CustomerID = &cust
	o = domain.RestoreOpenOrder(s)

	id := kernel.NewID()
	at := opened.Add(time.Hour)
	split, err := o.SplitOff(id, []domain.SplitPart{{LineNo: 1, Quantity: "1"}, {LineNo: 2, Quantity: "2"}}, seller, at)
	if err != nil {
		t.Fatal(err)
	}
	left, got := o.State(), split.State()
	if len(left.Lines) != 1 || left.Lines[0].Quantity != kernel.QuantityOf(2) || left.Version != 3 {
		t.Errorf("left = %+v", left)
	}
	want := []domain.OpenLine{
		{LineNo: 1, ProductID: pho, ProductName: "Phở bò", Unit: "tô", Quantity: kernel.QuantityOf(1), UnitPrice: 50000},
		{LineNo: 2, ProductID: iceTea, ProductName: "Trà đá", Unit: "ly", Quantity: kernel.QuantityOf(2), UnitPrice: 5000},
	}
	if got.ID != id || got.TableID != nil || *got.CustomerID != cust || got.Version != 1 || !got.CreatedAt.Equal(at) ||
		got.CreatedBy != seller || !reflect.DeepEqual(got.Lines, want) {
		t.Errorf("split = %+v", got)
	}

	tests := []struct {
		name  string
		parts []domain.SplitPart
		want  []string
	}{
		{"nothing", nil, []string{"lines"}},
		{"everything", []domain.SplitPart{{LineNo: 1, Quantity: "2"}}, []string{"lines"}},
		{"more than ordered", []domain.SplitPart{{LineNo: 1, Quantity: "3"}}, []string{"lines[0].quantity"}},
		{"zero", []domain.SplitPart{{LineNo: 1, Quantity: "0"}}, []string{"lines[0].quantity"}},
		{"bad quantity", []domain.SplitPart{{LineNo: 1, Quantity: "1,5"}}, []string{"lines[0].quantity"}},
		{"unknown line", []domain.SplitPart{{LineNo: 9, Quantity: "1"}}, []string{"lines[0].lineNo"}},
		{"a line twice", []domain.SplitPart{{LineNo: 1, Quantity: "1"}, {LineNo: 1, Quantity: "1"}}, []string{"lines[1].lineNo"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			before := o.State()
			_, err := o.SplitOff(kernel.NewID(), tt.parts, seller, at)
			if got := fieldsOf(t, err, kernel.CodeValidation); !slices.Equal(got, tt.want) {
				t.Errorf("fields = %v, want %v", got, tt.want)
			}
			if !reflect.DeepEqual(o.State(), before) {
				t.Error("a failed split changed the order")
			}
		})
	}
}

// TestOpenOrder_UC17_Pay: paying an open order prices its saved lines as
// saved, under its id, even for a dish no longer sold (M7 plan Q11), and
// takes the recipe as it is now (BR-14).
func TestOpenOrder_UC17_Pay(t *testing.T) {
	o := openAt(t, table3, openLine(pho, "2", 50000), openLine(iceTea, "1", 5000))
	now := map[uuid.UUID]domain.Product{
		pho: {ID: pho, Name: "Phở bò đặc biệt", Unit: "tô", SellPrice: 60000, Tracking: domain.TrackingNone,
			Recipe: []domain.Ingredient{{ProductID: milk, Quantity: kernel.QuantityOf(1)}}},
		iceTea: restaurant[iceTea],
	}
	d, err := o.Draft(domain.OrderInput{Lines: []domain.LineInput{line(bread, "1", 1)}, Payments: []domain.PaymentInput{cash(105000, 105000)}})
	if err != nil {
		t.Fatal(err)
	}
	if d.ID() != o.State().ID {
		t.Error("the order is paid under another id")
	}
	p, err := d.Price(now, 0)
	if err != nil {
		t.Fatal(err)
	}
	if ls := p.Lines(); len(ls) != 2 || ls[0].ProductName != "Phở bò" || ls[0].UnitPrice != 50000 || p.Total() != 105000 {
		t.Errorf("lines = %+v", ls)
	}
	needs, err := p.IngredientNeeds(nil)
	if err != nil || len(needs) != 1 || needs[0].Quantity != kernel.QuantityOf(2) {
		t.Errorf("needs = %+v, %v", needs, err)
	}

	// A product gone from the store, or a serial one, cannot be paid.
	for name, products := range map[string]map[uuid.UUID]domain.Product{
		"gone":   {iceTea: restaurant[iceTea]},
		"serial": {pho: {ID: pho, Tracking: domain.TrackingSerial}, iceTea: restaurant[iceTea]},
	} {
		if _, err := d.Price(products, 0); !slices.Equal(fieldsOf(t, err, kernel.CodeValidation), []string{"lines[0].productId"}) {
			t.Errorf("%s: %v", name, err)
		}
	}
	empty := domain.NewOpenOrder(kernel.NewID(), household, store, &table1, seller, opened)
	if _, err := empty.Draft(domain.OrderInput{Payments: []domain.PaymentInput{cash(1, 1)}}); !slices.Equal(
		fieldsOf(t, err, kernel.CodeValidation), []string{"lines"}) {
		t.Errorf("empty: %v", err)
	}
}

func TestDiningTable_UC17_Q10(t *testing.T) {
	tb, err := domain.NewDiningTable(household, store, " Bàn 3 ", 2, opened)
	if err != nil {
		t.Fatal(err)
	}
	if tb.Name != "Bàn 3" || tb.SortOrder != 2 || tb.Status != domain.TableActive || tb.StoreID != store {
		t.Errorf("table = %+v", tb)
	}
	if _, err := domain.NewDiningTable(household, store, "", -1, opened); !slices.Equal(
		fieldsOf(t, err, kernel.CodeValidation), []string{"name", "sortOrder"}) {
		t.Errorf("err = %v", err)
	}
	if err := tb.Change(domain.TableInput{Name: "Bàn 3", Archived: true}, true); !errors.Is(err, domain.ErrTableBusy) || tb.Status != domain.TableActive {
		t.Errorf("archive with an open order: %v", err)
	}
	if err := tb.Change(domain.TableInput{Name: "Sân 1", SortOrder: 5, Archived: true}, false); err != nil ||
		tb.Status != domain.TableArchived || tb.Name != "Sân 1" || tb.SortOrder != 5 {
		t.Errorf("archive: %v, %+v", err, tb)
	}
	if err := tb.Change(domain.TableInput{Name: "Sân 1"}, false); err != nil || tb.Status != domain.TableActive {
		t.Errorf("back in use: %v", err)
	}
}

// TestIngredientCosts_UC11_BR10: a cup of 200 ml of milk at 30 đ and 15 g
// of tea at 400 đ costs 12.000 đ; an ingredient without a cost leaves its
// line without one (BR-28), and only its line.
func TestIngredientCosts_UC11_BR10(t *testing.T) {
	milk, tea := kernel.NewID(), kernel.NewID()
	needs := []domain.IngredientNeed{
		{LineNo: 1, ProductID: milk, PerServing: kernel.QuantityOf(200), Quantity: kernel.QuantityOf(600)},
		{LineNo: 1, ProductID: tea, PerServing: kernel.QuantityOf(15), Quantity: kernel.QuantityOf(45)},
		{LineNo: 2, ProductID: milk, PerServing: 500, Quantity: 500},
		{LineNo: 3, ProductID: tea, PerServing: 500, Quantity: 500},
		{LineNo: 3, ProductID: milk, PerServing: 500, Quantity: 500},
	}
	got, err := domain.IngredientCosts(needs, []domain.LineCost{{UnitCost: 30}, {UnitCost: 400}, {UnitCost: 3}, {Missing: true}, {UnitCost: 3}})
	want := map[int]domain.LineCost{1: {UnitCost: 12000}, 2: {UnitCost: 2}, 3: {Missing: true}}
	if err != nil || !maps.Equal(got, want) {
		t.Errorf("costs = %v, %v", got, err)
	}
	if _, err := domain.IngredientCosts(needs, nil); err == nil {
		t.Error("costs for other needs accepted")
	}
	huge := []domain.IngredientNeed{{LineNo: 2, PerServing: 1 << 40}, {LineNo: 2, PerServing: 1 << 40}}
	_, err = domain.IngredientCosts(huge, []domain.LineCost{{UnitCost: 1 << 52}, {UnitCost: 1 << 52}})
	if f := fieldsOf(t, err, domain.ErrOrderOverflow.Code); !slices.Equal(f, []string{"lines[1].quantity"}) {
		t.Errorf("overflow fields = %v", f)
	}
}

// TestOpenTableOrder_UC17: a table order opens at version 1 with its lines
// numbered, and comes to the sum of its lines.
func TestOpenTableOrder_UC17(t *testing.T) {
	table, pho := kernel.NewID(), kernel.NewID()
	o, err := domain.OpenTableOrder(kernel.NewID(), kernel.NewID(), kernel.NewID(), table, kernel.NewID(), time.Now(),
		domain.OpenOrderChange{Note: "Ít hành", Lines: []domain.OpenLine{
			{ProductID: pho, Quantity: kernel.QuantityOf(2), UnitPrice: 50000},
			{ProductID: pho, Quantity: 1500, UnitPrice: 3333},
		}})
	s := o.State()
	if err != nil || s.Version != 1 || *s.TableID != table || s.Lines[1].LineNo != 2 || s.Note != "Ít hành" {
		t.Fatalf("open = %+v, %v", s, err)
	}
	if got := s.Total(); got != 105000 { // 100.000 + 1,5 × 3.333 = 4.999,5 → 5.000
		t.Errorf("total = %d", got)
	}
	if _, err := domain.OpenTableOrder(kernel.NewID(), kernel.NewID(), kernel.NewID(), table, kernel.NewID(), time.Now(),
		domain.OpenOrderChange{Note: strings.Repeat("x", 501)}); err == nil {
		t.Error("long note accepted")
	}
}
