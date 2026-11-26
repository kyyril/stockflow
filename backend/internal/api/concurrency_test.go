package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"stockflow/internal/store"
)

func TestConcurrentOrdersNeverOversell(t *testing.T) {
	pool := openTestDB(t)
	resetTables(t, pool)
	h := NewRouter(store.New(pool))

	seedReq := httptest.NewRequest(http.MethodPost, "/api/products", bytes.NewBufferString(`{"sku":"KRT-A4","name":"Kertas A4","price":54000,"stock":5}`))
	seedRec := httptest.NewRecorder()
	h.ServeHTTP(seedRec, seedReq)
	if seedRec.Code != http.StatusCreated {
		t.Fatalf("seed product: %d %s", seedRec.Code, seedRec.Body.String())
	}

	const workers = 15
	start := make(chan struct{})
	var wg sync.WaitGroup
	codes := make([]int, workers)

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start

			req := httptest.NewRequest(http.MethodPost, "/api/orders", bytes.NewBufferString(`{"customer":"PT Parallel","items":[{"sku":"KRT-A4","qty":1}]}`))
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			codes[idx] = rec.Code
		}(i)
	}

	close(start)
	wg.Wait()

	created, conflicted := 0, 0
	for _, code := range codes {
		switch code {
		case http.StatusCreated:
			created++
		case http.StatusConflict:
			conflicted++
		default:
			t.Fatalf("unexpected status code under concurrency: %d", code)
		}
	}

	if created != 5 || conflicted != 10 {
		t.Fatalf("expected 5 created and 10 conflicted, got created=%d conflicted=%d", created, conflicted)
	}

	var stock, orderCount int
	if err := pool.QueryRow(context.Background(), `SELECT stock FROM products WHERE sku = 'KRT-A4'`).Scan(&stock); err != nil {
		t.Fatalf("query stock: %v", err)
	}
	if err := pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM sales_orders`).Scan(&orderCount); err != nil {
		t.Fatalf("query orders: %v", err)
	}
	if stock != 0 || orderCount != 5 {
		t.Fatalf("expected stock=0 and orderCount=5, got stock=%d orderCount=%d", stock, orderCount)
	}
}

func TestConcurrentCancelRestoresStockOnce(t *testing.T) {
	pool := openTestDB(t)
	resetTables(t, pool)
	h := NewRouter(store.New(pool))

	seedReq := httptest.NewRequest(http.MethodPost, "/api/products", bytes.NewBufferString(`{"sku":"TNR-85A","name":"Toner 85A","price":685000,"stock":10}`))
	seedRec := httptest.NewRecorder()
	h.ServeHTTP(seedRec, seedReq)
	if seedRec.Code != http.StatusCreated {
		t.Fatalf("seed product: %d %s", seedRec.Code, seedRec.Body.String())
	}

	orderReq := httptest.NewRequest(http.MethodPost, "/api/orders", bytes.NewBufferString(`{"customer":"CV Berkah","items":[{"sku":"TNR-85A","qty":3}]}`))
	orderRec := httptest.NewRecorder()
	h.ServeHTTP(orderRec, orderReq)
	if orderRec.Code != http.StatusCreated {
		t.Fatalf("create order: %d %s", orderRec.Code, orderRec.Body.String())
	}

	var created struct {
		ID int64 `json:"id"`
	}
	if err := json.Unmarshal(orderRec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode order: %v", err)
	}

	const workers = 8
	start := make(chan struct{})
	var wg sync.WaitGroup
	codes := make([]int, workers)

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			<-start

			req := httptest.NewRequest(http.MethodPost, "/api/orders/1/cancel", nil)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			codes[idx] = rec.Code
		}(i)
	}

	close(start)
	wg.Wait()

	okCount, conflictCount := 0, 0
	for _, code := range codes {
		switch code {
		case http.StatusOK:
			okCount++
		case http.StatusConflict:
			conflictCount++
		default:
			t.Fatalf("unexpected status code during concurrent cancel: %d", code)
		}
	}

	if okCount != 1 || conflictCount != workers-1 {
		t.Fatalf("expected 1 ok and %d conflict, got ok=%d conflict=%d", workers-1, okCount, conflictCount)
	}

	var stock int
	if err := pool.QueryRow(context.Background(), `SELECT stock FROM products WHERE sku = 'TNR-85A'`).Scan(&stock); err != nil {
		t.Fatalf("query stock: %v", err)
	}
	if stock != 10 {
		t.Fatalf("expected stock restored once to 10, got %d", stock)
	}
}
