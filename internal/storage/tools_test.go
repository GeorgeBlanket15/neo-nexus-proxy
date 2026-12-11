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
