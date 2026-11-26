package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"stockflow/internal/store"
)

type adjustStockRequest struct {
	Type string `json:"type"`
	Qty  int    `json:"qty"`
	Note string `json:"note"`
}

func (s *Server) adjustStock(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "INVALID_ID", "invalid product id")
		return
	}

	var req adjustStockRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "INVALID_JSON", "invalid request body")
		return
	}

	if req.Type != "in" && req.Type != "out" {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "type must be 'in' or 'out'")
		return
	}
	if req.Qty <= 0 {
		writeError(w, http.StatusBadRequest, "VALIDATION_ERROR", "qty must be a positive integer")
		return
	}

	prod, mov, err := s.store.AdjustStock(r.Context(), id, req.Type, req.Qty, strings.TrimSpace(req.Note))
	if err != nil {
		var insuff *store.InsufficientStockError
		switch {
		case errors.As(err, &insuff):
			writeJSON(w, http.StatusConflict, map[string]any{
				"error": map[string]any{
					"code":      "INSUFFICIENT_STOCK",
					"available": insuff.Available,
					"message":   insuff.Error(),
				},
			})
		case errors.Is(err, store.ErrNotFound):
			writeError(w, http.StatusNotFound, "NOT_FOUND", "product not found")
		default:
			writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to adjust stock")
		}
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"product":  prod,
		"movement": mov,
	})
}

func (s *Server) listMovements(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "INVALID_ID", "invalid product id")
		return
	}

	movements, err := s.store.ListMovements(r.Context(), id)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			writeError(w, http.StatusNotFound, "NOT_FOUND", "product not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to load movements")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"data": movements,
	})
}
