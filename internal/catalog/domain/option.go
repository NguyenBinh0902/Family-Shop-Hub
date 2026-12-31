package domain

import (
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"familyshop-hub/internal/kernel"
)

// Limits of an option group (M7 plan Q5).
const (
	maxOptions           = 50
	maxOptionIngredients = 10
	// maxPriceDelta is what one option may add to a price.
	maxPriceDelta kernel.Money = 100_000_000
	// maxIngredientQuantity keeps a serving's amount far from int64 limits,
	// so that it times any quantity sold is checked, not wrapped: a billion
	// units of anything is beyond a serving.
	maxIngredientQuantity kernel.Quantity = 1_000_000_000_000
)

// Selection is how many options of a group a line may take. The zero value
// is invalid.
type Selection int

// Selections.
const (
	SelectionUnknown Selection = iota
	SelectionSingle            // at most one, such as Size
	SelectionMulti             // up to the group's maximum, such as Topping
)

// SettingStatus is whether an option group, an option or a dining table is
// in use. One that was ever ordered is archived instead of deleted, so old
// orders keep making sense (M7 plan Q5). The zero value is invalid.
type SettingStatus int

// Setting statuses.
const (
	SettingUnknown SettingStatus = iota
	SettingActive
	SettingArchived
)

// Ingredient is an amount of a QUANTITY product that a serving takes from
// stock, in thousandths of its unit (BR-14, BR-34).
type Ingredient struct {
	ProductID uuid.UUID
	Quantity  kernel.Quantity
}

// IngredientInput is an ingredient as a form gives it: the amount is the
// decimal text of a Quantity.
type IngredientInput struct {
	ProductID uuid.UUID
	Quantity  string
}

// OptionInput is one option of a group form. ID names an option of the
// group being changed; nil adds one.
type OptionInput struct {
	ID          *uuid.UUID
	Name        string
	PriceDelta  int64
	Ingredients []IngredientInput
}

// OptionGroupInput is an option group form, with all its options in display
// order (M7 plan Q5).
type OptionGroupInput struct {
	Name      string
	Selection Selection
	Required  bool
	MaxSelect *int // MULTI only: how many options a line may take
	Options   []OptionInput
}

// Option is a choice of a group, such as L or Trân châu.
type Option struct {
	ID          uuid.UUID
	Name        string
	PriceDelta  kernel.Money // added to the product's price (BR-16)
	SortOrder   int
	Status      SettingStatus
	Used        bool // on an open or completed order: archived, not deleted
	Ingredients []Ingredient
}

// OptionGroup is a set of options a product may carry (UC-10). Options
// holds the archived ones too, after the active ones.
type OptionGroup struct {
	ID, HouseholdID, StoreID uuid.UUID
	Name                     string
	Selection                Selection
	Required                 bool
	MaxSelect                *int
	SortOrder                int
	Status                   SettingStatus
	Used                     bool
	CreatedAt                time.Time
	Options                  []Option
}

// IngredientKinds gives the stock tracking of the store's products by id,
// for the products a form names; a product of another store is absent.
type IngredientKinds map[uuid.UUID]StockTracking

// NewOptionGroup checks a new group of the store and gives it and its
// options fresh ids (UC-10).
func NewOptionGroup(householdID, storeID uuid.UUID, sortOrder int, in OptionGroupInput, kinds IngredientKinds, now time.Time) (OptionGroup, error) {
	g := OptionGroup{ID: kernel.NewID(), HouseholdID: householdID, StoreID: storeID, SortOrder: sortOrder,
		Status: SettingActive, CreatedAt: now}
	if err := g.Replace(in, kinds); err != nil {
		return OptionGroup{}, err
	}
	return g, nil
}

// Replace sets the group to the form (M7 plan Q5): an option the form names
// by id is changed, one without an id is added, and an active option it
// leaves out is deleted, or archived if it was ever ordered. It reports
// every problem at once and changes nothing if there is one.
func (g *OptionGroup) Replace(in OptionGroupInput, kinds IngredientKinds) error {
	var f fieldErrors
	next := *g
	next.Name = f.text("name", in.Name, 1, 60)
	next.Selection, next.Required, next.MaxSelect = in.Selection, in.Required, nil
	switch {
	case len(in.Options) == 0:
		f.add("options", "Nhóm cần ít nhất một lựa chọn")
	case len(in.Options) > maxOptions:
		f.add("options", fmt.Sprintf("Một nhóm tối đa %d lựa chọn", maxOptions))
	}
	switch in.Selection {
	case SelectionSingle:
		if in.MaxSelect != nil {
			f.add("maxSelect", "Chỉ nhóm chọn nhiều mới có số lựa chọn tối đa")
		}
	case SelectionMulti:
		switch m := in.MaxSelect; {
		case m == nil:
			f.add("maxSelect", "Hãy nhập số lựa chọn tối đa")
		case *m < 1 || *m > max(len(in.Options), 1):
			f.add("maxSelect", fmt.Sprintf("Số lựa chọn tối đa từ 1 đến %d", max(len(in.Options), 1)))
		default:
			m := *m
			next.MaxSelect = &m
		}
	default:
		f.add("selection", "Cách chọn không hợp lệ")
	}

	current := map[uuid.UUID]Option{}
	for _, o := range g.Options {
		current[o.ID] = o
	}
	names, kept := map[string]bool{}, map[uuid.UUID]bool{}
	next.Options = nil
	for i, oi := range in.Options {
		field := fmt.Sprintf("options[%d].", i)
		o := Option{ID: kernel.NewID(), SortOrder: i, Status: SettingActive}
		if oi.ID != nil {
			old, ok := current[*oi.ID]
			switch {
			case !ok || old.Status != SettingActive:
				f.add(field+"id", "Lựa chọn không còn trong nhóm")
			case kept[*oi.ID]:
				f.add(field+"id", "Lựa chọn đã có ở dòng khác")
			}
			kept[*oi.ID] = true
			o.ID, o.Used = *oi.ID, old.Used
		}
		o.Name = f.text(field+"name", oi.Name, 1, 60)
		if key := strings.ToLower(o.Name); o.Name != "" && names[key] {
			f.add(field+"name", "Đã có lựa chọn cùng tên")
		} else {
			names[key] = true
		}
		o.PriceDelta = kernel.Money(oi.PriceDelta)
		if o.PriceDelta < 0 || o.PriceDelta > maxPriceDelta {
			f.add(field+"priceDelta", "Giá cộng thêm từ 0 đến 100 triệu đồng")
		}
		o.Ingredients = checkIngredients(&f, field+"ingredients", oi.Ingredients, maxOptionIngredients, uuid.Nil, kinds)
		next.Options = append(next.Options, o)
	}
	if err := f.err(); err != nil {
		return err
	}
	// Options left out go, unless an order has them; archived ones stay.
	for _, o := range g.Options {
		if kept[o.ID] || (o.Status == SettingActive && !o.Used) {
			continue
		}
		o.Status = SettingArchived
		o.SortOrder = len(next.Options)
		next.Options = append(next.Options, o)
	}
	*g = next
	return nil
}

// Retire is what deleting the group does (M7 plan Q5): a group never
// ordered is deleted (true), one that was is archived with its options.
func (g *OptionGroup) Retire() (deleted bool) {
	if !g.Used {
		return true
	}
	g.Status = SettingArchived
	return false
}

// checkIngredients checks a list of ingredients: QUANTITY products of the
// store (BR-14), each once, other than self, in amounts above zero (BR-34).
func checkIngredients(f *fieldErrors, field string, in []IngredientInput, limit int, self uuid.UUID, kinds IngredientKinds) []Ingredient {
	if len(in) > limit {
		f.add(field, fmt.Sprintf("Tối đa %d nguyên liệu", limit))
		return nil
	}
	out := make([]Ingredient, 0, len(in))
	seen := map[uuid.UUID]bool{}
	for j, ii := range in {
		at := fmt.Sprintf("%s[%d].", field, j)
		kind, ok := kinds[ii.ProductID]
		switch {
		case ii.ProductID == self:
			f.add(at+"productId", "Món không làm nguyên liệu của chính nó")
		case !ok:
			f.add(at+"productId", "Không tìm thấy nguyên liệu ở cửa hàng")
		case kind != StockTrackingQuantity:
			f.add(at+"productId", "Nguyên liệu phải là sản phẩm theo dõi tồn theo số lượng")
		case seen[ii.ProductID]:
			f.add(at+"productId", "Nguyên liệu đã có ở dòng khác")
		}
		seen[ii.ProductID] = true
		q, err := kernel.ParseQuantity(strings.TrimSpace(ii.Quantity))
		switch {
		case err != nil:
			f.add(at+"quantity", "Định lượng tối đa 3 chữ số thập phân")
		case q <= 0:
			f.add(at+"quantity", "Định lượng phải lớn hơn 0")
		case q > maxIngredientQuantity:
			f.add(at+"quantity", "Định lượng quá lớn")
		}
		out = append(out, Ingredient{ProductID: ii.ProductID, Quantity: q})
	}
	return out
}

// maxProductOptionGroups bounds the groups one product carries.
const maxProductOptionGroups = 10

// CheckOptionGroupLinks checks the groups a product is to carry, in the
// order the till shows them (UC-10): active groups of the store, each once.
// A serial product is sold unit by unit and takes no options.
func CheckOptionGroupLinks(tracking StockTracking, ids []uuid.UUID, active map[uuid.UUID]bool) error {
	var f fieldErrors
	switch {
	case tracking == StockTrackingSerial && len(ids) > 0:
		f.add("groupIds", "Hàng có serial không có tùy chọn")
	case len(ids) > maxProductOptionGroups:
		f.add("groupIds", fmt.Sprintf("Một món tối đa %d nhóm tùy chọn", maxProductOptionGroups))
	}
	seen := map[uuid.UUID]bool{}
	for i, id := range ids {
		field := fmt.Sprintf("groupIds[%d]", i)
		switch {
		case !active[id]:
			f.add(field, "Nhóm tùy chọn không còn dùng")
		case seen[id]:
			f.add(field, "Nhóm đã có ở trên")
		}
		seen[id] = true
	}
	return f.err()
}
