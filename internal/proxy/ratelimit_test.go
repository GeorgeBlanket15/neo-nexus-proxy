// SPDX-License-Identifier: Apache-2.0
// Copyright (c) 2026 NEXUS contributors

package proxy

import (
	"encoding/json"
	"net/http"
	"strconv"
	"testing"
	"time"
)

// errorEnvelope is the {"error":{"type","message"}} shape both endpoints share.
type errorEnvelope struct {
	Error struct {
		Type    string `json:"type"`
		Message string `json:"message"`
	} `json:"error"`
}

// wantRateLimitType is the error type each endpoint's clients recognise as a 429.
var wantRateLimitType = map[string]string{
	"/v1/messages":         "rate_limit_error",
	"/v1/chat/completions": "rate_limit_exceeded",
}

// coolProvider puts every key of the named provider on cooldown until deadline,
// the same state a 429 on its last key leaves behind.
func coolProvider(t *testing.T, h *Handler, name string, deadline time.Time) {
	t.Helper()
	active := h.providers[name]
	if active == nil {
		t.Fatalf("provider %q is not registered", name)
	}
	for idx := range active.keys {
		h.coolKey(active, name, idx, time.Until(deadline), probeTarget{model: "shared"})
		active.mu.Lock()
		active.cool[idx] = deadline
		active.mu.Unlock()
	}
	if providerHealthy(t, h, name) {
		t.Fatalf("provider %q should be unavailable once all its keys cool", name)
	}
}

func retryAfterSeconds(t *testing.T, header http.Header) int {
	t.Helper()
	raw := header.Get("Retry-After")
	secs, err := strconv.Atoi(raw)
	if err != nil {
		t.Fatalf("Retry-After = %q, want whole seconds", raw)
	}
	return secs
}

func TestRateLimit_AllServingProvidersOutOfUsageAnswers429WithRetryAfter(t *testing.T) {
	for _, path := range []string{"/v1/messages", "/v1/chat/completions"} {
		t.Run(path, func(t *testing.T) {
			owner := startFakeModelProvider(t, &fakeModelProvider{
				ids:        []string{"known"},
				chatStatus: func(*http.Request, string) int { return http.StatusTooManyRequests },
			})
			h := newModelsHandler(t, "direct", modelsProvider{name: "owner", url: owner.srv.URL, tier: "standard"})
			discover(t, h)

			// The first request hits the upstream limit and cools the only key.
			if rec := doModelRequest(h, path, "known"); rec.Code != http.StatusTooManyRequests {
				t.Fatalf("first request = %d, want the upstream 429 relayed: %s", rec.Code, rec.Body)
			}

			// The next one never leaves NEXUS: nobody can serve it right now.
			rec := doModelRequest(h, path, "known")
			if rec.Code != http.StatusTooManyRequests {
				t.Fatalf("status = %d, want 429: %s", rec.Code, rec.Body)
			}
			var body errorEnvelope
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("body is not JSON: %v: %s", err, rec.Body)
			}
			if body.Error.Type != wantRateLimitType[path] {
				t.Errorf("error type = %q, want %q", body.Error.Type, wantRateLimitType[path])
			}
			wantMsg := "all providers for model known have reached their usage limits; retry later"
			if body.Error.Message != wantMsg {
				t.Errorf("message = %q, want %q", body.Error.Message, wantMsg)
			}
			if secs := retryAfterSeconds(t, rec.Header()); secs < 1 || secs > int(initialKeyBackoff/time.Second) {
				t.Errorf("Retry-After = %d, want 1..%d (the first cooldown)", secs, int(initialKeyBackoff/time.Second))
			}
			if owner.chat.Load() != 1 {
				t.Errorf("upstream hits = %d, want 1: a cooling provider must not be called", owner.chat.Load())
			}
		})
	}
}

func TestRateLimit_RetryAfterIsTheEarliestRecoveryAmongServingProviders(t *testing.T) {
	for _, path := range []string{"/v1/messages", "/v1/chat/completions"} {
		t.Run(path, func(t *testing.T) {
			a := newFakeModelProvider(t, "shared")
			b := newFakeModelProvider(t, "shared")
			other := newFakeModelProvider(t, "unrelated")
			h := newModelsHandler(t, "direct",
				modelsProvider{name: "a", url: a.srv.URL, tier: "standard"},
				modelsProvider{name: "b", url: b.srv.URL, tier: "standard"},
				modelsProvider{name: "other", url: other.srv.URL, tier: "standard"},
			)
			discover(t, h)

			now := time.Now()
			coolProvider(t, h, "a", now.Add(90*time.Second))
			coolProvider(t, h, "b", now.Add(40*time.Second))
			// A provider that does not serve the model never shortens the wait.
			coolProvider(t, h, "other", now.Add(5*time.Second))

			rec := doModelRequest(h, path, "shared")
			if rec.Code != http.StatusTooManyRequests {
				t.Fatalf("status = %d, want 429: %s", rec.Code, rec.Body)
			}
			if secs := retryAfterSeconds(t, rec.Header()); secs != 40 {
				t.Errorf("Retry-After = %d, want 40 (provider b recovers first)", secs)
			}
		})
	}
}

func TestRateLimit_OverdueProbeAdvisesRetryingInOneSecond(t *testing.T) {
	for _, path := range []string{"/v1/messages", "/v1/chat/completions"} {
		t.Run(path, func(t *testing.T) {
			a := newFakeModelProvider(t, "shared")
			h := newModelsHandler(t, "direct", modelsProvider{name: "a", url: a.srv.URL, tier: "standard"})
			discover(t, h)

			// The probe is due but has not run yet: the wait is about to end.
			coolProvider(t, h, "a", time.Now().Add(-2*time.Second))

			rec := doModelRequest(h, path, "shared")
			if rec.Code != http.StatusTooManyRequests {
				t.Fatalf("status = %d, want 429: %s", rec.Code, rec.Body)
			}
			if secs := retryAfterSeconds(t, rec.Header()); secs != 1 {
				t.Errorf("Retry-After = %d, want 1 for an overdue probe", secs)
			}
		})
	}
}
