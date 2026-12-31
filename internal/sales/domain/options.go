package domain

import (
	"cmp"
	"fmt"
	"math"
	"slices"

	"github.com/google/uuid"

	"familyshop-hub/internal/kernel"
)

// maxLineOptions bounds the options on one line; no menu has more.
const maxLineOptions = 20

// OptionGroup is a group of options a product carries, as the till sees it
// (UC-10): only groups in use, with their options in use, in display order.
type OptionGroup struct {
	ID        uuid.UUID
	Name      string
	Multi     bool // MULTI: up to MaxSelect options; SINGLE: at most one
	Required  bool // at least one option
	MaxSelect int  // MULTI only
	Options   []Option
}

// Option is a choice of a group and what it adds to the price (BR-16).
type Option struct {
	ID         uuid.UUID
	Name       string
	PriceDelta kernel.Money
}

// LineOption is an option as a line keeps it: what it was when sold
// (BR-16). It is stored as JSON, hence the tags.
type LineOption struct {
	OptionID   uuid.UUID    `json:"optionId"`
	Group      string       `json:"group"`
	Name       string       `json:"name"`
	PriceDelta kernel.Money `json:"priceDelta"`
}

// Ingredient is an amount of a QUANTITY product one serving takes from
// stock, in thousandths of its unit (BR-14, BR-34).
type Ingredient struct {
	ProductID uuid.UUID
	Quantity  kernel.Quantity
}

// IngredientNeed is what a line takes from stock of one ingredient: the
// amount a serving takes and that times the quantity sold (UC-11).
type IngredientNeed struct {
	LineNo     int
	ProductID  uuid.UUID
	PerServing kernel.Quantity
	Quantity   kernel.Quantity
}

// chooseOptions checks the options a line names against the product's
// groups (M7 plan Q6) and returns them as the line keeps them, in display
// order, with what they add to the price. A problem is returned as the
// message for the line's optionIds field.
func (p Product) chooseOptions(ids []uuid.UUID) ([]LineOption, kernel.Money, string) {
	type place struct{ group, option int }
	where := map[uuid.UUID]place{}
	for gi, g := range p.OptionGroups {
		for oi, o := range g.Options {
			where[o.ID] = place{gi, oi}
		}
	}
	chosen := make([]place, 0, len(ids))
	count := make([]int, len(p.OptionGroups))
	for _, id := range ids {
		at, ok := where[id]
		if !ok {
			return nil, 0, "Có lựa chọn không còn bán cho món này"
		}
		chosen = append(chosen, at)
		count[at.group]++
	}
	for gi, g := range p.OptionGroups {
		switch n := count[gi]; {
		case g.Required && n == 0:
			return nil, 0, "Hãy chọn " + g.Name
		case !g.Multi && n > 1:
			return nil, 0, g.Name + " chỉ chọn một"
		case g.Multi && n > g.MaxSelect:
			return nil, 0, fmt.Sprintf("%s chọn tối đa %d", g.Name, g.MaxSelect)
		}
	}
	slices.SortFunc(chosen, func(a, b place) int {
		return cmp.Or(cmp.Compare(a.group, b.group), cmp.Compare(a.option, b.option))
	})
	var delta kernel.Money
	var out []LineOption // nil without options, as a line of M4 keeps
	for _, at := range chosen {
		g := p.OptionGroups[at.group]
		o := g.Options[at.option]
		delta += o.PriceDelta // at most 20 × 100 million: no overflow
		out = append(out, LineOption{OptionID: o.ID, Group: g.Name, Name: o.Name, PriceDelta: o.PriceDelta})
	}
	return out, delta, ""
}

// optionIDs lists the ids of options as a line keeps them.
func optionIDs(opts []LineOption) []uuid.UUID {
	if len(opts) == 0 {
		return nil
	}
	ids := make([]uuid.UUID, len(opts))
	for i, o := range opts {
		ids[i] = o.OptionID
	}
	return ids
}

// IngredientNeeds works out what each line takes from stock (BR-14, M7
// plan Q8): the product's recipe and the ingredients of the line's options,
// as they are now, per serving and times the quantity sold, ingredient by
// ingredient in the order first named. optionIngredients must hold the
// ingredients of every option on the order that has any. Complete then
// expects the cost of exactly these lines' ingredients.
func (p *PricedOrder) IngredientNeeds(optionIngredients map[uuid.UUID][]Ingredient) ([]IngredientNeed, error) {
	var needs []IngredientNeed
	var f []kernel.FieldError
	lines := map[int]bool{}
	for i, l := range p.lines {
		all := slices.Clone(l.recipe)
		for _, o := range l.Options {
			all = append(all, optionIngredients[o.OptionID]...)
		}
		var perLine []IngredientNeed
		at := map[uuid.UUID]int{}
		for _, in := range all {
			if j, ok := at[in.ProductID]; ok {
				perLine[j].PerServing += in.Quantity // each far below int64 limits
				continue
			}
			at[in.ProductID] = len(perLine)
			perLine = append(perLine, IngredientNeed{LineNo: l.LineNo, ProductID: in.ProductID, PerServing: in.Quantity})
		}
		overflow := false
		for j := range perLine {
			q, err := perLine[j].PerServing.Mul(l.Quantity)
			if err != nil {
				overflow = true
				break
			}
			perLine[j].Quantity = q
		}
		if overflow {
			f = append(f, kernel.FieldError{Field: fmt.Sprintf("lines[%d].quantity", i), Message: "Số lượng quá lớn"})
			continue
		}
		// An amount that rounds to nothing takes nothing (a movement is
		// never zero, BR-37).
		perLine = slices.DeleteFunc(perLine, func(n IngredientNeed) bool { return n.Quantity == 0 })
		if len(perLine) > 0 {
			lines[l.LineNo] = true
		}
		needs = append(needs, perLine...)
	}
	if f != nil {
		return nil, ErrOrderOverflow.WithFields(f...)
	}
	p.needs = lines
	return needs, nil
}

// IngredientCosts prices a serving of each line from what its ingredients
// cost (BR-10, M7 plan Q8): costs holds the average cost of each need's
// ingredient, in the order of needs. Each ingredient's amount per serving
// times its cost is rounded to the đồng (BR-33) and summed, as the recipe
// screen estimates it; one without a cost leaves the line without one
// (BR-28). The result is what Complete takes as Ingredients.
func IngredientCosts(needs []IngredientNeed, costs []LineCost) (map[int]LineCost, error) {
	if len(costs) != len(needs) {
		return nil, fmt.Errorf("sales: %d ingredient costs for %d needs", len(costs), len(needs))
	}
	out := map[int]LineCost{}
	for i, n := range needs {
		line := out[n.LineNo]
		c := costs[i]
		switch {
		case c.UnitCost < 0 || (c.Missing && c.UnitCost != 0):
			return nil, fmt.Errorf("sales: bad cost %+v for ingredient %s", c, n.ProductID)
		case line.Missing || c.Missing:
			line = LineCost{Missing: true}
		default:
			v, err := kernel.MulDivRound(int64(n.PerServing), int64(c.UnitCost), kernel.QuantityScale)
			if err == nil && v > math.MaxInt64-int64(line.UnitCost) {
				err = kernel.ErrOverflow
			}
			if err != nil {
				return nil, ErrOrderOverflow.WithFields(kernel.FieldError{
					Field: fmt.Sprintf("lines[%d].quantity", n.LineNo-1), Message: "Giá vốn quá lớn"})
			}
			line.UnitCost += kernel.Money(v)
		}
		out[n.LineNo] = line
	}
	return out, nil
}
