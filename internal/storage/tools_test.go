package storage

import (
	"path/filepath"
	"testing"
	"time"
)

func TestToolEventsPersistenceDedupFiltersAndModelSeparation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tools.db")
	db, err := New(path)
	if err != nil {
		t.Fatal(err)
	}
	when := time.Now().UTC().Truncate(time.Second)
	e := ToolEvent{EventID: "unique-1", OccurredAt: when, Source: "trading-bot", Provider: "ollama_cloud",
		Operation: "search", Success: true, Status: 200, DurationMS: 100}
	if inserted, err := db.RecordToolEvent(e); err != nil || !inserted {
		t.Fatalf("insert: %v %v", inserted, err)
	}
	e.DurationMS = 9999
	if inserted, err := db.RecordToolEvent(e); err != nil || inserted {
		t.Fatalf("duplicate: %v %v", inserted, err)
	}
	e.EventID, e.Operation, e.Success, e.Status, e.DurationMS = "unique-2", "fetch", false, 429, 300
	e.OccurredAt = when.Add(time.Second)
	if _, err := db.RecordToolEvent(e); err != nil {
		t.Fatal(err)
	}
	// Identical event ids from independent producers are distinct.
	e.Source = "another-app"
	if _, err := db.RecordToolEvent(e); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = New(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	events, err := db.GetToolEvents(ToolFilter{Source: "trading-bot", Limit: 1})
	if err != nil || len(events) != 1 || events[0].EventID != "unique-2" {
		t.Fatalf("events: %+v %v", events, err)
	}
	stats, err := db.GetToolStats(ToolFilter{Source: "trading-bot", Limit: 1})
	if err != nil || len(stats) != 2 {
		t.Fatalf("stats: %+v %v", stats, err)
	}
	for _, s := range stats {
		if s.Requests != 1 {
			t.Fatalf("duplicate counted: %+v", s)
		}
		if s.Operation == "search" && (s.AvgDuration != 100 || s.Succeeded != 1) {
			t.Fatalf("original overwritten: %+v", s)
		}
		if s.Operation == "fetch" && s.Failed != 1 {
			t.Fatalf("failure absent: %+v", s)
		}
	}
	filtered, err := db.GetToolEvents(ToolFilter{Operation: "search", Provider: "ollama_cloud", Since: when.Add(time.Millisecond)})
	if err != nil || len(filtered) != 0 {
		t.Fatalf("time filter: %+v %v", filtered, err)
	}
	var models, usage int
	if err := db.conn.QueryRow("SELECT count(*) FROM requests").Scan(&models); err != nil {
		t.Fatal(err)
	}
	if err := db.conn.QueryRow("SELECT count(*) FROM usage_events").Scan(&usage); err != nil {
		t.Fatal(err)
	}
	if models != 0 || usage != 0 {
		t.Fatalf("tool calls polluted model accounting: %d %d", models, usage)
	}
}

func TestToolCostMigrationAndUnknownVersusZero(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy-tools.db")
	db, err := New(path)
	if err != nil {
		t.Fatal(err)
	}
	e := ToolEvent{EventID: "unknown", OccurredAt: time.Now().UTC(), Source: "test", Provider: "ollama_cloud", Operation: "search", Success: true, Status: 200}
	if _, err := db.RecordToolEvent(e); err != nil {
		t.Fatal(err)
	}
	// Simulate the original branch's tool_events schema, which had no cost field.
	if _, err := db.conn.Exec("ALTER TABLE tool_events DROP COLUMN cost_usd"); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = New(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for id, cost := range map[string]float64{"free": 0, "reported": 0.01} {
		e.EventID, e.CostUSD, e.Provider = id, &cost, "ollama-cloud"
		if _, err := db.RecordToolEvent(e); err != nil {
			t.Fatal(err)
		}
	}
	events, err := db.GetToolEvents(ToolFilter{Provider: "ollama-cloud"})
	if err != nil || len(events) != 3 {
		t.Fatalf("migration: %+v %v", events, err)
	}
	for _, e := range events {
		if e.Provider != "ollama-cloud" {
			t.Fatal(e.Provider)
		}
		if e.EventID == "unknown" && e.CostUSD != nil {
			t.Fatalf("unknown became free: %+v", e)
		}
		if e.EventID == "free" && (e.CostUSD == nil || *e.CostUSD != 0) {
			t.Fatal("reported zero lost")
		}
		if e.EventID == "reported" && (e.CostUSD == nil || *e.CostUSD != .01) {
			t.Fatal("reported cost lost")
		}
	}
	stats, err := db.GetToolStats(ToolFilter{Provider: "ollama_cloud"})
	if err != nil || len(stats) != 1 || stats[0].Requests != 3 {
		t.Fatalf("aliases not grouped: %+v %v", stats, err)
	}
}
