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

func TestCreateOrderValidation(t *testing.T) {
	h := NewRouter(store.New(nil))

	cases := []struct {
		name string
		body string
	}{
		{name: "empty customer", body: `{"customer":"","items":[{"sku":"KRT-A4","qty":1}]}`},
		{name: "empty items", body: `{"customer":"PT Maju","items":[]}`},
		{name: "zero qty", body: `{"customer":"PT Maju","items":[{"sku":"KRT-A4","qty":0}]}`},
		{name: "negative qty", body: `{"customer":"PT Maju","items":[{"sku":"KRT-A4","qty":-2}]}`},
		{name: "empty sku", body: `{"customer":"PT Maju","items":[{"sku":"","qty":1}]}`},
		{name: "duplicate skus", body: `{"customer":"PT Maju","items":[{"sku":"KRT-A4","qty":1},{"sku":"KRT-A4","qty":2}]}`},
		{name: "invalid json", body: `{bad`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/orders", bytes.NewBufferString(tc.body))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()

			h.ServeHTTP(rec, req)

			if rec.Code != http.StatusBadRequest {
				t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
			}
		})
	}
}

func TestOrderInvalidID(t *testing.T) {
	h := NewRouter(store.New(nil))

	for _, tc := range []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/api/orders/abc"},
		{http.MethodPost, "/api/orders/abc/cancel"},
	} {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("%s %s: expected 400, got %d", tc.method, tc.path, rec.Code)
		}
	}
}

func TestOrderCreateDetailCancelAndAtomicity(t *testing.T) {
	pool := openTestDB(t)
	resetTables(t, pool)
	h := NewRouter(store.New(pool))

	// Seed two products
	for _, payload := range []string{
		`{"sku":"KRT-A4","name":"Kertas A4","price":54000,"stock":10}`,
		`{"sku":"TNR-85A","name":"Toner HP 85A","price":685000,"stock":3}`,
	} {
		req := httptest.NewRequest(http.MethodPost, "/api/products", bytes.NewBufferString(payload))
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("seed product: %d %s", rec.Code, rec.Body.String())
		}
	}

	// Unknown SKU -> 400
	unkReq := httptest.NewRequest(http.MethodPost, "/api/orders", bytes.NewBufferString(`{"customer":"PT Maju","items":[{"sku":"NO-SUCH-SKU","qty":1}]}`))
	unkRec := httptest.NewRecorder()
	h.ServeHTTP(unkRec, unkReq)
	if unkRec.Code != http.StatusBadRequest {
		t.Fatalf("unknown sku: expected 400, got %d: %s", unkRec.Code, unkRec.Body.String())
	}

	// Atomic rollback: item 1 (KRT-A4, qty 4) ok, item 2 (TNR-85A, qty 5) insufficient -> 409, KRT-A4 stock remains 10
	failReq := httptest.NewRequest(http.MethodPost, "/api/orders", bytes.NewBufferString(`{
		"customer":"PT Maju",
		"items":[{"sku":"KRT-A4","qty":4},{"sku":"TNR-85A","qty":5}]
	}`))
	failRec := httptest.NewRecorder()
	h.ServeHTTP(failRec, failReq)
	if failRec.Code != http.StatusConflict {
		t.Fatalf("insufficient stock: expected 409, got %d: %s", failRec.Code, failRec.Body.String())
	}
	var errResp struct {
		Error struct {
			Code      string `json:"code"`
			SKU       string `json:"sku"`
			Available int    `json:"available"`
		} `json:"error"`
	}
	if err := json.Unmarshal(failRec.Body.Bytes(), &errResp); err != nil {
		t.Fatalf("decode 409: %v", err)
	}
	if errResp.Error.Code != "INSUFFICIENT_STOCK" || errResp.Error.SKU != "TNR-85A" || errResp.Error.Available != 3 {
		t.Fatalf("unexpected 409 payload: %+v", errResp)
	}

	var krtStock int
	if err := pool.QueryRow(context.Background(), `SELECT stock FROM products WHERE sku = 'KRT-A4'`).Scan(&krtStock); err != nil {
		t.Fatalf("query stock: %v", err)
	}
	if krtStock != 10 {
		t.Fatalf("expected KRT-A4 stock unchanged at 10, got %d", krtStock)
	}

	// Happy path create order: 2*54000 + 1*685000 = 793000
	okReq := httptest.NewRequest(http.MethodPost, "/api/orders", bytes.NewBufferString(`{
		"customer":"PT Maju Jaya",
		"items":[{"sku":"KRT-A4","qty":2},{"sku":"TNR-85A","qty":1}]
	}`))
	okRec := httptest.NewRecorder()
	h.ServeHTTP(okRec, okReq)
	if okRec.Code != http.StatusCreated {
		t.Fatalf("create order: expected 201, got %d: %s", okRec.Code, okRec.Body.String())
	}
	var created store.SalesOrder
	if err := json.Unmarshal(okRec.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode order: %v", err)
	}
	if created.Total != 793000 || created.Status != "CREATED" || len(created.Items) != 2 {
		t.Fatalf("unexpected created order: %+v", created)
	}

	// GET /api/orders/{id}
	getReq := httptest.NewRequest(http.MethodGet, "/api/orders/1", nil)
	getRec := httptest.NewRecorder()
	h.ServeHTTP(getRec, getReq)
	if getRec.Code != http.StatusOK {
		t.Fatalf("get order: expected 200, got %d", getRec.Code)
	}

	// Cancel order -> 200 and stock restored to 10
	cancelReq := httptest.NewRequest(http.MethodPost, "/api/orders/1/cancel", nil)
	cancelRec := httptest.NewRecorder()
	h.ServeHTTP(cancelRec, cancelReq)
	if cancelRec.Code != http.StatusOK {
		t.Fatalf("cancel order: expected 200, got %d: %s", cancelRec.Code, cancelRec.Body.String())
	}
	if err := pool.QueryRow(context.Background(), `SELECT stock FROM products WHERE sku = 'KRT-A4'`).Scan(&krtStock); err != nil {
		t.Fatalf("query restored stock: %v", err)
	}
	if krtStock != 10 {
		t.Fatalf("expected restored KRT-A4 stock 10, got %d", krtStock)
	}

	// Cancel again -> 409
	cancel2Req := httptest.NewRequest(http.MethodPost, "/api/orders/1/cancel", nil)
	cancel2Rec := httptest.NewRecorder()
	h.ServeHTTP(cancel2Rec, cancel2Req)
	if cancel2Rec.Code != http.StatusConflict {
		t.Fatalf("double cancel: expected 409, got %d: %s", cancel2Rec.Code, cancel2Rec.Body.String())
	}
}
