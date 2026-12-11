package dashboard

import (
	"sort"
	"time"

	"github.com/lynuxis2026-pixel/nexus-proxy/internal/storage"
)

// Model windows retain their original quota boundaries and model-only token
// totals. Tools are attached by timestamp. Tool-only intervals cover any gaps,
// so a provider never disappears just because it has no model traffic.
func (s *Server) providerWindows(provider string, duration time.Duration, dimension string, limit int) ([]*storage.UsageWindow, error) {
	provider = storage.CanonicalToolProvider(provider)
	windows, err := s.db.GetUsageWindows(provider, duration, dimension, 0)
	if err != nil {
		return nil, err
	}
	sort.SliceStable(windows, func(i, j int) bool { return windows[i].StartedAt.Before(windows[j].StartedAt) })
	out := []*storage.UsageWindow{}
	addGap := func(since, until time.Time) error {
		filter := storage.ToolFilter{Provider: provider, Since: since, Until: until}
		at, found, err := s.db.FirstToolTime(filter)
		if err != nil || !found {
			return err
		}
		groups, err := s.db.GetToolStats(filter)
		if err != nil {
			return err
		}
		w := &storage.UsageWindow{Provider: provider, StartedAt: at, Tools: groups, ToolOnly: true}
		if !until.IsZero() {
			end := until
			w.EndedAt = &end
			w.EndReason = "TOOL_ACTIVITY"
		}
		out = append(out, w)
		return nil
	}
	var cursor time.Time
	open := false
	for _, w := range windows {
		if err := addGap(cursor, w.StartedAt); err != nil {
			return nil, err
		}
		filter := storage.ToolFilter{Provider: provider, Since: w.StartedAt}
		if w.EndedAt != nil {
			filter.Until = *w.EndedAt
		}
		w.Tools, err = s.db.GetToolStats(filter)
		if err != nil {
			return nil, err
		}
		out = append(out, w)
		if w.EndedAt == nil {
			open = true
			break
		}
		cursor = *w.EndedAt
	}
	if !open {
		if err := addGap(cursor, time.Time{}); err != nil {
			return nil, err
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].StartedAt.After(out[j].StartedAt) })
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}
