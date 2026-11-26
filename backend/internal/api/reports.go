package api

import (
	"net/http"
	"regexp"
)

var datePattern = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

func (s *Server) dailySalesReport(w http.ResponseWriter, r *http.Request) {
	date := r.URL.Query().Get("date")
	if date == "" || !datePattern.MatchString(date) {
		writeError(w, http.StatusBadRequest, "INVALID_DATE", "date must be in YYYY-MM-DD format")
		return
	}

	report, err := s.store.GetDailySalesReport(r.Context(), date)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "failed to generate report")
		return
	}

	writeJSON(w, http.StatusOK, report)
}
