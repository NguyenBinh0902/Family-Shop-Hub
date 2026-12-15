package main

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	inventoryapp "familyshop-hub/internal/inventory/app"
	"familyshop-hub/internal/inventory/domain"
	"familyshop-hub/internal/kernel"
	"familyshop-hub/internal/platform/db"
	"familyshop-hub/internal/platform/httpapi"
	"familyshop-hub/internal/platform/tenant"
)

// stockTx runs fn as sales will in M4: a StockService on the repositories
// of the caller's transaction, wired like the API (ADR-0004).
func (e *env) stockTx(p person, st httpapi.Store, fn func(context.Context, *inventoryapp.StockService, tenant.Scope) error) error {
	e.t.Helper()
	household := uuid.MustParse(p.household)
	scope := tenant.Scope{HouseholdID: household, StoreID: st.Id, UserID: uuid.MustParse(p.id), Role: tenant.RoleOwner}
	runner := db.NewTxRunner(e.d.App, builders{clock: e.clock, types: testTypes(e.t)}.inventory)
	return runner.InTx(context.Background(), household, func(ctx context.Context, r inventoryapp.Repos) error {
		return fn(ctx, inventoryapp.NewStockService(r, e.clock), scope)
	})
}

func (e *env) consume(p person, st httpapi.Store, lines ...inventoryapp.ConsumeLine) ([]inventoryapp.ConsumeResult, error) {
	e.t.Helper()
	var out []inventoryapp.ConsumeResult
	err := e.stockTx(p, st, func(ctx context.Context, s *inventoryapp.StockService, sc tenant.Scope) error {
		var err error
		out, err = s.Consume(ctx, sc, kernel.NewID(), lines)
		return err
	})
	return out, err
}

func sale(p httpapi.Product, q string) inventoryapp.ConsumeLine {
	quantity, err := kernel.ParseQuantity(q)
	if err != nil {
		panic(err)
	}
	return inventoryapp.ConsumeLine{ProductID: p.Id, Quantity: quantity}
}

func (e *env) blockNegativeStock(p person, st httpapi.Store) {
	e.t.Helper()
	e.do("PATCH", "/stores/"+st.Id.String(), p.token, map[string]any{"allowNegativeStock": false}).want(http.StatusOK, "")
}

func TestStockService_BR13_Blocked(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	st, milk := e.milkTea(boss)
	e.blockNegativeStock(boss, st)
	e.receive(boss, st, receiptBody(nil, receiptLine(milk, "1000", 30000)))

	// Two lines of the same product draw on the same stock; the second
	// lacks 200 ml, so nothing is taken (BR-13).
	_, err := e.consume(boss, st, sale(milk, "600"), sale(milk, "600"))
	var ke *kernel.Error
	if !errors.As(err, &ke) || ke.Code != "BR-13" || len(ke.Fields) != 1 || ke.Fields[0].Field != "lines[1].quantity" ||
		!strings.Contains(ke.Fields[0].Message, "400") {
		t.Fatalf("BR-13: err = %#v", err)
	}
	if got := e.stockOf(milk) + " " + e.scalar("SELECT count(*) FROM stock_movements WHERE type = 'SALE'"); got != "1000000 30 0" {
		t.Errorf("BR-13: a refused sale changed %s", got)
	}

	res, err := e.consume(boss, st, sale(milk, "600"), sale(milk, "400"))
	if err != nil || len(res) != 2 || res[0] != (inventoryapp.ConsumeResult{UnitCost: 30}) || res[1] != res[0] {
		t.Fatalf("BR-10: results %+v, %v", res, err)
	}
	if got := e.stockOf(milk); got != "0 30" {
		t.Errorf("stock after selling all = %s", got)
	}
	if got := e.scalar(`SELECT string_agg(concat(quantity_delta, ' ', unit_cost, ' ', ref_type), ',' ORDER BY quantity_delta)
		FROM stock_movements WHERE type = 'SALE'`); got != "-600000 30 sales_order,-400000 30 sales_order" {
		t.Errorf("BR-37: one SALE movement per line: %s", got)
	}
}

func TestStockService_BR13_AllowedAndBR28_NoCost(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	st, milk := e.milkTea(boss) // F&B stores sell without stock by default (BR-13)
	sugar := e.newProduct(boss, st, milkInput(map[string]any{"name": "Đường", "unit": "kg"}))
	e.receive(boss, st, receiptBody(nil, receiptLine(milk, "100", 3000)))
	e.exec("UPDATE stores SET costing_locked_at = NULL, has_transactions = false")
	e.exec("UPDATE products SET has_transactions = false")

	res, err := e.consume(boss, st, sale(milk, "150"), sale(sugar, "0.5"))
	if err != nil {
		t.Fatal(err)
	}
	if res[0] != (inventoryapp.ConsumeResult{UnitCost: 30}) || res[1] != (inventoryapp.ConsumeResult{CostMissing: true}) {
		t.Errorf("BR-28: results %+v", res)
	}
	if got := e.stockOf(milk) + " | " + e.stockOf(sugar); got != "-50000 30 | -500 none" {
		t.Errorf("BR-13 negative stock = %s", got)
	}
	// A sale is a stock transaction (BR-08, BR-06).
	if m := e.scalar(`SELECT concat(costing_locked_at IS NOT NULL, has_transactions, (SELECT bool_and(has_transactions) FROM products))
		FROM stores WHERE id = $1`, st.Id); m != "ttt" {
		t.Errorf("markers = %s", m)
	}
}

func TestStockService_BR15_Restore(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	st, milk := e.milkTea(boss)
	e.receive(boss, st, receiptBody(nil, receiptLine(milk, "1000", 30000)))
	res, err := e.consume(boss, st, sale(milk, "300"))
	if err != nil {
		t.Fatal(err)
	}
	// The average moves to 40 before the sale is cancelled.
	e.receive(boss, st, receiptBody(nil, receiptLine(milk, "700", 35000)))
	if got := e.stockOf(milk); got != "1400000 40" {
		t.Fatalf("before restore = %s", got)
	}

	reversal := kernel.NewID()
	err = e.stockTx(boss, st, func(ctx context.Context, s *inventoryapp.StockService, sc tenant.Scope) error {
		return s.Restore(ctx, sc, reversal, []inventoryapp.RestoreLine{{ProductID: milk.Id, Quantity: 300000, UnitCost: res[0].UnitCost}})
	})
	if err != nil {
		t.Fatal(err)
	}
	// BR-15: stock back, average unchanged, movement at the line's snapshot.
	if got := e.stockOf(milk); got != "1700000 40" {
		t.Errorf("BR-15 stock = %s", got)
	}
	if got := e.scalar(`SELECT concat(quantity_delta, ' ', unit_cost, ' ', ref_type, ' ', ref_id = $1::uuid) FROM stock_movements
		WHERE type = 'SALE_REVERSAL'`, reversal); got != "300000 30 sales_reversal t" {
		t.Errorf("BR-15 movement = %s", got)
	}
	if got := e.scalar("SELECT sum(quantity_delta) FROM stock_movements"); got != "1700000" {
		t.Errorf("BR-37 sum of movements = %s", got)
	}
}

func TestStockService_Refused(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	st, milk := e.milkTea(boss)
	service := e.newProduct(boss, st, milkInput(map[string]any{"name": "Phí ship", "stockTracking": "NONE", "minStock": nil}))
	other := e.newStore(boss, "fnb.bakery")
	flour := e.newProduct(boss, other, milkInput(map[string]any{"name": "Bột mì", "unit": "kg"}))

	for name, lines := range map[string][]inventoryapp.ConsumeLine{
		"no lines":            nil,
		"NONE product":        {sale(service, "1")},
		"other store":         {sale(flour, "1")},
		"zero quantity":       {sale(milk, "0")},
		"negative quantity":   {sale(milk, "-1")},
		"unknown product":     {{ProductID: kernel.NewID(), Quantity: 1}},
		"one bad line of two": {sale(milk, "1"), sale(service, "1")},
	} {
		if _, err := e.consume(boss, st, lines...); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	restore := func(s httpapi.Store, l inventoryapp.RestoreLine) error {
		return e.stockTx(boss, s, func(ctx context.Context, svc *inventoryapp.StockService, sc tenant.Scope) error {
			return svc.Restore(ctx, sc, kernel.NewID(), []inventoryapp.RestoreLine{l})
		})
	}
	if err := restore(st, inventoryapp.RestoreLine{ProductID: milk.Id, Quantity: 1, UnitCost: -1}); err == nil {
		t.Error("negative cost snapshot accepted")
	}
	if err := restore(st, inventoryapp.RestoreLine{ProductID: service.Id, Quantity: 1}); err == nil {
		t.Error("restore of a NONE product accepted")
	}

	bike := e.newStore(boss, "serial.motorbike")
	if _, err := e.consume(boss, bike, sale(milk, "1")); !errors.Is(err, domain.ErrCapabilityMissing) {
		t.Errorf("Q8: err = %v", err)
	}
	e.do("POST", storePath(st, "/suspend"), boss.token, nil).want(http.StatusOK, "")
	var ke *kernel.Error
	if _, err := e.consume(boss, st, sale(milk, "1")); !errors.As(err, &ke) || ke.Code != "STORE_SUSPENDED" {
		t.Errorf("BR-05: err = %v", err)
	}
	if got := e.scalar("SELECT concat((SELECT count(*) FROM stock_movements), (SELECT count(*) FROM stock_levels))"); got != "00" {
		t.Errorf("refused sales left rows: %s", got)
	}
}

// TestStockService_Concurrency: sales and receipts of the same product at
// once lose no update, and with selling below zero blocked exactly the
// stock on hand is sold (BR-13, BR-37).
func TestStockService_Concurrency(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	st, milk := e.milkTea(boss)
	e.blockNegativeStock(boss, st)
	e.receive(boss, st, receiptBody(nil, receiptLine(milk, "5", 150)))

	const n = 10
	var wg sync.WaitGroup
	errs := make([]error, n)
	for i := range n {
		wg.Go(func() { _, errs[i] = e.consume(boss, st, sale(milk, "1")) })
	}
	wg.Wait()
	sold, short := 0, 0
	for _, err := range errs {
		switch {
		case err == nil:
			sold++
		case errors.Is(err, domain.ErrInsufficientStock):
			short++
		default:
			t.Errorf("unexpected error: %v", err)
		}
	}
	if sold != 5 || short != 5 || e.stockOf(milk) != "0 30" {
		t.Errorf("BR-13 race: sold %d, short %d, stock %s", sold, short, e.stockOf(milk))
	}

	// Receipts and sales interleaved: every one counts.
	e.receive(boss, st, receiptBody(nil, receiptLine(milk, "10", 300)))
	codes := make([]int, n)
	for i := range n {
		wg.Go(func() { _, errs[i] = e.consume(boss, st, sale(milk, "1")) })
		wg.Go(func() { codes[i] = e.postReceipt(boss, st, receiptBody(nil, receiptLine(milk, "1", 30))).Code })
	}
	wg.Wait()
	for i := range n {
		if errs[i] != nil || codes[i] != http.StatusCreated {
			t.Errorf("round %d: sale %v, receipt %d", i, errs[i], codes[i])
		}
	}
	if got := e.stockOf(milk) + " " + e.scalar("SELECT sum(quantity_delta) FROM stock_movements"); got != "10000 30 10000" {
		t.Errorf("BR-37 lost update: %s", got)
	}
}
