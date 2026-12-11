# Search and fetch tracking

NEXUS can record tool operations reported by connected applications. These
records are separate from proxied model requests: a search or fetch does not
increase model token counts, costs, or model request totals. The dashboard's
**Search & fetch activity** panel shows calls, outcomes, average duration,
per-app/provider totals, and the most recent 100 matching events.

This is a reporting API, not a search/fetch execution proxy. It does not
automatically discover existing tool traffic, import Ollama account usage,
or retrieve provider balances. An application must explicitly report its
completed operations, including failures. Historical events can be imported
using their original timestamps.

## Enable reporting

Generate a private, random token (for example `openssl rand -hex 32`). Add
the following to `~/.nexus/config.toml`:

```toml
[tool_tracking]
token = "env:NEXUS_TOOL_TRACKING_TOKEN"
```

Export that token in the environment of the process that starts NEXUS, then
restart NEXUS. Environment exported in a terminal is not automatically inherited
by desktop autostart. For autostart installations, supply the variable through
the service/launcher environment, or store the token literally in this private
config file. Limit access to the config and credentials to your user.

The token is separate from LLM provider API keys. Only an explicitly configured,
nonempty token enables reporting. If the `env:` variable is missing, reporting
remains disabled. Token changes require a NEXUS restart. Producer applications
need the same token; it must stay in their backend, never browser code.

## Report one completed operation

Send `POST /v1/tool-events` to the **proxy** port (default 3000), not the
dashboard port (2222):

```bash
curl --fail-with-body http://nexus-app:3000/v1/tool-events \
  -H "Authorization: Bearer $NEXUS_TOOL_TRACKING_TOKEN" \
  -H 'Content-Type: application/json' \
  --data '{
    "event_id": "example-search-001",
    "source": "trading-bot",
    "provider": "ollama_cloud",
    "operation": "search",
    "success": true,
    "status": 200,
    "duration_ms": 530
  }'
```

This records a synthetic example; it makes no provider request. Use a fresh
UUID for each real operation. Retries of that report must reuse its original
event ID. The first accepted report returns `201` with
`{"recorded":true,"duplicate":false}`; a repeated `(source,event_id)` returns
`200` with `{"recorded":false,"duplicate":true}`. Duplicate reports do not
change the original record or increment totals.

| Field | Meaning |
| --- | --- |
| `event_id` | Required producer-generated ID; stable across report retries |
| `source` | Required app name, e.g. `trading-bot` |
| `provider` | Required service name, e.g. `ollama_cloud`, `chromedp`, `brave`, `serper` |
| `operation` | Required: `search` or `fetch` |
| `success` | Required boolean: whether the tool operation succeeded |
| `status` | Required integer: HTTP status 100–599, or 0 when no status is available |
| `duration_ms` | Required integer, 0–86,400,000; measured operation duration |
| `occurred_at` | Optional RFC 3339 timestamp; defaults to receipt time, must not be over five minutes in the future |
| `error_code` | Optional: `http`, `transport`, `cancelled`, `invalid_response`, `tool_error`, or empty |

IDs, source and provider names must start with an ASCII letter/digit and contain
at most 128 characters from letters, digits, `_`, `-`, `.`, and `:`. Successful
reports require a 2xx or zero status and an empty error code. A 2xx HTTP response
may still be reported as failed, for example when it contains invalid tool data.
Report local operations with status 0 if HTTP status is unavailable.

JSON requests are limited to 4096 bytes; unknown fields, multiple JSON objects,
missing required values, and invalid metadata return `400`. Requests without the
correct bearer token return `401`; browser `Origin` headers return `403`.
Disabled reporting or unavailable storage returns `503`. Storage write failures
return `500`. For transient failures, retry with bounded backoff and the same ID.
Applications should keep tracking failures separate from tool execution failures.

Do not submit search queries, fetched URLs, page text, model output, raw errors,
or credentials. NEXUS rejects such extra fields. `source` and `provider` are
labels, not fields for encoding private content. Reports are trusted producer
metadata; NEXUS does not verify them with the upstream provider or calculate
provider charges from them.

## Read and display activity

Open the dashboard (e.g. `http://nexus-app:2222`) and find **Search & fetch
activity** in Overview. Filter by operation and time range. Successful new
reports trigger a live refresh over the existing SSE connection; the panel
also refreshes every 15 seconds and offers a manual refresh button. Read errors
leave the last results visible with a warning and retry action.

`GET /api/tool-usage` on the dashboard port returns `events`, aggregated `groups`,
`reported_by: "client"`, and `timezone: "UTC"`. Optional query parameters:

- `period=today|week|month|all`: defaults to today; today starts at UTC midnight,
  week covers the preceding seven days, month the preceding thirty days.
- `operation=search|fetch`, `source=...`, `provider=...`: exact-match filters.
- `limit=1..100`: recent-event limit, default 100. Totals cover all matching
  records, independently of this limit.

The read API follows the existing dashboard access model. Restrict dashboard
network access appropriately when deploying outside your own computer.

## Trading Bot integration contract

This NEXUS change deliberately does not modify Trading Bot. Its model base URL
setting routes model calls only; changing that URL cannot create tool reports.
A future Trading Bot integration should explicitly opt in with a reporting URL
and token, then emit one event after each actual search/fetch attempt.

Measure elapsed time around the provider call; report provider selection,
success/failure, a status when known, and an allowlisted error code. Keep one
event ID per operation even when a report is retried. Never rerun a search or
fetch merely because reporting failed. Use bounded asynchronous reporting or a
bounded timeout so a tracking outage does not hold up research.

The `ibkr-ai-integration` checkout already implements Ollama fetch when
`WEB_FETCH_PROVIDER=ollama_cloud`. Its default fetcher is Chromium when that
setting is absent. Both can be represented by this API without changing their
network routing. This feature records app-reported operations, not automatic
Ollama subscription quota or account-wide usage synchronization.
