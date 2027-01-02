package admin

import (
	"net/http"
	"strings"
	"time"
)

// handleUsage returns per-purpose/provider/model model usage for a time window.
// Defaults to the last 24h; since accepts RFC3339, and hours is a convenience.
func (s *Server) handleUsage(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	since := strings.TrimSpace(q.Get("since"))
	if since == "" {
		hours := queryInt(r, "hours", 24)
		if hours < 1 || hours > 24*90 {
			hours = 24
		}
		since = s.clock().Add(-time.Duration(hours) * time.Hour).Format(time.RFC3339)
	}
	items, err := s.deps.Store.ListModelUsage(r.Context(), since, queryInt(r, "limit", 200))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	summary, err := s.deps.Store.SummarizeModelUsage(r.Context(), since)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	writeOK(w, map[string]any{
		"since": since, "items": items, "count": len(items), "summary": summary,
	})
}
