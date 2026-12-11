package proxy

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/lynuxis2026-pixel/nexus-proxy/internal/dashboard"
	"github.com/lynuxis2026-pixel/nexus-proxy/internal/storage"
)

const validToolReport = `{"event_id":"test-1","source":"trading-bot","provider":"ollama_cloud","operation":"fetch","success":true,"status":200,"duration_ms":42}`

type toolPublisher struct{ count int }

func (p *toolPublisher) Publish(kind string, _ interface{}) {
	if kind == "tool_event" {
		p.count++
	}
}

func TestToolReportAuthValidationAndIdempotency(t *testing.T) {
	db, err := storage.New(filepath.Join(t.TempDir(), "tools.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	pub := &toolPublisher{}
	h := toolEventHandler(db, "synthetic-token", pub)
	do := func(handler http.HandlerFunc, body, token, origin string) int {
		r := httptest.NewRequest("POST", "/v1/tool-events", strings.NewReader(body))
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		w := httptest.NewRecorder()
		handler(w, r)
		return w.Code
	}
	if got := do(toolEventHandler(db, "", nil), validToolReport, "", ""); got != 503 {
		t.Fatal(got)
	}
	for _, tc := range []struct {
		name, body, token, origin string
		status                    int
	}{
		{"missing token", validToolReport, "", "", 401},
		{"wrong token", validToolReport, "wrong", "", 401},
		{"browser", validToolReport, "synthetic-token", "http://example.test", 403},
		{"query text", strings.Replace(validToolReport, `"event_id"`, `"query":"private", "event_id"`, 1), "synthetic-token", "", 400},
		{"missing outcome", strings.Replace(validToolReport, `"success":true,`, "", 1), "synthetic-token", "", 400},
		{"missing duration", strings.Replace(validToolReport, `,"duration_ms":42`, "", 1), "synthetic-token", "", 400},
		{"invalid operation", strings.Replace(validToolReport, `"fetch"`, `"chat"`, 1), "synthetic-token", "", 400},
		{"negative latency", strings.Replace(validToolReport, `42`, `-1`, 1), "synthetic-token", "", 400},
		{"negative cost", strings.Replace(validToolReport, `"event_id"`, `"cost_usd":-0.01, "event_id"`, 1), "synthetic-token", "", 400},
		{"infinite cost", strings.Replace(validToolReport, `"event_id"`, `"cost_usd":1e999, "event_id"`, 1), "synthetic-token", "", 400},
		{"invalid status", strings.Replace(validToolReport, `200`, `999`, 1), "synthetic-token", "", 400},
		{"contradictory status", strings.Replace(validToolReport, `200`, `401`, 1), "synthetic-token", "", 400},
		{"private error", strings.Replace(validToolReport, `"event_id"`, `"error_code":"private body", "event_id"`, 1), "synthetic-token", "", 400},
		{"two objects", validToolReport + `{}`, "synthetic-token", "", 400},
		{"oversized", strings.Repeat(" ", 4096) + validToolReport, "synthetic-token", "", 400},
		{"created", validToolReport, "synthetic-token", "", 201},
		{"retried", validToolReport, "synthetic-token", "", 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := do(h, tc.body, tc.token, tc.origin); got != tc.status {
				t.Fatalf("status %d, want %d", got, tc.status)
			}
		})
	}
	if pub.count != 1 {
		t.Fatalf("duplicate SSE events: %d", pub.count)
	}
	stats, err := db.GetToolStats(storage.ToolFilter{})
	if err != nil || len(stats) != 1 || stats[0].Requests != 1 {
		t.Fatalf("stats: %+v %v", stats, err)
	}
}

func TestToolReportPreservesReportedCost(t *testing.T) {
	db, err := storage.New(filepath.Join(t.TempDir(), "tools.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	body := strings.Replace(validToolReport, `"event_id"`, `"cost_usd":0.01, "event_id"`, 1)
	r := httptest.NewRequest("POST", "/v1/tool-events", strings.NewReader(body))
	r.Header.Set("Authorization", "Bearer synthetic-token")
	w := httptest.NewRecorder()
	toolEventHandler(db, "synthetic-token", nil)(w, r)
	if w.Code != 201 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	events, err := db.GetToolEvents(storage.ToolFilter{})
	if err != nil || len(events) != 1 || events[0].CostUSD == nil || *events[0].CostUSD != .01 {
		t.Fatalf("cost: %+v %v", events, err)
	}
}

func TestToolReportRouteAndDashboardRoundTrip(t *testing.T) {
	scrubProviderEnv(t)
	dir := t.TempDir()
	cfg := filepath.Join(dir, "config.toml")
	t.Setenv("TEST_NEXUS_TOOL_TOKEN", "synthetic-token")
	if err := os.WriteFile(cfg, []byte("[catalog]\nenabled=false\n[tool_tracking]\ntoken=\"env:TEST_NEXUS_TOOL_TOKEN\"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	db, err := storage.New(filepath.Join(dir, "nexus.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	srv, err := New(&Config{ConfigPath: cfg}, db, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Shutdown()
	w := httptest.NewRecorder()
	r := httptest.NewRequest("POST", "/v1/tool-events", strings.NewReader(validToolReport))
	r.Header.Set("Authorization", "Bearer synthetic-token")
	srv.Routes().ServeHTTP(w, r)
	if w.Code != 201 {
		t.Fatalf("ingest: %d %s", w.Code, w.Body)
	}
	dash := dashboard.NewServer(0, 0, nil, db).Routes()
	w = httptest.NewRecorder()
	dash.ServeHTTP(w, httptest.NewRequest("GET", "/api/tool-usage?period=all&operation=fetch", nil))
	var result struct {
		Events []storage.ToolEvent `json:"events"`
		Groups []storage.ToolStats `json:"groups"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if w.Code != 200 || len(result.Events) != 1 || len(result.Groups) != 1 || result.Events[0].DurationMS != 42 {
		t.Fatalf("dashboard: %d %s", w.Code, w.Body)
	}
	for _, query := range []string{"operation=chat", "period=invalid", "limit=101", "limit=-1"} {
		w := httptest.NewRecorder()
		dash.ServeHTTP(w, httptest.NewRequest("GET", "/api/tool-usage?"+query, nil))
		if w.Code != 400 {
			t.Fatalf("accepted invalid filter %s: %d", query, w.Code)
		}
	}
}
