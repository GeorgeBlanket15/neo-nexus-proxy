package dashboard

import (
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/lynuxis2026-pixel/nexus-proxy/internal/storage"
)

func TestProviderWindowsGroupToolsWithoutAddingModelTokens(t *testing.T) {
	db := newUsageTestDB(t)
	now := time.Now().UTC().Truncate(time.Second)
	if _, err := db.RecordUsageEvent(&storage.UsageEvent{CreatedAt: now.Add(-time.Minute), Provider: "ollama-cloud", ModelUsed: "test-model", Status: 200, Success: true, In: ip(10), Out: ip(2)}); err != nil {
		t.Fatal(err)
	}
	for i, provider := range []string{"ollama_cloud", "ollama-cloud"} {
		operation := []string{"search", "fetch"}[i]
		if _, err := db.RecordToolEvent(storage.ToolEvent{EventID: operation, Source: "test-app", Provider: provider, Operation: operation,
			OccurredAt: now, Status: 200, Success: true, DurationMS: 30}); err != nil {
			t.Fatal(err)
		}
	}
	s := &Server{db: db}
	w := httptest.NewRecorder()
	s.Routes().ServeHTTP(w, httptest.NewRequest("GET", "/api/usage/windows", nil))
	var result struct {
		Windows []storage.UsageWindow `json:"windows"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if w.Code != 200 || len(result.Windows) != 1 {
		t.Fatalf("windows: %d %s", w.Code, w.Body)
	}
	window := result.Windows[0]
	if window.Provider != "ollama-cloud" || window.Requests != 1 || window.TotalTokens != 12 || len(window.Tools) != 2 || window.ToolOnly {
		t.Fatalf("incorrect grouping or inflated model usage: %+v", window)
	}
	for _, tool := range window.Tools {
		if tool.Requests != 1 || tool.Provider != "ollama-cloud" {
			t.Fatalf("tool: %+v", tool)
		}
	}
}

func TestProviderWindowsRetainToolsInGapsAndWithoutModels(t *testing.T) {
	db := newUsageTestDB(t)
	now := time.Now().UTC().Truncate(time.Second)
	for _, at := range []time.Time{now.Add(-12 * time.Hour), now.Add(-4 * time.Hour)} {
		if _, err := db.RecordUsageEvent(&storage.UsageEvent{CreatedAt: at, Provider: "ollama-cloud", Status: 200, Success: true, In: ip(5)}); err != nil {
			t.Fatal(err)
		}
	}
	// Includes the exact end of a closed model window and the next model start.
	for i, hours := range []time.Duration{-13, -7, -6, -4, -3} {
		if _, err := db.RecordToolEvent(storage.ToolEvent{EventID: string(rune('a' + i)), OccurredAt: now.Add(hours * time.Hour), Source: "test", Provider: "ollama-cloud", Operation: "search", Success: true, Status: 200}); err != nil {
			t.Fatal(err)
		}
	}
	s := &Server{db: db}
	windows, err := s.providerWindows("ollama-cloud", 5*time.Hour, "5h", 0)
	if err != nil || len(windows) != 4 {
		t.Fatalf("windows: %+v %v", windows, err)
	}
	modelRequests, toolRequests := 0, 0
	for _, window := range windows {
		modelRequests += window.Requests
		for _, tool := range window.Tools {
			toolRequests += tool.Requests
		}
		if window.ToolOnly && (window.Quota != nil || window.TotalTokens != 0 || window.Requests != 0) {
			t.Fatalf("inferred model usage from tools: %+v", window)
		}
	}
	if modelRequests != 2 || toolRequests != 5 {
		t.Fatalf("lost or duplicated records: %d models, %d tools", modelRequests, toolRequests)
	}
	limited, err := s.providerWindows("ollama-cloud", 5*time.Hour, "5h", 2)
	if err != nil || len(limited) != 2 || !limited[0].StartedAt.Equal(windows[0].StartedAt) {
		t.Fatalf("limit: %+v %v", limited, err)
	}
	if _, err := db.RecordToolEvent(storage.ToolEvent{EventID: "only-tool", OccurredAt: now, Source: "test", Provider: "another-provider", Operation: "fetch", Success: true}); err != nil {
		t.Fatal(err)
	}
	toolOnly, err := s.providerWindows("another-provider", 5*time.Hour, "5h", 20)
	if err != nil || len(toolOnly) != 1 || !toolOnly[0].ToolOnly || toolOnly[0].EndedAt != nil {
		t.Fatalf("tool-only provider missing: %+v %v", toolOnly, err)
	}
}
