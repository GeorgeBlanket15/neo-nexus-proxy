package proxy

import (
	"crypto/subtle"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"regexp"
	"strings"
	"time"

	"github.com/lynuxis2026-pixel/nexus-proxy/internal/config"
	"github.com/lynuxis2026-pixel/nexus-proxy/internal/storage"
)

var toolLabel = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.:-]{0,127}$`)

// toolEventHandler accepts opt-in, authenticated producer reports. It never
// executes a search/fetch itself and does not change model usage accounting.
func toolEventHandler(db *storage.DB, token string, broker EventPublisher) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if token == "" {
			http.Error(w, "tool tracking is disabled", http.StatusServiceUnavailable)
			return
		}
		// Browser origins cannot submit telemetry, even with a token. Producers
		// must use a server-side client and keep the token out of frontend code.
		if r.Header.Get("Origin") != "" {
			http.Error(w, "browser-origin reports are not accepted", http.StatusForbidden)
			return
		}
		got := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if got == r.Header.Get("Authorization") || subtle.ConstantTimeCompare([]byte(got), []byte(token)) != 1 {
			http.Error(w, "invalid tool tracking token", http.StatusUnauthorized)
			return
		}
		r.Body = http.MaxBytesReader(w, r.Body, 4096)
		var input struct {
			EventID    string    `json:"event_id"`
			OccurredAt time.Time `json:"occurred_at"`
			Source     string    `json:"source"`
			Provider   string    `json:"provider"`
			Operation  string    `json:"operation"`
			Success    *bool     `json:"success"`
			Status     *int      `json:"status"`
			DurationMS *int64    `json:"duration_ms"`
			ErrorCode  string    `json:"error_code"`
			CostUSD    *float64  `json:"cost_usd"`
		}
		dec := json.NewDecoder(r.Body)
		dec.DisallowUnknownFields()
		if err := dec.Decode(&input); err != nil {
			http.Error(w, "invalid tool event JSON (metadata only, maximum 4096 bytes)", http.StatusBadRequest)
			return
		}
		if dec.Decode(&struct{}{}) != io.EOF {
			http.Error(w, "expected one JSON object", http.StatusBadRequest)
			return
		}
		validError := input.ErrorCode == "" || input.ErrorCode == "http" || input.ErrorCode == "transport" ||
			input.ErrorCode == "cancelled" || input.ErrorCode == "invalid_response" || input.ErrorCode == "tool_error"
		if !toolLabel.MatchString(input.EventID) || !toolLabel.MatchString(input.Source) || !toolLabel.MatchString(input.Provider) ||
			(input.Operation != "search" && input.Operation != "fetch") || input.Success == nil || input.Status == nil ||
			input.DurationMS == nil || *input.DurationMS < 0 || *input.DurationMS > 86400000 ||
			(*input.Status != 0 && (*input.Status < 100 || *input.Status > 599)) || !validError ||
			input.OccurredAt.After(time.Now().Add(5*time.Minute)) ||
			(*input.Success && (input.ErrorCode != "" || (*input.Status != 0 && (*input.Status < 200 || *input.Status >= 300)))) {
			http.Error(w, "invalid tool event metadata; check required fields, operation, outcome and timestamps", http.StatusBadRequest)
			return
		}
		if input.CostUSD != nil && (math.IsNaN(*input.CostUSD) || math.IsInf(*input.CostUSD, 0) || *input.CostUSD < 0 || *input.CostUSD > 1000000) {
			http.Error(w, "cost_usd must be a finite nonnegative amount up to 1000000, or null", http.StatusBadRequest)
			return
		}
		if input.OccurredAt.IsZero() {
			input.OccurredAt = time.Now().UTC()
		}
		if db == nil {
			http.Error(w, "tool event storage is unavailable", http.StatusServiceUnavailable)
			return
		}
		event := storage.ToolEvent{EventID: input.EventID, OccurredAt: input.OccurredAt, Source: input.Source,
			Provider: storage.CanonicalToolProvider(input.Provider), Operation: input.Operation, Success: *input.Success, Status: *input.Status,
			DurationMS: *input.DurationMS, ErrorCode: input.ErrorCode, CostUSD: input.CostUSD}
		inserted, err := db.RecordToolEvent(event)
		if err != nil {
			http.Error(w, "could not store tool event", http.StatusInternalServerError)
			return
		}
		if inserted && broker != nil {
			broker.Publish("tool_event", map[string]bool{"refresh": true})
		}
		w.Header().Set("Content-Type", "application/json")
		if inserted {
			w.WriteHeader(http.StatusCreated)
		}
		_ = json.NewEncoder(w).Encode(map[string]bool{"recorded": inserted, "duplicate": !inserted})
	}
}

func toolTrackingToken(path string) (string, error) {
	cfg, err := config.Load(path)
	if err != nil {
		return "", err
	}
	return config.ResolveKey(cfg.ToolTracking.Token), nil
}
