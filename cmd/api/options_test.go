package main

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"familyshop-hub/internal/platform/httpapi"
)

func (e *env) optionGroups(p person, st httpapi.Store, query string) []httpapi.OptionGroup {
	e.t.Helper()
	r := e.do("GET", storePath(st, "/option-groups"+query), p.token, nil)
	r.want(http.StatusOK, "")
	return decode[[]httpapi.OptionGroup](e.t, r)
}

func groupNames(gs []httpapi.OptionGroup) string {
	var out []string
	for _, g := range gs {
		names := make([]string, 0, len(g.Options))
		for _, o := range g.Options {
			s := o.Name
			if o.PriceDelta > 0 {
				s += " +" + itoa(int(o.PriceDelta))
			}
			if o.Status == httpapi.SettingStatusARCHIVED {
				s += " (ngưng)"
			}
			names = append(names, s)
		}
		out = append(out, g.Name+": "+strings.Join(names, ", "))
	}
	return strings.Join(out, "; ")
}

func optionID(g httpapi.OptionGroup, name string) uuid.UUID {
	for _, o := range g.Options {
		if o.Name == name {
			return o.Id
		}
	}
	panic("no option " + name)
}

func drinkInput(name string, price int64) map[string]any {
	return milkInput(map[string]any{"stockTracking": "NONE", "name": name, "unit": "ly", "sellPrice": price,
		"isSellable": true, "minStock": nil})
}

func toppingInput(pearls httpapi.Product, extra ...map[string]any) map[string]any {
	options := []map[string]any{
		{"name": "Trân châu", "priceDelta": 5000, "ingredients": []map[string]any{{"productId": pearls.Id, "quantity": "30"}}},
		{"name": "Thạch", "priceDelta": 5000},
		{"name": "Kem cheese", "priceDelta": 8000},
	}
	options = append(options, extra...)
	return map[string]any{"name": "Topping", "selection": "MULTI", "required": false, "maxSelect": 3, "options": options}
}

// TestOptions_UC10_Q5: a milk tea shop starts with Size and Mức đường
// (M7 plan Q13); the manager adds Topping with pearls taking 30 g.
func TestOptions_UC10_Q5(t *testing.T) {
	e := newEnv(t)
	boss, staff := e.person(phone), e.person("0902222222")
	st := e.newStore(boss, "fnb.milk_tea")
	e.member(staff, boss.household, st.Id, "STAFF")
	if got := groupNames(e.optionGroups(staff, st, "")); got != "Size: M, L +6000; Mức đường: Ít đường, Bình thường" {
		t.Fatalf("seeded = %s", got)
	}
	pearls := e.newProduct(boss, st, milkInput(map[string]any{"name": "Trân châu đen", "unit": "g"}))
	tea := e.newProduct(boss, st, drinkInput("Trà sữa", 25000))

	r := e.do("POST", storePath(st, "/option-groups"), boss.token, toppingInput(pearls))
	r.want(http.StatusCreated, "")
	topping := decode[httpapi.OptionGroup](t, r)
	if topping.SortOrder != 2 || topping.Selection != httpapi.MULTI || *topping.MaxSelect != 3 ||
		topping.Options[0].Ingredients[0] != (httpapi.OptionIngredient{ProductId: pearls.Id, ProductName: "Trân châu đen", Unit: "g", Quantity: "30"}) {
		t.Errorf("topping = %+v", topping)
	}

	// Refused: staff, a name taken, an ingredient without counted stock.
	e.do("POST", storePath(st, "/option-groups"), staff.token, toppingInput(pearls)).want(http.StatusForbidden, "FORBIDDEN")
	wantField(t, e.do("POST", storePath(st, "/option-groups"), boss.token, toppingInput(pearls)), "name")
	bad := toppingInput(pearls)
	bad["name"] = "Thêm"
	bad["options"] = []map[string]any{{"name": "Trà", "priceDelta": 0, "ingredients": []map[string]any{{"productId": tea.Id, "quantity": "1"}}}}
	wantField(t, e.do("POST", storePath(st, "/option-groups"), boss.token, bad), "options[0].ingredients[0].productId")

	// Two options may swap names in one edit.
	sizes := e.optionGroups(boss, st, "")[0]
	m, l := optionID(sizes, "M"), optionID(sizes, "L")
	r = e.do("PUT", storePath(st, "/option-groups/"+sizes.Id.String()), boss.token, map[string]any{
		"name": "Size", "selection": "SINGLE", "required": true,
		"options": []map[string]any{{"id": m, "name": "L", "priceDelta": 6000}, {"id": l, "name": "M", "priceDelta": 0}},
	})
	r.want(http.StatusOK, "")
	if got := decode[httpapi.OptionGroup](t, r); got.Options[0].Id != m || got.Options[0].Name != "L" || got.Options[1].Name != "M" {
		t.Errorf("swapped = %+v", got.Options)
	}

	// Thạch was never ordered: left out, it is deleted; pearls now take 40 g.
	r = e.do("PUT", storePath(st, "/option-groups/"+topping.Id.String()), boss.token, map[string]any{
		"name": "Topping", "selection": "MULTI", "required": false, "maxSelect": 2, "options": []map[string]any{
			{"id": optionID(topping, "Trân châu"), "name": "Trân châu", "priceDelta": 5000,
				"ingredients": []map[string]any{{"productId": pearls.Id, "quantity": "40"}}},
			{"id": optionID(topping, "Kem cheese"), "name": "Kem cheese", "priceDelta": 8000},
		},
	})
	r.want(http.StatusOK, "")
	topping = decode[httpapi.OptionGroup](t, r)
	if got := groupNames([]httpapi.OptionGroup{topping}); got != "Topping: Trân châu +5000, Kem cheese +8000" ||
		topping.Options[0].Ingredients[0].Quantity != "40" {
		t.Errorf("topping = %s, %+v", got, topping.Options[0].Ingredients)
	}
	if got := e.scalar("SELECT count(*) FROM options WHERE group_id = $1", topping.Id); got != "2" {
		t.Errorf("options kept = %s", got)
	}

	// The manager orders the groups, and gives the drink Size then Topping.
	r = e.do("PUT", storePath(st, "/option-groups/order"), boss.token, map[string]any{"ids": []uuid.UUID{topping.Id, sizes.Id}})
	wantField(t, r, "ids")
	sugar := e.optionGroups(boss, st, "")[1]
	r = e.do("PUT", storePath(st, "/option-groups/order"), boss.token, map[string]any{"ids": []uuid.UUID{topping.Id, sizes.Id, sugar.Id}})
	r.want(http.StatusOK, "")
	if got := groupNames(decode[[]httpapi.OptionGroup](t, r)); !strings.HasPrefix(got, "Topping") {
		t.Errorf("ordered = %s", got)
	}
	links := storePath(st, "/products/"+tea.Id.String()+"/option-groups")
	r = e.do("PUT", links, boss.token, map[string]any{"groupIds": []uuid.UUID{sizes.Id, topping.Id}})
	r.want(http.StatusOK, "")
	r = e.do("GET", links, staff.token, nil)
	r.want(http.StatusOK, "")
	if got := decode[httpapi.ProductOptionGroups](t, r).GroupIds; !slices.Equal(got, []uuid.UUID{sizes.Id, topping.Id}) {
		t.Errorf("links = %v", got)
	}
	wantField(t, e.do("PUT", links, boss.token, map[string]any{"groupIds": []uuid.UUID{sizes.Id, sizes.Id}}), "groupIds[1]")
	wantField(t, e.do("PUT", links, boss.token, map[string]any{"groupIds": []uuid.UUID{uuid.New()}}), "groupIds[0]")
	e.do("PUT", links, staff.token, map[string]any{"groupIds": []uuid.UUID{}}).want(http.StatusForbidden, "FORBIDDEN")

	// An ingredient of an option stays (M7 plan Q7).
	e.do("DELETE", storePath(st, "/products/"+pearls.Id.String()), boss.token, nil).want(http.StatusConflict, "PRODUCT_IS_INGREDIENT")

	// A phone shop has no options.
	shop := e.newStore(boss, "serial.phone")
	e.do("GET", storePath(shop, "/option-groups"), boss.token, nil).want(http.StatusNotFound, "CAPABILITY_MISSING")
}

// TestOrders_UC10_BR16_Options: the till shows a drink's options; L and
// pearls make 36.000 a cup, and the order keeps them as they were.
func TestOrders_UC10_BR16_Options(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	st := e.newStore(boss, "fnb.milk_tea")
	pearls := e.newProduct(boss, st, milkInput(map[string]any{"name": "Trân châu đen", "unit": "g"}))
	tea := e.newProduct(boss, st, drinkInput("Trà sữa", 25000))
	r := e.do("POST", storePath(st, "/option-groups"), boss.token, toppingInput(pearls))
	r.want(http.StatusCreated, "")
	topping := decode[httpapi.OptionGroup](t, r)
	sizes := e.optionGroups(boss, st, "")[0]
	e.do("PUT", storePath(st, "/products/"+tea.Id.String()+"/option-groups"), boss.token,
		map[string]any{"groupIds": []uuid.UUID{sizes.Id, topping.Id}}).want(http.StatusOK, "")

	var item httpapi.PosProduct
	for _, p := range e.posCatalog(boss, st).Products {
		if p.Id == tea.Id {
			item = p
		}
	}
	if len(item.OptionGroups) != 2 || item.OptionGroups[0].Name != "Size" || !item.OptionGroups[0].Required ||
		item.OptionGroups[1].Selection != httpapi.MULTI || *item.OptionGroups[1].MaxSelect != 3 ||
		item.OptionGroups[1].Options[0] != (httpapi.PosOption{Id: optionID(topping, "Trân châu"), Name: "Trân châu", PriceDelta: 5000}) {
		t.Fatalf("till item = %+v", item)
	}

	l, pearl, jelly := optionID(sizes, "L"), optionID(topping, "Trân châu"), optionID(topping, "Thạch")
	withOptions := func(q string, price int64, ids ...uuid.UUID) map[string]any {
		line := orderLine(tea, q, price)
		line["optionIds"] = ids
		return line
	}
	// Q6: Size is required; the price shown must add the options.
	wantField(t, e.postOrder(boss, st, orderBody(nil, []map[string]any{cashPaid(25000, 25000)}, withOptions("1", 25000))), "lines[0].optionIds")
	e.postOrder(boss, st, orderBody(nil, []map[string]any{cashPaid(25000, 25000)}, withOptions("1", 25000, l))).want(http.StatusConflict, "PRICE_CHANGED")

	o := e.sell(boss, st, orderBody(nil, []map[string]any{cashPaid(102000, 200000)},
		withOptions("2", 36000, pearl, l), withOptions("1", 30000, sizes.Options[0].Id, jelly)))
	want := []httpapi.OrderLineOption{
		{OptionId: l, Group: "Size", Name: "L", PriceDelta: 6000},
		{OptionId: pearl, Group: "Topping", Name: "Trân châu", PriceDelta: 5000},
	}
	if o.Total != 102000 || o.Lines[0].UnitPrice != 36000 || !slices.Equal(o.Lines[0].Options, want) || len(o.Lines[1].Options) != 2 {
		t.Fatalf("order = %+v", o)
	}

	// L is ordered now: taking it out archives it, and the order keeps it.
	r = e.do("PUT", storePath(st, "/option-groups/"+sizes.Id.String()), boss.token, map[string]any{
		"name": "Size", "selection": "SINGLE", "required": true,
		"options": []map[string]any{{"id": sizes.Options[0].Id, "name": "M", "priceDelta": 0}, {"name": "XL", "priceDelta": 9000}},
	})
	r.want(http.StatusOK, "")
	if got := groupNames([]httpapi.OptionGroup{decode[httpapi.OptionGroup](t, r)}); got != "Size: M, XL +9000, L +6000 (ngưng)" {
		t.Errorf("sizes = %s", got)
	}
	r = e.getOrder(boss, st, o.Id)
	r.want(http.StatusOK, "")
	if got := decode[httpapi.Order](t, r); !slices.Equal(got.Lines[0].Options, want) {
		t.Errorf("order options = %+v", got.Lines[0].Options)
	}
	e.postOrder(boss, st, orderBody(nil, []map[string]any{cashPaid(36000, 36000)}, withOptions("1", 36000, l, pearl))).
		want(http.StatusUnprocessableEntity, "VALIDATION")

	// Topping is ordered too: deleting it archives it, and drinks lose it.
	e.do("DELETE", storePath(st, "/option-groups/"+topping.Id.String()), boss.token, nil).want(http.StatusNoContent, "")
	if got := groupNames(e.optionGroups(boss, st, "")); strings.Contains(got, "Topping") {
		t.Errorf("active groups = %s", got)
	}
	if got := groupNames(e.optionGroups(boss, st, "?includeArchived=true")); !strings.Contains(got, "Topping: Trân châu +5000, Thạch +5000") {
		t.Errorf("all groups = %s", got)
	}
	e.do("PUT", storePath(st, "/option-groups/"+topping.Id.String()), boss.token, toppingInput(pearls)).
		want(http.StatusNotFound, "OPTION_GROUP_NOT_FOUND")
	r = e.do("GET", storePath(st, "/products/"+tea.Id.String()+"/option-groups"), boss.token, nil)
	r.want(http.StatusOK, "")
	if got := decode[httpapi.ProductOptionGroups](t, r).GroupIds; !slices.Equal(got, []uuid.UUID{sizes.Id}) {
		t.Errorf("links = %v", got)
	}

	// A group never ordered is deleted with its options.
	sugar := e.optionGroups(boss, st, "")[1]
	e.do("DELETE", storePath(st, "/option-groups/"+sugar.Id.String()), boss.token, nil).want(http.StatusNoContent, "")
	if got := e.scalar("SELECT count(*) FROM options WHERE group_id = $1", sugar.Id); got != "0" {
		t.Errorf("options of a deleted group = %s", got)
	}
	if got := e.scalar("SELECT string_agg(name || ':' || used, ',' ORDER BY name) FROM options WHERE group_id = $1", sizes.Id); got != "L:true,M:true,XL:false" {
		t.Errorf("sizes used = %s", got)
	}
}

// TestOptionGroups_Q13_Seeding: stores made before M7 get their type's
// sample groups once, at startup; a store that deleted them gets none.
func TestOptionGroups_Q13_Seeding(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	tea, food, phones := e.newStore(boss, "fnb.milk_tea"), e.newStore(boss, "fnb.restaurant"), e.newStore(boss, "serial.phone")
	// As if made before M7: no groups, no mark.
	e.exec("DELETE FROM option_groups")
	e.exec("DELETE FROM option_group_seeds")

	n, err := e.api.setup.SeedOptionGroups(context.Background())
	if err != nil || n != 2 {
		t.Fatalf("seeded %d stores: %v", n, err)
	}
	if got := groupNames(e.optionGroups(boss, food, "")); got != "Phần ăn: Thường, Lớn +10000; Yêu cầu thêm: Không hành, Ít cay, Nhiều cay" {
		t.Errorf("restaurant = %s", got)
	}
	if g := e.optionGroups(boss, food, "")[1]; g.Selection != httpapi.MULTI || *g.MaxSelect != 3 {
		t.Errorf("no limit in the file is every option: %+v", g)
	}
	for _, g := range e.optionGroups(boss, tea, "") {
		e.do("DELETE", storePath(tea, "/option-groups/"+g.Id.String()), boss.token, nil).want(http.StatusNoContent, "")
	}
	if n, err := e.api.setup.SeedOptionGroups(context.Background()); err != nil || n != 0 {
		t.Errorf("seeded again %d stores: %v", n, err)
	}
	if got := e.scalar("SELECT concat((SELECT count(*) FROM option_groups WHERE store_id = $1), (SELECT count(*) FROM option_group_seeds WHERE store_id = $2))", tea.Id, phones.Id); got != "00" {
		t.Errorf("milk tea groups, phone shop mark = %s", got)
	}
}
