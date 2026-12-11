# Search and fetch tracking verification

Branch: `feat/search-fetch-tracking` (NEXUS only).

Applications previously had no way to report completed searches or page fetches
to NEXUS, so these operations were absent from the model-only dashboard. This
change adds an explicitly enabled reporting API and a separate tool activity
panel without changing model routing, token totals, or provider billing.

## Delivered

- `POST /v1/tool-events` on the proxy: bearer-token authentication, browser-origin
  rejection, a 4 KiB input limit, strict metadata validation, and idempotent
  `(source,event_id)` handling. Reporting is disabled until configured.
- Persistent SQLite tool events and per-app/provider/operation totals, separate
  from model requests and measured LLM usage events.
- `GET /api/tool-usage`: time, operation, provider and source filters; recent
  event limit independent of aggregate totals.
- Overview panel: successes/failures, average duration, breakdowns, recent calls,
  live SSE updates, refresh, loading/empty/error states, and mobile layout.
- [Reporting API and setup guide](../reference/tool-tracking.md), including the
  contract for a future Trading Bot integration. Queries, URLs, fetched content,
  credentials and arbitrary error text are not accepted as event fields.

Trading Bot changes and automatic reporting were explicitly excluded. The
running NEXUS installation, its local fixes, its database and its provider
credentials were not changed. The new feature was tested in an isolated
preview with a temporary database and synthetic reports.

## Verification

- New tests pass for authentication, opt-in configuration, privacy/unknown-field
  rejection, required fields, invalid/oversized bodies, contradictory outcomes,
  idempotency, persistence across reopen, filters, totals, model-accounting
  isolation, proxy routing and dashboard reads.
- Full `go test -race ./...` was run. It fails in existing
  `TestUsageAPI_Totals`: its one-hour/30-minute-old fixtures can fall before UTC
  midnight while the test expects both models in `period=today`. The same test
  fails on the original checkout at this time. No production behavior was
  changed to accommodate that unrelated test.
- `go test -race ./... -skip '^TestUsageAPI_Totals$'` passes all remaining tests.
- `go vet ./...` passes.
- `npm run check`: zero errors, two existing accessibility warnings in the
  Playground/inspector modal markup; none in the new component.
- `npm run build` passes; the embedded dashboard is regenerated.
- Browser: verified totals, failure and local-fetch display, operation and time
  filters, empty results, new event updates and metadata-only records. At 375px
  viewport width, the new panel fits without horizontal overflow. Restored the
  browser viewport after this check.
- Dependency installation used the existing lockfile. npm reports 18 existing
  advisories (13 moderate, five high); dependency versions were not upgraded.

## Proposed PR

Title: **Track search and fetch operations separately from model usage**

Applications that execute searches or fetch pages outside NEXUS currently lose
visibility of those operations in its dashboard. Add an opt-in, authenticated
metadata reporting API and a separate activity panel with per-app/provider
totals, outcomes, latency, filters and live updates. Reports are persistent and
idempotent, accept no query/page content, and do not inflate model token or cost
totals. Document the integration contract; automatic Trading Bot reporting is
outside this PR.

Validation: new API/storage tests, race tests excluding the reproduced existing
UTC-midnight fixture failure, Go vet, Svelte checks, production build and browser
verification at desktop/375px widths.

No PR is created or branch pushed until the user approves.
