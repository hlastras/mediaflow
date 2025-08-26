# MediaFlow – AGENTS.md

This document orients LLM agents and contributors to the project’s intent, tech, structure, and working conventions.

## Purpose
- Build a small, server-rendered media tool:
  - Step 1: Ingest media via URL or local upload
  - Step 2: Trim/cut ranges
  - Step 3: Export/download in chosen format
  - Future: Subtitles (hidden in UI for now)
- Backend in Go with SSR and HTMX for progressive enhancement. Avoid complex SPA/CSR.

## Tech and approach
- Go (net/http) server, minimal dependencies.
- SSR with Go `html/template`.
- HTMX for partial swaps, URL push, and lightweight interactivity.
- Static assets only (no bundler): `web/static/css`, `web/static/js`.
- No backend functionality implemented yet; only UI/flow scaffolding.

## Project layout
- `cmd/mediaflow/` – entrypoint (`main.go`), starts HTTP server on `ADDR` (default `:8080`).
- `internal/httpserver/` – router and handlers, template loading.
  - `server.go` builds per-page templates using `template.Clone()` from a common `base` and `partials`.
- `web/templates/`
  - `base.html` – global layout; defines a `{{ block "content" . }}`.
  - `partials/` – `header.html`, `sidebar.html`, `footer.html`.
  - `pages/` – `home.html`, `trim.html`.
    - Each page defines two blocks: its page entry (e.g. `{{ define "home" }}` which includes `base`) and the `{{ define "content" }}` block for body content.
- `web/static/`
  - `css/theme.css` – design tokens and gradients (dark/light roles).
  - `css/app.css` – layout and components.
  - `js/app.js` – tiny behavior: theme toggle, sidebar burger, URL/Upload toggle, HTMX afterSwap init.
- Legacy files kept for reference until removal:
  - `index.html`, `styles/theme.css` (do not edit; superseded by `web/`).

## Running locally
- Dev run:
```bash
cd /Users/hector.arranz/github/mediaflow
go run ./cmd/mediaflow
# http://localhost:8080
```
- Build:
```bash
go build ./cmd/mediaflow
```
- Config:
  - `ADDR=":8080"` (default). Set `ADDR` to change listen address.

## Current routes (UI only)
- `GET /` – Home (Step 1) with URL/Upload toggle.
- `GET /trim` – Trim screen (Step 2).
- `GET /static/*` – Static assets.

## HTMX patterns in use
- Navigation:
  - `hx-get="/trim" hx-target="main" hx-push-url="true"` from Home to Trim.
- Lifecycle:
  - JS reinitializes UI after HTMX swaps via `htmx:afterSwap` on `document.body`.
- State/UI:
  - URL/Upload toggle is plain JS; no server round trip.

## Conventions
- Go handlers:
  - Render via per-page template instances (`home`, `trim`) built from a shared base.
  - Log and return 500 on template errors; avoid panics in production code.
- Templates:
  - Use `base.html` + `{{ block "content" . }}`. Do not use dynamic `{{ template .Page }}` (prone to errors).
  - Keep partials small and reusable.
- CSS:
  - Prefer tokens from `theme.css`. Put component/layout rules in `app.css`.
- JS:
  - Keep it minimal. Prefer event delegation and HTMX where possible.
  - Guard DOM refs (e.g., theme icon) to avoid hard failures.

## Near-term backend goals (not implemented yet)
- Endpoints sketch (final names may change):
  - `POST /api/formats` – Given a URL, return available formats (yt-dlp or similar integration).
  - `POST /api/upload` – Upload local media (multipart) → staged storage.
  - `POST /api/trim` – Given start/end, process media cut.
  - `GET /download/:id` – Stream a processed file.
- Server responses should include HTML partials suitable for HTMX swaps (plus JSON where appropriate).

## Feature flags / hidden UI
- Subtitles features are present in markup but hidden with `.is-hidden`. Keep DOM hooks intact for future enablement.

## Dev tips for agents
- Adding a new page:
  1) Create `web/templates/pages/<name>.html` with `{{ define "<name>" }}{{ template "base" . }}{{ end }}` and a matching `{{ define "content" }}` block.
  2) In `internal/httpserver/server.go`, `Clone()` the base template in `mustBuildTemplates` and parse the new page file.
  3) Add a route and a handler that executes `<name>` with `ExecuteTemplate(w, "base", data)`.
- Modifying Home/Trim content: edit only the `content` blocks; avoid changing `base.html` unless layout-wide.
- Avoid introducing global state on the client; prefer HTMX requests and SSR partials.

## Gotchas
- Template name mismatches cause panics at startup. Use the `Clone()` per-page pattern included here.
- If theme toggle breaks early, ensure `themeIcon` exists before setting SVG content.
- HTMX swaps replace `main`; use event delegation and re-init code on `htmx:afterSwap`.
- Static assets are served under `/static/`; do not assume root-relative paths outside that.

## Testing and linting (baseline)
- No tests yet. Before adding features, consider:
  - `go fmt ./... && go vet ./...` on CI and locally.
  - Unit tests for handlers and template execution where feasible.

## PR guidelines
- Title: `[mediaflow] <Title>`
- Always run:
```bash
go fmt ./...
go vet ./...
go build ./cmd/mediaflow
```
- Keep edits scoped and readable. Prefer small, composable templates.

## Roadmap snapshot
- Implement backend endpoints and integrate HTMX requests end-to-end.
- Enable subtitles UI when backend is available.
- Optional: introduce live reload for dev (e.g., Air) if needed.
