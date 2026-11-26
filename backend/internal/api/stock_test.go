package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"stockflow/internal/store"
)

func TestAdjustStockValidation(t *testing.T) {
	h := NewRouter(store.New(nil))

	cases := []struct {
		name string
		path string
		body string
	}{
		{name: "invalid id", path: "/api/products/abc/stock", body: `{"type":"in","qty":5}`},
		{name: "invalid json", path: "/api/products/1/stock", body: `{bad`},
		{name: "invalid type", path: "/api/products/1/stock", body: `{"type":"reset","qty":5}`},
		{name: "zero qty", path: "/api/products/1/stock", body: `{"type":"in","qty":0}`},
		{name: "negative qty", path: "/api/products/1/stock", body: `{"type":"out","qty":-3}`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, tc.path, bytes.NewBufferString(tc.body))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()

			h.ServeHTTP(rec, req)

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
			}
		})
	}
}

func TestGetMovementsInvalidID(t *testing.T) {
	h := NewRouter(store.New(nil))

	req := httptest.NewRequest(http.MethodGet, "/api/products/xyz/movements", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", rec.Code)
	}
}

func TestAdjustStockAndMovements(t *testing.T) {
	pool := openTestDB(t)
	resetTables(t, pool)
	h := NewRouter(store.New(pool))

	// Seed one product with stock 10
	createReq := httptest.NewRequest(http.MethodPost, "/api/products", bytes.NewBufferString(`{"sku":"KRT-A4","name":"Kertas A4","price":54000,"stock":10}`))
	createRec := httptest.NewRecorder()
	h.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create product: expected 201, got %d: %s", createRec.Code, createRec.Body.String())
	}

	// Happy path: stock in +15 -> 25
	inReq := httptest.NewRequest(http.MethodPost, "/api/products/1/stock", bytes.NewBufferString(`{"type":"in","qty":15,"note":"restock supplier"}`))
	inRec := httptest.NewRecorder()
	h.ServeHTTP(inRec, inReq)
	if inRec.Code != http.StatusOK {
		t.Fatalf("stock in: expected 200, got %d: %s", inRec.Code, inRec.Body.String())
	}

	// Happy path: stock out -5 -> 20
	outReq := httptest.NewRequest(http.MethodPost, "/api/products/1/stock", bytes.NewBufferString(`{"type":"out","qty":5,"note":"manual dispatch"}`))
	outRec := httptest.NewRecorder()
	h.ServeHTTP(outRec, outReq)
	if outRec.Code != http.StatusOK {
		t.Fatalf("stock out: expected 200, got %d: %s", outRec.Code, outRec.Body.String())
	}

	// Overdraw: out 25 when only 20 available -> 409 INSUFFICIENT_STOCK, nothing written
	overReq := httptest.NewRequest(http.MethodPost, "/api/products/1/stock", bytes.NewBufferString(`{"type":"out","qty":25,"note":"too much"}`))
	overRec := httptest.NewRecorder()
	h.ServeHTTP(overRec, overReq)
	if overRec.Code != http.StatusConflict {
		t.Fatalf("overdraw: expected 409, got %d: %s", overRec.Code, overRec.Body.String())
	}
	var errBody struct {
		Error struct {
			Code      string `json:"code"`
			Available int    `json:"available"`
		} `json:"error"`
	}
	if err := json.Unmarshal(overRec.Body.Bytes(), &errBody); err != nil {
		t.Fatalf("decode 409 error: %v", err)
	}
	if errBody.Error.Code != "INSUFFICIENT_STOCK" || errBody.Error.Available != 20 {
		t.Fatalf("unexpected 409 payload: %+v", errBody)
	}

	// Verify DB stock is still 20 and only 2 movements exist
	var stock, movCount int
	if err := pool.QueryRow(context.Background(), `SELECT stock FROM products WHERE id = 1`).Scan(&stock); err != nil {
		t.Fatalf("query stock: %v", err)
	}
	if err := pool.QueryRow(context.Background(), `SELECT COUNT(*) FROM stock_movements WHERE product_id = 1`).Scan(&movCount); err != nil {
		t.Fatalf("query movement count: %v", err)
	}
	if stock != 20 || movCount != 2 {
		t.Fatalf("expected stock=20 and movCount=2 after rejected overdraw, got stock=%d movCount=%d", stock, movCount)
	}

	// Movements list should be newest first (out 5, then in 15)
	movReq := httptest.NewRequest(http.MethodGet, "/api/products/1/movements", nil)
	movRec := httptest.NewRecorder()
	h.ServeHTTP(movRec, movReq)
	if movRec.Code != http.StatusOK {
		t.Fatalf("get movements: expected 200, got %d", movRec.Code)
	}
	var movResp struct {
		Data []store.StockMovement `json:"data"`
	}
	if err := json.Unmarshal(movRec.Body.Bytes(), &movResp); err != nil {
		t.Fatalf("decode movements: %v", err)
	}
	if len(movResp.Data) != 2 || movResp.Data[0].Type != "out" || movResp.Data[0].Qty != 5 || movResp.Data[1].Type != "in" {
		t.Fatalf("unexpected movements order/data: %+v", movResp.Data)
	}

	// Missing product -> 404
	missReq := httptest.NewRequest(http.MethodPost, "/api/products/999/stock", bytes.NewBufferString(`{"type":"in","qty":1}`))
	missRec := httptest.NewRecorder()
	h.ServeHTTP(missRec, missReq)
	if missRec.Code != http.StatusNotFound {
		t.Fatalf("missing product: expected 404, got %d", missRec.Code)
	}
}
