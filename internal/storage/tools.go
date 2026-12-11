package storage

import (
	"fmt"
	"time"
)

// ToolEvent contains metadata only. No queries, page URLs, credentials or
// response bodies are accepted or stored. These are client-reported events,
// not provider billing records or model token usage.
type ToolEvent struct {
	ID         int64     `json:"id,omitempty"`
	EventID    string    `json:"event_id"`
	OccurredAt time.Time `json:"occurred_at"`
	Source     string    `json:"source"`
	Provider   string    `json:"provider"`
	Operation  string    `json:"operation"`
	Success    bool      `json:"success"`
	Status     int       `json:"status"`
	DurationMS int64     `json:"duration_ms"`
	ErrorCode  string    `json:"error_code"`
}

// RecordToolEvent is idempotent by producer source and event id. A retry never
// changes the original event, even if a producer resends different metadata.
func (db *DB) RecordToolEvent(e ToolEvent) (bool, error) {
	r, err := db.conn.Exec(`INSERT INTO tool_events
		(event_id, occurred_at, source, provider, operation, success, status, duration_ms, error_code)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT(source,event_id) DO NOTHING`,
		e.EventID, e.OccurredAt.UTC().Format(time.RFC3339Nano), e.Source, e.Provider,
		e.Operation, e.Success, e.Status, e.DurationMS, e.ErrorCode)
	if err != nil {
		return false, err
	}
	n, err := r.RowsAffected()
	return n == 1, err
}

type ToolFilter struct {
	Since     time.Time
	Source    string
	Provider  string
	Operation string
	Limit     int
}

func toolWhere(f ToolFilter) (string, []any) {
	q, args := " WHERE 1=1", []any{}
	if !f.Since.IsZero() {
		q += " AND julianday(occurred_at) >= julianday(?)"
		args = append(args, f.Since.UTC().Format(time.RFC3339Nano))
	}
	for _, item := range []struct{ col, value string }{
		{"source", f.Source}, {"provider", f.Provider}, {"operation", f.Operation},
	} {
		if item.value != "" {
			q += " AND " + item.col + " = ?"
			args = append(args, item.value)
		}
	}
	return q, args
}

func (db *DB) GetToolEvents(f ToolFilter) ([]ToolEvent, error) {
	where, args := toolWhere(f)
	limit := f.Limit
	if limit <= 0 || limit > 100 {
		limit = 100
	}
	args = append(args, limit)
	rows, err := db.conn.Query(`SELECT id, event_id, occurred_at, source, provider,
		operation, success, status, duration_ms, error_code FROM tool_events`+where+
		` ORDER BY julianday(occurred_at) DESC, id DESC LIMIT ?`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ToolEvent{}
	for rows.Next() {
		var e ToolEvent
		var timestamp string
		if err := rows.Scan(&e.ID, &e.EventID, &timestamp, &e.Source, &e.Provider,
			&e.Operation, &e.Success, &e.Status, &e.DurationMS, &e.ErrorCode); err != nil {
			return nil, err
		}
		e.OccurredAt, err = time.Parse(time.RFC3339Nano, timestamp)
		if err != nil {
			return nil, fmt.Errorf("invalid tool event timestamp: %w", err)
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

type ToolStats struct {
	Source      string  `json:"source"`
	Provider    string  `json:"provider"`
	Operation   string  `json:"operation"`
	Requests    int     `json:"requests"`
	Succeeded   int     `json:"succeeded"`
	Failed      int     `json:"failed"`
	AvgDuration float64 `json:"avg_duration_ms"`
}

func (db *DB) GetToolStats(f ToolFilter) ([]ToolStats, error) {
	where, args := toolWhere(f)
	rows, err := db.conn.Query(`SELECT source, provider, operation, count(*),
		sum(CASE WHEN success THEN 1 ELSE 0 END),
		sum(CASE WHEN success THEN 0 ELSE 1 END), avg(duration_ms)
		FROM tool_events`+where+` GROUP BY source, provider, operation
		ORDER BY source, provider, operation`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ToolStats{}
	for rows.Next() {
		var s ToolStats
		if err := rows.Scan(&s.Source, &s.Provider, &s.Operation, &s.Requests,
			&s.Succeeded, &s.Failed, &s.AvgDuration); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}
