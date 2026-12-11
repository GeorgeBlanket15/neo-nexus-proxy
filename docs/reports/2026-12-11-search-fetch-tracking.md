# Search and fetch tracking verification

Branch: `feat/search-fetch-tracking` (NEXUS only).

Searches and page fetches performed by applications outside NEXUS were missing
from its usage views. This change adds an opt-in reporting API and displays
reported tool calls alongside the same provider's model requests, without
adding tool calls to model token or model cost accounting.

## Delivered

- `POST /v1/tool-events`: bearer-token authentication, browser-origin rejection,
  a 4 KiB input limit, strict metadata validation and idempotent `(source,event_id)`
  handling. Reporting is disabled until configured.
- Persistent tool records and aggregates. No queries, fetched URLs, page content,
  credentials or arbitrary error text are accepted. Optional client-reported
  costs preserve unknown versus explicitly reported zero; old data migrates to
  unknown, with no assumed per-call Ollama price.
- Provider usage tables show model rows followed by `ollama-search` and
  `ollama-fetch` under `ollama-cloud`. The legacy `ollama_cloud` tool-provider
  spelling is grouped into that same category. Provider request totals combine
  both types; token totals stay model-only.
- Tool calls are attached to the appropriate time interval. Tool-only intervals
  cover gaps and providers without model traffic, without inventing quota resets.
- A single chronological live feed interleaves model, search and fetch records.
  Tool rows show app, operation, status, duration and reported cost (or `—` when
  unknown). They cannot invoke model replay. SSE and polling refresh both views.
- Responsive feed/chart layout and keyboard-scrollable usage tables. Model-only
  statistics and charts are labeled explicitly.
- [Reporting API and setup guide](../reference/tool-tracking.md), including the
  contract for a future Trading Bot integration. `GET /api/tool-usage` retains
  source/provider/operation/period filters; model-window API fields stay compatible.

Trading Bot changes and automatic reporting were explicitly excluded. The
normal NEXUS service, its existing local fixes, database and provider credentials
were not changed. The isolated preview uses a temporary database with synthetic
model and tool records; its sample $0.01 charge is not a claimed Ollama price.

## Verification

- API/storage tests pass for authentication, disabled reporting, required and
  unknown fields, oversized/invalid input, contradictory outcomes, idempotency,
  migration, null/zero/reported costs, persistence, filters and account separation.
- Window tests cover provider aliases, model/tool grouping, tool-only providers,
  gaps, time-boundary ownership, limits and unchanged model token totals.
- Frontend tests cover tool labels, per-operation aggregation and a sorted mixed
  feed with namespaced IDs and preserved null/zero costs.
- Full `go test -race ./...` and `go vet ./...` pass. The unchanged
  `TestUsageAPI_Totals` has a UTC-midnight-sensitive fixture (reproduced on the
  original checkout earlier); the final full-suite run passed without exclusions.
- `npm run check`: zero errors, two existing Playground/inspector accessibility
  warnings. `npm test` and `npm run build` pass; embedded assets are regenerated.
- Browser checks verify provider/model/tool rows, correct counts, mixed live feed,
  status/latency, known versus unknown costs and the mobile layout at 375px.
- Dependency versions were not upgraded. npm's existing 18 advisories remain.

## Proposed PR

Title: **Track search and fetch calls in provider usage and the live feed**

Searches and fetches performed outside NEXUS currently have no usage-reporting
path. Add an opt-in, authenticated metadata API and persistent, idempotent tool
records. Group them with their provider's model usage and interleave
`ollama-search` / `ollama-fetch` in the live feed. Preserve model token accounting,
show unknown costs explicitly, handle historical/tool-only activity, and document
how applications can submit reports. Automatic Trading Bot reporting is outside
this PR.

Validation: full Go race suite and vet, API/storage/window tests, frontend logic
and type checks, production build and desktop/mobile browser verification.

No branch is pushed or PR created until the user approves.
