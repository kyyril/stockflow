package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"stockflow/internal/store"
)

type createOrderRequest struct {
	Customer string `json:"customer"`
	Items    []struct {
		SKU string `json:"sku"`
		Qty int    `json:"qty"`
	} `json:"items"`
}

func (s *Server) createOrder(w http.ResponseWriter, r *http.Request) {
	var req createOrderRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "invalid request body")
		return
	}

	customer := strings.TrimSpace(req.Customer)
	if customer == "" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "customer is required")
		return
	}
	if len(req.Items) == 0 {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "at least one order item is required")
		return
	}

	seen := make(map[string]bool, len(req.Items))
	items := make([]store.OrderItemInput, 0, len(req.Items))
	for _, it := range req.Items {
		sku := strings.TrimSpace(it.SKU)
		if sku == "" {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "item sku is required")
			return
		}
		if it.Qty <= 0 {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", fmt.Sprintf("qty for %s must be greater than 0", sku))
			return
		}
		if seen[sku] {
			writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", fmt.Sprintf("duplicate sku in order: %s", sku))
			return
		}
		seen[sku] = true
		items = append(items, store.OrderItemInput{SKU: sku, Qty: it.Qty})
	}

	order, err := s.store.CreateOrder(r.Context(), customer, items, strings.TrimSpace(r.Header.Get("Idempotency-Key")))
	if err != nil {
		var unk *store.UnknownSKUError
		var insuff *store.InsufficientStockError
		switch {
		case errors.As(err, &unk):
			writeError(w, http.StatusBadRequest, "UNKNOWN_SKU", unk.Error())
		case errors.As(err, &insuff):
			writeJSON(w, http.StatusConflict, map[string]any{
				"error": map[string]any{
					"code":      "INSUFFICIENT_STOCK",
					"sku":       insuff.SKU,
					"available": insuff.Available,
					"message":   insuff.Error(),
				},
			})
		default:
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to create order")
		}
		return
	}

	writeJSON(w, http.StatusCreated, order)
}

func (s *Server) listOrders(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	orders, err := s.store.ListOrders(r.Context(), limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to load orders")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": orders})
}

func (s *Server) getOrder(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "INVALID_ID", "invalid order id")
		return
	}

	order, err := s.store.GetOrder(r.Context(), id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "order not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to load order")
		return
	}

	writeJSON(w, http.StatusOK, order)
}

func (s *Server) cancelOrder(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "INVALID_ID", "invalid order id")
		return
	}

	order, err := s.store.CancelOrder(r.Context(), id)
	if err != nil {
		switch {
		case errors.Is(err, store.ErrNotFound):
			writeError(w, http.StatusNotFound, "NOT_FOUND", "order not found")
		case errors.Is(err, store.ErrAlreadyCancelled):
			writeError(w, http.StatusConflict, "ORDER_ALREADY_CANCELLED", "order is already cancelled")
		default:
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to cancel order")
		}
		return
	}

	writeJSON(w, http.StatusOK, order)
}
