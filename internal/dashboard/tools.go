package dashboard

import (
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/lynuxis2026-pixel/nexus-proxy/internal/storage"
)

func toolFilter(r *http.Request) (storage.ToolFilter, error) {
	q := r.URL.Query()
	f := storage.ToolFilter{Source: q.Get("source"), Provider: q.Get("provider"), Operation: q.Get("operation"), Limit: 100}
	if f.Operation != "" && f.Operation != "search" && f.Operation != "fetch" {
		return f, fmt.Errorf("operation must be search or fetch")
	}
	now := time.Now().UTC()
	switch q.Get("period") {
	case "", "today":
		f.Since = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	case "week":
		f.Since = now.AddDate(0, 0, -7)
	case "month":
		f.Since = now.AddDate(0, 0, -30)
	case "all":
	default:
		return f, fmt.Errorf("period must be today, week, month or all")
	}
	if raw := q.Get("limit"); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n < 1 || n > 100 {
			return f, fmt.Errorf("limit must be between 1 and 100")
		}
		f.Limit = n
	}
	return f, nil
}

func (s *Server) handleToolUsage(w http.ResponseWriter, r *http.Request) {
	f, err := toolFilter(r)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	events, groups := []storage.ToolEvent{}, []storage.ToolStats{}
	if s.db != nil {
		events, err = s.db.GetToolEvents(f)
		if err == nil {
			groups, err = s.db.GetToolStats(f)
		}
		if err != nil {
			http.Error(w, "could not read tool usage", http.StatusInternalServerError)
			return
		}
	}
	writeJSON(w, map[string]any{"events": events, "groups": groups, "reported_by": "client", "timezone": "UTC"})
}
