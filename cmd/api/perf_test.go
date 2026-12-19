package main

import (
	"net/http"
	"slices"
	"testing"
	"time"
)

// TestOrders_NFR03_P95 creates 200 orders one after another and logs the
// server-side p95 (NFR-03: under 300 ms). It only reports: timings on a
// shared CI runner, under -race, say little, so nothing here fails on them.
// Run it alone with -v to read the figure:
//
//	go test -run TestOrders_NFR03_P95 -v ./cmd/api/
func TestOrders_NFR03_P95(t *testing.T) {
	e := newEnv(t)
	boss := e.person(phone)
	st, bread, ship := e.bakery(boss)
	e.receive(boss, st, receiptBody(nil, receiptLine(bread, "1000", 9000000)))

	const n = 200
	took := make([]time.Duration, 0, n)
	for range n {
		body := orderBody(nil, []map[string]any{cashPaid(40000, 50000)}, orderLine(bread, "2", 15000), orderLine(ship, "1", 10000))
		start := time.Now()
		r := e.postOrder(boss, st, body)
		took = append(took, time.Since(start))
		r.want(http.StatusCreated, "")
	}
	slices.Sort(took)
	p50, p95, worst := took[n/2], took[n*95/100], took[n-1]
	t.Logf("NFR-03: %d orders, p50 %s, p95 %s, max %s (target p95 < 300ms)", n, p50, p95, worst)
}
