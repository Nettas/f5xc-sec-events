# Prompt 06: Signature ID Search & Tenant-Wide Search Continuation

## Context

This prompt continues work on the `feature/sig-id-search` branch. We've implemented:

1. **Client-side signature ID search** — A search input in the table header that filters events by signature ID (partial match, case-insensitive)

2. **Tenant-wide search via `all_ns_events` API** — An undocumented F5 XC endpoint that searches across all namespaces:
   - Endpoint: `POST /api/data/namespaces/system/app_security/all_ns_events`
   - Supports regex queries: `{waf_details.signatures.signature_id=~"200204138"}`
   - Accepts `limit` parameter
   - Returns pagination fields: `total_hits`, `scroll_id`, `last_sort_values`

3. **Summary view with drill-down** — When "Search all namespaces" is toggled:
   - Results are grouped by LB (`vh_name`) and namespace
   - Each group shows hit count, sorted by most hits
   - Click a group to expand and see individual events
   - Click an event to see the detail panel

4. **HTTP-LB column** — Added 11th column to the events table showing `vh_name` (with `ves-io-http-loadbalancer-` prefix stripped for display)

## Files Changed

### Backend
- `internal/api/models.go` — Added `Limit` to request, `TotalHits`/`ScrollID`/`LastSortValues` to response
- `internal/api/events.go` — New `FetchAllNSEvents()` method, extracted `unmarshalEventsResponse()` helper
- `internal/api/client_test.go` — 4 new tests for `FetchAllNSEvents`
- `web/handlers.go` — New `allEventsHandler` at `GET /api/all-events?window=N&sig=ID&limit=N`
- `web/server.go` — Registered `/api/all-events` route

### Frontend
- `web/static/index.html` — Scope toggle, HTTP-LB column, summary view container
- `web/static/app.js` — Scope state, `fetchAllNSEvents()`, summary view rendering, HTTP-LB cell
- `web/static/style.css` — Scope toggle and summary view styles

### Docs
- `docs/api-reference.md` — Documented `all_ns_events` endpoint, query syntax, response shape

## Current State

- All tests pass (`go test ./...`)
- Server runs: `./bin/f5xc-sec --serve --port 8080`
- Branch: `feature/sig-id-search` (pushed to origin)

## Potential Next Steps

1. **Pagination support** — The `all_ns_events` API returns `scroll_id` and `last_sort_values` for pagination. Currently we fetch up to `limit` events (default 500) with no "load more" capability.

2. **Server-side sig search for single-namespace mode** — Currently sig search is client-side for single-namespace and server-side for all-namespace. Could unify by using the query syntax on the regular `/events` endpoint if it supports it.

3. **Export CSV for tenant-wide results** — The export button currently only works in single-namespace mode.

4. **Namespace column in summary table** — When drilling into a group, the nested table doesn't show namespace (it's in the group header). Could add it for clarity.

5. **Persist scope toggle in sessionStorage** — Like other settings.

6. **Search by signature name** — Extend the search to match on `waf_details.signatures.name` in addition to `signature_id`.

7. **Filter summary by namespace** — Add a dropdown to filter the grouped results to a specific namespace.

## How to Resume

```bash
# Switch to the branch
git checkout feature/sig-id-search

# Build and run
go build -o bin/f5xc-sec ./cmd/f5xc-sec
./bin/f5xc-sec --serve --port 8080

# Run tests
go test ./...
```

## Key API Details

### all_ns_events Request
```json
{
  "namespace": "system",
  "start_time": "2026-12-09T20:00:00Z",
  "end_time": "2026-12-10T20:00:00Z",
  "query": "{waf_details.signatures.signature_id=~\"200204138\"}",
  "limit": 500
}
```

### Query Syntax
- `=` — exact match
- `=~` — regex match
- Dot-paths for nested fields: `waf_details.signatures.signature_id`

### Response
```json
{
  "events": ["...", "..."],
  "total_hits": "42",
  "scroll_id": "",
  "last_sort_values": null
}
```

Events are double-encoded JSON strings (same as regular `/events` endpoint).
