package main

import (
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"familyshop-hub/internal/platform/httpapi"
)

func ingredient(p httpapi.Product, q string) map[string]any {
	return map[string]any{"productId": p.Id, "quantity": q}
}

func (e *env) setRecipe(p person, st httpapi.Store, product httpapi.Product, lines ...map[string]any) response {
	e.t.Helper()
	if lines == nil {
		lines = []map[string]any{}
	}
	return e.do("PUT", storePath(st, "/products/"+product.Id.String()+"/recipe"), p.token, map[string]any{"lines": lines})
}

// teaShop is a milk tea shop whose milk costs 30 đ/ml, tea leaves 400 đ/g
// and pearls 50 đ/g, with a milk tea of 200 ml of milk and 15 g of tea.
type teaShop struct {
	st                        httpapi.Store
	milk, leaves, pearls, tea httpapi.Product
}

func (e *env) teaShop(boss person) teaShop {
	e.t.Helper()
	var s teaShop
	s.st, s.milk = e.milkTea(boss)
	s.leaves = e.newProduct(boss, s.st, milkInput(map[string]any{"name": "Trà đen", "unit": "g"}))
	s.pearls = e.newProduct(boss, s.st, milkInput(map[string]any{"name": "Trân châu đen", "unit": "g"}))
	s.tea = e.newProduct(boss, s.st, drinkInput("Trà sữa", 25000))
	e.receive(boss, s.st, receiptBody(nil, receiptLine(s.milk, "1000", 30000), receiptLine(s.leaves, "100", 40000),
		receiptLine(s.pearls, "1000", 50000)))
	e.setRecipe(boss, s.st, s.tea, ingredient(s.milk, "200"), ingredient(s.leaves, "15")).want(http.StatusOK, "")
	return s
}

// TestRecipes_UC11_Q7: the manager writes a recipe and sees what a cup
// costs; staff do not see recipes.
func TestRecipes_UC11_Q7(t *testing.T) {
	e := newEnv(t)
	boss, staff := e.person(phone), e.person("0902222222")
	s := e.teaShop(boss)
	e.member(staff, boss.household, s.st.Id, "STAFF")

	r := e.do("GET", storePath(s.st, "/products/"+s.tea.Id.String()+"/recipe"), boss.token, nil)
	r.want(http.StatusOK, "")
	got := decode[httpapi.Recipe](t, r)
	if len(got.Lines) != 2 || got.Lines[0].ProductName != "Sữa tươi" || got.Lines[0].Unit != "ml" || got.Lines[0].Quantity != "200" ||
		*got.Lines[0].UnitCost != 30 || *got.Lines[1].UnitCost != 400 || got.EstimatedCost == nil || *got.EstimatedCost != 12000 {
		t.Errorf("BR-10: recipe = %+v", got)
	}
	e.do("GET", storePath(s.st, "/products/"+s.tea.Id.String()+"/recipe"), staff.token, nil).want(http.StatusForbidden, "FORBIDDEN")
	e.setRecipe(staff, s.st, s.tea).want(http.StatusForbidden, "FORBIDDEN")

	// BR-34: half a gram is 500 thousandths; an ingredient never received
	// with a cost leaves no estimate (BR-28).
	sugar := e.newProduct(boss, s.st, milkInput(map[string]any{"name": "Đường", "unit": "g"}))
	r = e.setRecipe(boss, s.st, s.tea, ingredient(s.milk, "200"), ingredient(s.leaves, "15"), ingredient(sugar, "0.5"))
	r.want(http.StatusOK, "")
	got = decode[httpapi.Recipe](t, r)
	for _, l := range got.Lines {
		if (l.ProductId == sugar.Id) != (l.UnitCost == nil) {
			t.Errorf("BR-28: line %+v", l)
		}
	}
	if got.EstimatedCost != nil || len(got.Lines) != 3 {
		t.Errorf("BR-28: recipe = %+v", got)
	}
	if got := e.scalar("SELECT quantity FROM recipe_lines WHERE ingredient_id = $1", sugar.Id); got != "500" {
		t.Errorf("BR-34: stored %s", got)
	}
	if got := e.scalar("SELECT count(*) FROM audit_logs WHERE action = 'product.recipe_changed' AND target_id = $1", s.tea.Id); got != "2" {
		t.Errorf("audit = %s", got)
	}

	// Q7: only a product without stock of its own has a recipe, made of
	// counted products of the store other than itself.
	e.setRecipe(boss, s.st, s.milk, ingredient(s.leaves, "1")).want(http.StatusUnprocessableEntity, "RECIPE_NOT_ALLOWED")
	coffee := e.newProduct(boss, s.st, drinkInput("Cà phê", 20000))
	wantField(t, e.setRecipe(boss, s.st, s.tea, ingredient(coffee, "1")), "lines[0].productId")
	wantField(t, e.setRecipe(boss, s.st, s.tea, ingredient(s.tea, "1")), "lines[0].productId")
	wantField(t, e.setRecipe(boss, s.st, s.tea, ingredient(s.milk, "0")), "lines[0].quantity")
	other := e.newStore(boss, "fnb.restaurant")
	rice := e.newProduct(boss, other, milkInput(map[string]any{"name": "Gạo", "unit": "kg"}))
	wantField(t, e.setRecipe(boss, s.st, s.tea, ingredient(rice, "1")), "lines[0].productId")
	e.do("DELETE", storePath(s.st, "/products/"+sugar.Id.String()), boss.token, nil).want(http.StatusConflict, "PRODUCT_IS_INGREDIENT")

	// An empty recipe takes it away.
	e.setRecipe(boss, s.st, coffee, ingredient(s.milk, "50")).want(http.StatusOK, "")
	r = e.setRecipe(boss, s.st, coffee)
	r.want(http.StatusOK, "")
	if got := decode[httpapi.Recipe](t, r); len(got.Lines) != 0 {
		t.Errorf("removed = %+v", got)
	}

	bakery := e.newStore(boss, "fnb.bakery")
	cake := e.newProduct(boss, bakery, drinkInput("Bánh", 1000))
	e.setRecipe(boss, bakery, cake).want(http.StatusNotFound, "CAPABILITY_MISSING")
}

// TestOrders_UC11_BR14_Recipes: 3 milk teas take 600 ml of milk and 45 g
// of tea leaves, 2 with pearls another 60 g of pearls (UC-10); each cup
// costs its ingredients (BR-10). Cancelling gives them all back (UC-20).
func TestOrders_UC11_BR14_Recipes(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	s := e.teaShop(boss)
	r := e.do("POST", storePath(s.st, "/option-groups"), boss.token, toppingInput(s.pearls))
	r.want(http.StatusCreated, "")
	topping := decode[httpapi.OptionGroup](t, r)
	e.do("PUT", storePath(s.st, "/products/"+s.tea.Id.String()+"/option-groups"), boss.token,
		map[string]any{"groupIds": []uuid.UUID{topping.Id}}).want(http.StatusOK, "")
	withPearls := orderLine(s.tea, "2", 30000)
	withPearls["optionIds"] = []uuid.UUID{optionID(topping, "Trân châu")}

	o := e.sell(boss, s.st, orderBody(nil, []map[string]any{cashPaid(135000, 135000)}, orderLine(s.tea, "3", 25000), withPearls))
	if got := e.stockOf(s.milk) + " | " + e.stockOf(s.leaves) + " | " + e.stockOf(s.pearls); got != "0 30 | 25000 400 | 940000 50" {
		t.Errorf("BR-14 stock = %s", got)
	}
	if got := e.scalar(`SELECT string_agg(concat(p.name, ' ', m.quantity_delta, ' ', m.unit_cost), ', ' ORDER BY p.name, m.quantity_delta)
		FROM stock_movements m JOIN products p ON p.id = m.product_id WHERE m.type = 'RECIPE_CONSUMPTION' AND m.ref_id = $1`, o.Id); got !=
		"Sữa tươi -600000 30, Sữa tươi -400000 30, Trà đen -45000 400, Trà đen -30000 400, Trân châu đen -60000 50" {
		t.Errorf("one movement per line and ingredient: %s", got)
	}
	if got := e.scalar("SELECT string_agg(concat(unit_cost, ' ', cost_missing), ', ' ORDER BY line_no) FROM sales_order_lines WHERE order_id = $1", o.Id); got != "12000 f, 13500 f" {
		t.Errorf("BR-10 line costs = %s", got)
	}

	// A later recipe changes nothing sold (BR-16), and cancelling gives
	// back what was taken, at the cost it was taken at.
	e.setRecipe(boss, s.st, s.tea, ingredient(s.milk, "100")).want(http.StatusOK, "")
	e.receive(boss, s.st, receiptBody(nil, receiptLine(s.milk, "1000", 50000)))
	e.cancel(boss, s.st, o.Id, "Khách đổi ý").want(http.StatusOK, "")
	if got := e.stockOf(s.milk) + " | " + e.stockOf(s.leaves) + " | " + e.stockOf(s.pearls); got != "2000000 50 | 100000 400 | 1000000 50" {
		t.Errorf("UC-20 stock = %s", got)
	}
	if got := e.scalar(`SELECT string_agg(concat(quantity_delta, ' ', unit_cost), ', ' ORDER BY quantity_delta, unit_cost)
		FROM stock_movements WHERE type = 'SALE_REVERSAL'`); got != "30000 400, 45000 400, 60000 50, 400000 30, 600000 30" {
		t.Errorf("Q9 reversals = %s", got)
	}
	if got := e.scalar(`SELECT bool_and(l.on_hand = (SELECT sum(m.quantity_delta) FROM stock_movements m WHERE m.product_id = l.product_id))
		FROM stock_levels l`); got != "true" {
		t.Errorf("BR-37: movements do not add up to stock")
	}
}

// TestOrders_UC11_BR13_BR28: with selling short blocked, a cup without
// enough milk is refused on its line; an ingredient without a cost leaves
// the cup without one.
func TestOrders_UC11_BR13_BR28(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	s := e.teaShop(boss)
	e.blockNegativeStock(boss, s.st)
	bread := e.newProduct(boss, s.st, drinkInput("Bánh", 10000))
	r := e.postOrder(boss, s.st, orderBody(nil, []map[string]any{cashPaid(160000, 160000)}, orderLine(bread, "1", 10000), orderLine(s.tea, "6", 25000)))
	r.want(http.StatusConflict, "BR-13")
	if !strings.Contains(r.Body.String(), `"field":"lines[1].quantity"`) || !strings.Contains(r.Body.String(), "Thiếu nguyên liệu Sữa tươi, tồn còn: 1000 ml") ||
		strings.Contains(r.Body.String(), "Trà đen") {
		t.Errorf("BR-13: %s", r.Body)
	}
	e.nothingSold()

	sugar := e.newProduct(boss, s.st, milkInput(map[string]any{"name": "Đường", "unit": "g"}))
	e.do("PATCH", "/stores/"+s.st.Id.String(), boss.token, map[string]any{"allowNegativeStock": true}).want(http.StatusOK, "")
	e.setRecipe(boss, s.st, s.tea, ingredient(s.milk, "200"), ingredient(sugar, "10")).want(http.StatusOK, "")
	o := e.sell(boss, s.st, orderBody(nil, []map[string]any{cashPaid(25000, 25000)}, orderLine(s.tea, "1", 25000)))
	if got := e.scalar("SELECT concat(unit_cost, ' ', cost_missing) FROM sales_order_lines WHERE order_id = $1", o.Id); got != "0 t" {
		t.Errorf("BR-28 line = %s", got)
	}
	if got := e.stockOf(sugar); got != "-10000 none" {
		t.Errorf("sugar = %s", got)
	}
}
