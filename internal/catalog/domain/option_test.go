package domain_test

import (
	"errors"
	"slices"
	"strconv"
	"testing"

	"github.com/google/uuid"

	"familyshop-hub/internal/catalog/domain"
	"familyshop-hub/internal/kernel"
)

var (
	pearls, milkID, drinkID, phoneID = kernel.NewID(), kernel.NewID(), kernel.NewID(), kernel.NewID()
	kinds                            = domain.IngredientKinds{
		pearls: domain.StockTrackingQuantity, milkID: domain.StockTrackingQuantity,
		drinkID: domain.StockTrackingNone, phoneID: domain.StockTrackingSerial,
	}
)

func ptr[T any](v T) *T { return &v }

func topping() domain.OptionGroupInput {
	return domain.OptionGroupInput{Name: "Topping", Selection: domain.SelectionMulti, MaxSelect: ptr(3),
		Options: []domain.OptionInput{
			{Name: "Trân châu", PriceDelta: 5000, Ingredients: []domain.IngredientInput{{ProductID: pearls, Quantity: "30"}}},
			{Name: "Thạch", PriceDelta: 5000},
			{Name: "Kem cheese", PriceDelta: 8000},
		}}
}

func newGroup(t *testing.T, in domain.OptionGroupInput) domain.OptionGroup {
	t.Helper()
	g, err := domain.NewOptionGroup(kernel.NewID(), kernel.NewID(), 2, in, kinds, now)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func TestNewOptionGroup_UC10(t *testing.T) {
	g := newGroup(t, topping())
	if g.Status != domain.SettingActive || g.SortOrder != 2 || g.Used || *g.MaxSelect != 3 || len(g.Options) != 3 {
		t.Fatalf("group = %+v", g)
	}
	o := g.Options[0]
	if o.Name != "Trân châu" || o.PriceDelta != 5000 || o.SortOrder != 0 || o.Status != domain.SettingActive ||
		!slices.Equal(o.Ingredients, []domain.Ingredient{{ProductID: pearls, Quantity: kernel.QuantityOf(30)}}) {
		t.Errorf("option = %+v", o)
	}
	if g.Options[2].SortOrder != 2 || g.Options[0].ID == g.Options[1].ID {
		t.Errorf("options = %+v", g.Options)
	}

	size := domain.OptionGroupInput{Name: " Size ", Selection: domain.SelectionSingle, Required: true,
		Options: []domain.OptionInput{{Name: "M"}, {Name: "L", PriceDelta: 6000}}}
	if g := newGroup(t, size); g.Name != "Size" || !g.Required || g.MaxSelect != nil {
		t.Errorf("size = %+v", g)
	}
}

func TestNewOptionGroup_UC10_Invalid(t *testing.T) {
	tests := []struct {
		name   string
		change func(*domain.OptionGroupInput)
		want   []string
	}{
		{"no name", func(in *domain.OptionGroupInput) { in.Name = " " }, []string{"name"}},
		{"no options", func(in *domain.OptionGroupInput) { in.Options = nil }, []string{"maxSelect", "options"}},
		{"multi without maximum", func(in *domain.OptionGroupInput) { in.MaxSelect = nil }, []string{"maxSelect"}},
		{"maximum above the options", func(in *domain.OptionGroupInput) { in.MaxSelect = ptr(4) }, []string{"maxSelect"}},
		{"maximum zero", func(in *domain.OptionGroupInput) { in.MaxSelect = ptr(0) }, []string{"maxSelect"}},
		{"single with maximum", func(in *domain.OptionGroupInput) { in.Selection = domain.SelectionSingle }, []string{"maxSelect"}},
		{"unknown selection", func(in *domain.OptionGroupInput) { in.Selection = 0 }, []string{"selection"}},
		{"same name, other case", func(in *domain.OptionGroupInput) { in.Options[1].Name = "trân châu" }, []string{"options[1].name"}},
		{"negative price", func(in *domain.OptionGroupInput) { in.Options[1].PriceDelta = -1 }, []string{"options[1].priceDelta"}},
		{"price too high", func(in *domain.OptionGroupInput) { in.Options[1].PriceDelta = 100_000_001 }, []string{"options[1].priceDelta"}},
		{"unknown option id", func(in *domain.OptionGroupInput) { in.Options[1].ID = ptr(kernel.NewID()) }, []string{"options[1].id"}},
		{"ingredient of another store", func(in *domain.OptionGroupInput) {
			in.Options[1].Ingredients = []domain.IngredientInput{{ProductID: kernel.NewID(), Quantity: "1"}}
		}, []string{"options[1].ingredients[0].productId"}},
		{"ingredient not counted", func(in *domain.OptionGroupInput) {
			in.Options[1].Ingredients = []domain.IngredientInput{{ProductID: drinkID, Quantity: "1"}, {ProductID: phoneID, Quantity: "1"}}
		}, []string{"options[1].ingredients[0].productId", "options[1].ingredients[1].productId"}},
		{"ingredient twice", func(in *domain.OptionGroupInput) {
			in.Options[0].Ingredients = append(in.Options[0].Ingredients, domain.IngredientInput{ProductID: pearls, Quantity: "5"})
		}, []string{"options[0].ingredients[1].productId"}},
		{"bad amounts", func(in *domain.OptionGroupInput) {
			in.Options[1].Ingredients = []domain.IngredientInput{{ProductID: milkID, Quantity: "0"}, {ProductID: pearls, Quantity: "0.0001"}}
		}, []string{"options[1].ingredients[0].quantity", "options[1].ingredients[1].quantity"}},
		{"amount too large", func(in *domain.OptionGroupInput) {
			in.Options[1].Ingredients = []domain.IngredientInput{{ProductID: milkID, Quantity: "1000000000.001"}}
		}, []string{"options[1].ingredients[0].quantity"}},
		{"too many ingredients", func(in *domain.OptionGroupInput) {
			for range 11 {
				in.Options[1].Ingredients = append(in.Options[1].Ingredients, domain.IngredientInput{ProductID: milkID, Quantity: "1"})
			}
		}, []string{"options[1].ingredients"}},
		{"too many options", func(in *domain.OptionGroupInput) {
			for i := range 48 {
				in.Options = append(in.Options, domain.OptionInput{Name: "Thêm " + strconv.Itoa(i)})
			}
		}, []string{"options"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := topping()
			tt.change(&in)
			_, err := domain.NewOptionGroup(kernel.NewID(), kernel.NewID(), 0, in, kinds, now)
			if got := fieldsOf(t, err); !slices.Equal(got, tt.want) {
				t.Errorf("fields = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestOptionGroup_Replace_UC10: options named by id change, new ones are
// added, the ones left out go unless ordered, which are archived (Q5).
func TestOptionGroup_Replace_UC10(t *testing.T) {
	g := newGroup(t, topping())
	pearl, jelly, cheese := g.Options[0], g.Options[1], g.Options[2]
	g.Options[1].Used = true // jelly was ordered

	in := domain.OptionGroupInput{Name: "Topping", Selection: domain.SelectionMulti, MaxSelect: ptr(2),
		Options: []domain.OptionInput{
			{ID: &cheese.ID, Name: "Kem phô mai", PriceDelta: 9000},
			{Name: "Pudding", PriceDelta: 6000},
		}}
	if err := g.Replace(in, kinds); err != nil {
		t.Fatal(err)
	}
	ids := func(opts []domain.Option) []uuid.UUID {
		var out []uuid.UUID
		for _, o := range opts {
			out = append(out, o.ID)
		}
		return out
	}
	got := ids(g.Options)
	if len(got) != 3 || got[0] != cheese.ID || got[2] != jelly.ID || slices.Contains(got, pearl.ID) {
		t.Fatalf("options = %+v", g.Options)
	}
	if o := g.Options[0]; o.Name != "Kem phô mai" || o.PriceDelta != 9000 || o.SortOrder != 0 {
		t.Errorf("changed = %+v", o)
	}
	if o := g.Options[1]; o.Name != "Pudding" || o.Status != domain.SettingActive || o.SortOrder != 1 {
		t.Errorf("added = %+v", o)
	}
	if o := g.Options[2]; o.Status != domain.SettingArchived || !o.Used || o.SortOrder != 2 {
		t.Errorf("archived = %+v", o)
	}

	// An archived option cannot come back by id, and stays archived.
	in.Options = append(in.Options, domain.OptionInput{ID: &jelly.ID, Name: "Thạch"})
	if f := fieldsOf(t, g.Replace(in, kinds)); !slices.Equal(f, []string{"options[2].id"}) {
		t.Errorf("fields = %v", f)
	}
	in.Options = in.Options[:2]
	in.Options[1].ID = &g.Options[1].ID
	if err := g.Replace(in, kinds); err != nil || len(g.Options) != 3 || g.Options[2].ID != jelly.ID {
		t.Errorf("err = %v, options = %+v", err, g.Options)
	}

	// A failed change leaves the group as it was.
	before := g
	bad := in
	bad.Name = ""
	if err := g.Replace(bad, kinds); err == nil || g.Name != before.Name || len(g.Options) != len(before.Options) {
		t.Errorf("err = %v, group = %+v", err, g)
	}
	// The same option twice.
	twice := in
	twice.Options = []domain.OptionInput{{ID: &cheese.ID, Name: "A"}, {ID: &cheese.ID, Name: "B"}}
	if f := fieldsOf(t, g.Replace(twice, kinds)); !slices.Equal(f, []string{"options[1].id"}) {
		t.Errorf("fields = %v", f)
	}
}

func TestOptionGroup_Retire_Q5(t *testing.T) {
	g := newGroup(t, topping())
	if !g.Retire() || g.Status != domain.SettingActive {
		t.Errorf("never ordered: deleted, got status %d", g.Status)
	}
	g.Used = true
	if g.Retire() || g.Status != domain.SettingArchived {
		t.Errorf("ordered: archived, got status %d", g.Status)
	}
}

func TestNewRecipe_UC11_BR34(t *testing.T) {
	r, err := domain.NewRecipe(drinkID, domain.StockTrackingNone, []domain.IngredientInput{
		{ProductID: milkID, Quantity: "200"}, {ProductID: pearls, Quantity: "0.5"},
	}, kinds)
	if err != nil {
		t.Fatal(err)
	}
	want := []domain.Ingredient{{ProductID: milkID, Quantity: 200_000}, {ProductID: pearls, Quantity: 500}}
	if r.ProductID != drinkID || !slices.Equal(r.Lines, want) {
		t.Errorf("recipe = %+v", r)
	}
	if r, err := domain.NewRecipe(drinkID, domain.StockTrackingNone, nil, kinds); err != nil || len(r.Lines) != 0 {
		t.Errorf("no lines: %+v, %v", r, err)
	}
}

func TestNewRecipe_UC11_Invalid(t *testing.T) {
	// Only a product without stock of its own has one (Q7); taking the
	// recipe away is always allowed.
	for _, tr := range []domain.StockTracking{domain.StockTrackingQuantity, domain.StockTrackingSerial} {
		_, err := domain.NewRecipe(milkID, tr, []domain.IngredientInput{{ProductID: pearls, Quantity: "1"}}, kinds)
		if !errors.Is(err, domain.ErrRecipeNotAllowed) {
			t.Errorf("tracking %d: err = %v", tr, err)
		}
		if _, err := domain.NewRecipe(milkID, tr, nil, kinds); err != nil {
			t.Errorf("tracking %d, no lines: %v", tr, err)
		}
	}
	tests := []struct {
		name  string
		lines []domain.IngredientInput
		want  []string
	}{
		{"itself", []domain.IngredientInput{{ProductID: drinkID, Quantity: "1"}}, []string{"lines[0].productId"}},
		{"a serial product", []domain.IngredientInput{{ProductID: phoneID, Quantity: "1"}}, []string{"lines[0].productId"}},
		{"twice", []domain.IngredientInput{{ProductID: milkID, Quantity: "1"}, {ProductID: milkID, Quantity: "2"}}, []string{"lines[1].productId"}},
		{"zero", []domain.IngredientInput{{ProductID: milkID, Quantity: "0"}}, []string{"lines[0].quantity"}},
		{"negative", []domain.IngredientInput{{ProductID: milkID, Quantity: "-1"}}, []string{"lines[0].quantity"}},
		{"not a number", []domain.IngredientInput{{ProductID: milkID, Quantity: "abc"}}, []string{"lines[0].quantity"}},
		{"too many", slices.Repeat([]domain.IngredientInput{{ProductID: milkID, Quantity: "1"}}, 31), []string{"lines"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := domain.NewRecipe(drinkID, domain.StockTrackingNone, tt.lines, kinds)
			if got := fieldsOf(t, err); !slices.Equal(got, tt.want) {
				t.Errorf("fields = %v, want %v", got, tt.want)
			}
		})
	} // The drink is no ingredient of its own, whatever its kind says.
	_, err := domain.NewRecipe(drinkID, domain.StockTrackingNone, []domain.IngredientInput{{ProductID: drinkID, Quantity: "1"}},
		domain.IngredientKinds{drinkID: domain.StockTrackingQuantity})
	var e *kernel.Error
	if !errors.As(err, &e) || e.Fields[0].Message != "Món không làm nguyên liệu của chính nó" {
		t.Errorf("itself: %v", err)
	}
}

func TestCheckOptionGroupLinks_UC10(t *testing.T) {
	size, topping := kernel.NewID(), kernel.NewID()
	active := map[uuid.UUID]bool{size: true, topping: true}
	if err := domain.CheckOptionGroupLinks(domain.StockTrackingNone, []uuid.UUID{topping, size}, active); err != nil {
		t.Errorf("two groups: %v", err)
	}
	if err := domain.CheckOptionGroupLinks(domain.StockTrackingSerial, nil, active); err != nil {
		t.Errorf("a phone without options: %v", err)
	}
	tests := []struct {
		name     string
		tracking domain.StockTracking
		ids      []uuid.UUID
		want     []string
	}{
		{"a phone", domain.StockTrackingSerial, []uuid.UUID{size}, []string{"groupIds"}},
		{"too many", domain.StockTrackingQuantity, slices.Repeat([]uuid.UUID{size}, 11), slices.Concat([]string{"groupIds"},
			[]string{"groupIds[10]", "groupIds[1]", "groupIds[2]", "groupIds[3]", "groupIds[4]", "groupIds[5]", "groupIds[6]", "groupIds[7]", "groupIds[8]", "groupIds[9]"})},
		{"twice", domain.StockTrackingNone, []uuid.UUID{size, size}, []string{"groupIds[1]"}},
		{"not in use", domain.StockTrackingNone, []uuid.UUID{kernel.NewID()}, []string{"groupIds[0]"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := fieldsOf(t, domain.CheckOptionGroupLinks(tt.tracking, tt.ids, active)); !slices.Equal(got, tt.want) {
				t.Errorf("fields = %v, want %v", got, tt.want)
			}
		})
	}
}

// TestRecipe_Cost_UC11_BR10: 200 ml of milk at 30 đ and 15 g of tea at
// 400 đ make 12.000 đ a cup; 0.5 g at 3 đ rounds half away to 2 đ.
func TestRecipe_Cost_UC11_BR10(t *testing.T) {
	milk, tea, salt := kernel.NewID(), kernel.NewID(), kernel.NewID()
	r := domain.Recipe{Lines: []domain.Ingredient{{ProductID: milk, Quantity: kernel.QuantityOf(200)}, {ProductID: tea, Quantity: kernel.QuantityOf(15)}}}
	costs := map[uuid.UUID]kernel.Money{milk: 30, tea: 400, salt: 3}
	if c, missing, err := r.Cost(costs); c != 12000 || missing || err != nil {
		t.Errorf("cost = %d, %v, %v", c, missing, err)
	}
	half := domain.Recipe{Lines: []domain.Ingredient{{ProductID: salt, Quantity: 500}}}
	if c, _, _ := half.Cost(costs); c != 2 {
		t.Errorf("half = %d", c)
	}
	delete(costs, tea)
	if c, missing, err := r.Cost(costs); c != 0 || !missing || err != nil {
		t.Errorf("BR-28: cost = %d, %v, %v", c, missing, err)
	}
	huge := domain.Recipe{Lines: []domain.Ingredient{{ProductID: milk, Quantity: 1 << 40}, {ProductID: tea, Quantity: 1 << 40}}}
	if _, _, err := huge.Cost(map[uuid.UUID]kernel.Money{milk: 1 << 52, tea: 1 << 52}); !errors.Is(err, kernel.ErrOverflow) {
		t.Errorf("overflow: %v", err)
	}
}
