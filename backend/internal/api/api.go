package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"stockflow/internal/store"
)

type Server struct {
	store *store.Store
}

func NewRouter(s *store.Store) http.Handler {
	srv := &Server{store: s}
	mux := http.NewServeMux()

	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /api/products", srv.listProducts)
	mux.HandleFunc("GET /api/products/summary", srv.getProductSummary)
	mux.HandleFunc("POST /api/products", srv.createProduct)
	mux.HandleFunc("PUT /api/products/{id}", srv.updateProduct)
	mux.HandleFunc("DELETE /api/products/{id}", srv.deleteProduct)
	mux.HandleFunc("POST /api/products/{id}/stock", srv.adjustStock)
	mux.HandleFunc("GET /api/products/{id}/movements", srv.listMovements)
	mux.HandleFunc("GET /api/orders", srv.listOrders)
	mux.HandleFunc("POST /api/orders", srv.createOrder)
	mux.HandleFunc("GET /api/orders/{id}", srv.getOrder)
	mux.HandleFunc("POST /api/orders/{id}/cancel", srv.cancelOrder)
	mux.HandleFunc("GET /api/reports/daily-sales", srv.dailySalesReport)

	return corsMiddleware(mux)
}

func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Idempotency-Key")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, map[string]any{
		"error": map[string]any{
			"code":    code,
			"message": message,
		},
	})
}

func parseID(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}

func (s *Server) listProducts(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	limit, _ := strconv.Atoi(q.Get("limit"))
	if page < 1 {
		page = 1
	}
	if limit < 1 || limit > 100 {
		limit = 20
	}

	products, total, err := s.store.ListProducts(r.Context(), store.ListProductsParams{
		Search: q.Get("search"),
		Filter: q.Get("filter"),
		Page:   page,
		Limit:  limit,
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to load products")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"data":  products,
		"page":  page,
		"limit": limit,
		"total": total,
	})
}

func (s *Server) getProductSummary(w http.ResponseWriter, r *http.Request) {
	summary, err := s.store.GetProductSummary(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to load product summary")
		return
	}
	writeJSON(w, http.StatusOK, summary)
}

type productRequest struct {
	SKU      string `json:"sku"`
	Name     string `json:"name"`
	Price    *int   `json:"price"`
	Stock    *int   `json:"stock"`
	IsActive *bool  `json:"is_active"`
}

func (s *Server) createProduct(w http.ResponseWriter, r *http.Request) {
	var req productRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "invalid request body")
		return
	}

	sku := strings.TrimSpace(req.SKU)
	name := strings.TrimSpace(req.Name)
	if sku == "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "sku is required")
		return
	}
	if name == "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "name is required")
		return
	}
	if req.Price == nil || *req.Price < 0 {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "price must be a non-negative integer")
		return
	}

	stock := 0
	if req.Stock != nil {
		if *req.Stock < 0 {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "stock must be non-negative")
			return
		}
		stock = *req.Stock
	}

	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}

	prod, err := s.store.CreateProduct(r.Context(), store.CreateProductInput{
		SKU:      sku,
		Name:     name,
		Price:    *req.Price,
		Stock:    stock,
		IsActive: isActive,
	})
	if err != nil {
		if errors.Is(err, store.ErrDuplicateSKU) {
			writeError(w, http.StatusConflict, "DUPLICATE_SKU", "a product with this sku already exists")
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to create product")
		return
	}

	writeJSON(w, http.StatusCreated, prod)
}

func (s *Server) updateProduct(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "INVALID_ID", "invalid product id")
		return
	}

	var req productRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "invalid request body")
		return
	}

	sku := strings.TrimSpace(req.SKU)
	name := strings.TrimSpace(req.Name)
	if sku == "" || name == "" || req.Price == nil || *req.Price < 0 {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "sku, name, and non-negative price are required")
		return
	}

	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}

	prod, err := s.store.UpdateProduct(r.Context(), id, store.UpdateProductInput{
		SKU:      sku,
		Name:     name,
		Price:    *req.Price,
		IsActive: isActive,
	})
	if err != nil {
		switch {
		case errors.Is(err, store.ErrNotFound):
			writeError(w, http.StatusNotFound, "NOT_FOUND", "product not found")
		case errors.Is(err, store.ErrDuplicateSKU):
			writeError(w, http.StatusConflict, "DUPLICATE_SKU", "a product with this sku already exists")
		default:
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to update product")
		}
		return
	}

	writeJSON(w, http.StatusOK, prod)
}

func (s *Server) deleteProduct(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "INVALID_ID", "invalid product id")
		return
	}

	err := s.store.DeleteProduct(r.Context(), id)
	if err != nil {
		switch {
		case errors.Is(err, store.ErrNotFound):
			writeError(w, http.StatusNotFound, "NOT_FOUND", "product not found")
		case errors.Is(err, store.ErrProductHasHistory):
			writeError(w, http.StatusConflict, "PRODUCT_HAS_HISTORY", "cannot delete product with stock movement history")
		default:
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to delete product")
		}
		return
	}

	w.WriteHeader(http.StatusNoContent)
}
