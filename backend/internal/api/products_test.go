package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"stockflow/internal/store"
)

func openTestDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://stockflow:stockflow_dev@localhost:5432/stockflow?sslmode=disable"
	}

	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		t.Skipf("postgres unavailable: %v", err)
	}
	if err := pool.Ping(context.Background()); err != nil {
		pool.Close()
		t.Skipf("postgres unavailable: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func resetTables(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	_, err := pool.Exec(context.Background(), `
		TRUNCATE sales_order_items, sales_orders, stock_movements, products RESTART IDENTITY CASCADE
	`)
	if err != nil {
		t.Fatalf("truncate tables: %v", err)
	}
}

func TestCreateProductValidation(t *testing.T) {
	h := NewRouter(store.New(nil))

	cases := []struct {
		name string
		body string
	}{
		{name: "empty sku", body: `{"sku":"","name":"Kertas A4","price":50000}`},
		{name: "empty name", body: `{"sku":"KRT-01","name":"","price":50000}`},
		{name: "negative price", body: `{"sku":"KRT-01","name":"Kertas A4","price":-100}`},
		{name: "negative stock", body: `{"sku":"KRT-01","name":"Kertas A4","price":50000,"stock":-1}`},
		{name: "invalid json", body: `{bad`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/products", bytes.NewBufferString(tc.body))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()

			h.ServeHTTP(rec, req)

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
			}
		})
	}
}

func TestUpdateProductInvalidID(t *testing.T) {
	h := NewRouter(store.New(nil))

	req := httptest.NewRequest(http.MethodPut, "/api/products/abc", bytes.NewBufferString(`{"sku":"A","name":"B","price":1000,"is_active":true}`))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for non-numeric id, got %d", rec.Code)
	}
}

func TestProductCRUDAndDeleteHistoryGuard(t *testing.T) {
	pool := openTestDB(t)
	resetTables(t, pool)
	h := NewRouter(store.New(pool))

	// Create two products
	for _, payload := range []string{
		`{"sku":"KRT-A4","name":"Kertas A4","price":54000,"stock":20}`,
		`{"sku":"TNR-85A","name":"Toner HP 85A","price":685000,"stock":5}`,
	} {
		req := httptest.NewRequest(http.MethodPost, "/api/products", bytes.NewBufferString(payload))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("create product: expected 201, got %d: %s", rec.Code, rec.Body.String())
		}
	}

	// Duplicate SKU -> 409
	dupReq := httptest.NewRequest(http.MethodPost, "/api/products", bytes.NewBufferString(`{"sku":"KRT-A4","name":"Duplicate","price":1000}`))
	dupRec := httptest.NewRecorder()
	h.ServeHTTP(dupRec, dupReq)
	if dupRec.Code != http.StatusConflict {
		t.Fatalf("duplicate sku: expected 409, got %d: %s", dupRec.Code, dupRec.Body.String())
	}

	// Search by sku/name case-insensitive
	listReq := httptest.NewRequest(http.MethodGet, "/api/products?search=toner&page=1&limit=10", nil)
	listRec := httptest.NewRecorder()
	h.ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK {
		t.Fatalf("list products: expected 200, got %d", listRec.Code)
	}
	var listResp struct {
		Data  []store.Product `json:"data"`
		Total int             `json:"total"`
	}
	if err := json.Unmarshal(listRec.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("decode list response: %v", err)
	}
	if listResp.Total != 1 || len(listResp.Data) != 1 || listResp.Data[0].SKU != "TNR-85A" {
		t.Fatalf("unexpected search result: %+v", listResp)
	}

	// Update missing product -> 404
	missReq := httptest.NewRequest(http.MethodPut, "/api/products/999", bytes.NewBufferString(`{"sku":"X","name":"Y","price":1000,"is_active":true}`))
	missRec := httptest.NewRecorder()
	h.ServeHTTP(missRec, missReq)
	if missRec.Code != http.StatusNotFound {
		t.Fatalf("update missing: expected 404, got %d", missRec.Code)
	}

	// Delete product without history -> 204
	delReq := httptest.NewRequest(http.MethodDelete, "/api/products/2", nil)
	delRec := httptest.NewRecorder()
	h.ServeHTTP(delRec, delReq)
	if delRec.Code != http.StatusNoContent {
		t.Fatalf("delete without history: expected 204, got %d: %s", delRec.Code, delRec.Body.String())
	}

	// Add movement history to product 1, then delete -> 409 PRODUCT_HAS_HISTORY
	_, err := pool.Exec(context.Background(), `INSERT INTO stock_movements (product_id, type, qty, note) VALUES (1, 'in', 5, 'restock')`)
	if err != nil {
		t.Fatalf("insert movement: %v", err)
	}

	delHistReq := httptest.NewRequest(http.MethodDelete, "/api/products/1", nil)
	delHistRec := httptest.NewRecorder()
	h.ServeHTTP(delHistRec, delHistReq)
	if delHistRec.Code != http.StatusConflict {
		t.Fatalf("delete with history: expected 409, got %d: %s", delHistRec.Code, delHistRec.Body.String())
	}
	var errResp struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(delHistRec.Body.Bytes(), &errResp); err != nil {
		t.Fatalf("decode error: %v", err)
	}
	if errResp.Error.Code != "PRODUCT_HAS_HISTORY" {
		t.Fatalf("expected PRODUCT_HAS_HISTORY, got %q", errResp.Error.Code)
	}
}
