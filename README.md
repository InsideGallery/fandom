# Ackordion Wiki — BLACK HORIZON 1908

A small, self-hostable, **moderated collaborative encyclopedia** for the fantasy world *Ackordion* (Аккардион),
published under the vault brand **BLACK HORIZON 1908**. It works like a Fandom / SCP wiki: anyone can **register and
propose** a new page or an edit, and a **moderator reviews the change as a git-style diff** and publishes it. Lore is
authored in **Obsidian** (markdown with `[[wikilinks]]`), imported once, and then edited through the site.

It is a single Go API binary (Fiber v3) that embeds a React SPA, backed by MongoDB (content, revisions, proposals,
accounts) and MinIO/S3 (media). It reuses the family's house infrastructure — `InsideGallery/core` (imported) and a few
copy-pasted `InsideGallery/backend-ig` packages — to keep build-and-run cost near zero for a single maintainer.

> **Design direction (in progress).** The backend and SPA are built; the UI is being reskinned from the original
> Obsidian-style 3-column shell to a **classic Fandom / MediaWiki layout** (top nav bar, left wiki navigation, a
> width-filling article with a right-rail infobox, page tabs, table of contents, categories), while preserving the
> `Костя/` visual identity (green/crimson/gold tokens, Georgia serif). Alongside it we are porting proven wiki
> algorithms from [periwiki](https://github.com/danielledeleo/periwiki) — table of contents, categories, redirects,
> revision history, and HTTP caching — and adding two things periwiki/MediaWiki do not have out of the box: a
> **whole-site, force-directed graph map** ("Карта мира", Obsidian-style) and **Wikipedia-style multi-language** content
> (English-base UI, switchable to Ukrainian/Russian; each translation is its own page in a translation group, with no
> silent fallback). The full, ordered work queue is in [`plan.md`](plan.md); the domain glossary is in
> [`CONTEXT.md`](CONTEXT.md) and the load-bearing decisions are recorded as ADRs in [`docs/adr/`](docs/adr/).

## Features

**Public (no login required)**

- Page reading with sanitized, rendered markdown; `[[wikilinks]]` resolve to pages (`.wiki-link`) or to "missing" stubs.
- Widgets: an **infobox / fact-grid** and a cover hero; a **"Связанные страницы" relevant-links table** (ranked by mutual → inbound → outbound, capped at 24, computed at read time from the graph — never baked into the immutable revision); and an in-page **table of contents**.
- An **Obsidian-style relationship graph** (nodes = pages, edges = links) with a backlinks / "what links here" panel; a
  **whole-site graph map** ("Карта мира", `/map`) — a force-directed, pan/zoom view of every page, colour-coded by
  category, reached from the left nav rail or via the static preview block on the main page.
- Full-text / title search, Russian-collated page lists.
- **Atom feed** at `GET /feed.atom` (filter by language with `?lang=ru|en|uk`): an Atom 1.0 stream of the most recent published revisions, suitable for feed readers and off-site change monitoring.
- **UI language switcher** in the global top bar: readers can switch the wiki chrome between English, Ukrainian, and
  Russian without changing the content language they are reading (ADR-0003 — UI locale and content locale are
  independent). The selection persists in `localStorage` and syncs `<html lang>` for accessibility. Supported locales
  are driven by the i18n registry (`frontend/src/i18n/index.ts`) — adding a fourth locale requires one registry entry.
- *(in progress)* **Categories** (the way countries / characters / cities / history are organized — no rigid page types),
  **redirects/aliases**, a **main page that is itself a normal editable wiki page**, and **multi-language** content
  (English-base UI switchable to Ukrainian/Russian; `/{lang}/pages/{slug}` URLs; missing translations invite a proposal,
  never a silent fallback).

**Contributor & moderator (same site, RBAC by scopes)**

- Register / log in (email + password, JWT). Open registration creates a **contributor**.
- **Create a new page** via the **"Создать страницу"** button in the top bar (visible to logged-in users only), or by clicking a red `[[wikilink]]` pointing to a missing page — both open the proposal editor prefilled with slug and title.
- **Propose** a new page or an edit (markdown + live preview); **upload images** (MinIO).
- **Moderator** reviews a proposal as a **unified diff**, then approves (publishes an immutable revision) or rejects.
- **Admin** manages users and roles. Roles: `reader` · `contributor` · `moderator` · `admin` · `superadmin`.
- Append-only **revision history** per page; *(in progress)* a History tab to browse and compare revisions.

**Authoring / migration**

- One-time, repeatable **Obsidian vault import** seeds the wiki from markdown (`cmd/import`), preserving the link graph,
  infobox, and cover image.

## Tech stack

- **Go 1.26.x**, **Fiber v3** — one API binary, bootstrapped by `core` `app.WebMain`.
- **MongoDB** via `core/db/mongodb` (mongo-driver v1) — pages, append-only revisions, proposals, accounts.
- **MinIO / S3** via the copied `objectstore` package — media (public, CDN-cacheable URLs).
- **React 19 + TypeScript + Vite** SPA (Biome, Vitest, Playwright), embedded into the Go binary via `go:embed`.
- **Markdown:** `goldmark` (+ wikilink, tables, frontmatter) → **`bluemonday` sanitization** (all proposed content is untrusted).
- **Podman / Docker** for local dev, **Helm / Kubernetes** for production.
- **Reuse:** import `github.com/InsideGallery/core`; copy-paste the framework-light `backend-ig` packages (recorded in
  [`pkg/PROVENANCE.md`](pkg/PROVENANCE.md)) — RBAC scopes, JWT middleware, MinIO, migrations, validation.

## Architecture

One binary, one concern. `cmd/wiki/main.go` is a thin shell calling `app.WebMain`; all wiring is in
`internal/app/runtime.go`. The API serves under `/api/v1/*`; the built SPA (`frontend/dist`) is embedded and served for
all other routes with SPA fallback. Content flows **propose → moderator review → approve**, the only write path to
published pages; revisions are append-only and store sanitized HTML produced at publish time. The relationship graph and
backlinks are computed server-side from each page's stored outbound links.

The architectural baseline (goals, quality goals, the H1–H12 hypotheses and R1–R13 risks) is the Architecture Inception
Canvas in [`docs/aic.md`](docs/aic.md). The conventions every change must honor are in [`AGENTS.md`](AGENTS.md).

```
Browser ── HTTPS ──► Ackordion Wiki (Go API + embedded React SPA)
                         │
                         ├─► MongoDB   (pages, page_revisions, proposals, accounts)
                         ├─► MinIO/S3  (images / media)
                         └─► SMTP      (optional; auth/notification email)
```

## Quick start

From `fandom/`, bring up the local Podman/Docker Compose stack (MongoDB + MinIO + migrations + the wiki):

```bash
cp .env.example .env      # then set the secrets — do not ship the defaults
make podman-up
```

`make podman-up` builds the wiki image, starts MongoDB and MinIO, applies Mongo migrations, then waits until
`http://localhost:8011/healthz` is green. Open the wiki at `http://localhost:8080`. Use `make podman-logs` to follow
first-run logs and `make podman-down` to stop the stack.

Before first boot, replace the `WIKI_JWT_SECRET` placeholder with a strong random value and set
`WIKI_BOOTSTRAP_ADMIN_EMAIL` / `WIKI_BOOTSTRAP_ADMIN_PASSWORD` to provision the initial superadmin. The service rejects
empty or `change-me*` JWT secrets at startup; the bootstrap account is only created or updated when both bootstrap env
values are set.

Swagger/OpenAPI generation is intentionally deferred while the React SPA is the only API consumer — add it only when a
third-party API consumer becomes a real requirement.

## Configuration

All configuration is via environment variables (see [`.env.example`](.env.example)); `internal/config.go` reads the
`WIKI_` prefix, plus `APP_` (core web server), `MONGO_`, and `S3_`. Key variables:

| Variable | Purpose |
|----------|---------|
| `WIKI_JWT_SECRET` | JWT signing secret — keep it secret; empty and `change-me*` placeholders are rejected at startup. |
| `WIKI_SITE_TITLE` | Site identity / brand. |
| `WIKI_PUBLIC_BASE_URL` | Canonical public origin (for media links). |
| `MONGO_*`, `S3_*` | MongoDB connection; MinIO endpoint, bucket (`wiki-media`), credentials. |
| `WIKI_BOOTSTRAP_ADMIN_EMAIL` / `_PASSWORD` | First-boot superadmin provisioning when both values are set. |
| `WIKI_MAIN_PAGE_SLUG` † | Slug of the editable main page. |
| `WIKI_CORS_ORIGINS`, `WIKI_JWT_ISSUER`, `WIKI_JWT_TTL` † | Per-deployment CORS allowlist and JWT identity/lifetime. |

† Introduced by in-progress config tasks in [`plan.md`](plan.md) (Phase 13). The goal is that no secrets are committed
and no usable secret defaults ship; `.env` is gitignored.

## Repository layout

| Path | What |
|------|------|
| `cmd/wiki/` · `cmd/migrate/` · `cmd/import/` | Service entry point; migration runner; Obsidian vault importer. |
| `internal/app/runtime.go` | Mongo connect, index ensure, service + handler wiring, probes, JSON error handler. |
| `internal/handlers/` | Fiber handlers, route groups, middleware, DTOs, embedded SPA. |
| `internal/domain/{account,page,proposal,graph}/` | Storage-agnostic domain logic + ports. |
| `internal/repository/` | Mongo implementations. |
| `pkg/markdown/` · `pkg/diff/` | Render+sanitize pipeline; moderator diff. |
| `pkg/{scope,middlewares,objectstore,mongomigrate,validate,storage/models}/` | Copied `backend-ig` packages ([`PROVENANCE.md`](pkg/PROVENANCE.md)). |
| `migrations/mongodb/` | Forward-only JSON migrations (indexes + seed). Includes an English main page (`slug: main-page`, `language: en`) and a Russian main page (`slug: glavnaya`, `language: ru`), both linked by the `main-page` translation group. |
| `frontend/` | React 19 + Vite SPA. |
| `deploy/helm/` · `compose.yaml` | Kubernetes chart; local Compose. |

## Deployment

Releases are shipped by pushing a semver tag — no branch merge, no manual workflow dispatch:

```bash
git tag v1.2.3
git push origin v1.2.3
```

`.github/workflows/deploy.yml` then builds the `Containerfile` and pushes a version-pinned image to GHCR (`ghcr.io/insidegallery/fandom-wiki:v1.2.3`). There is no `latest` tag. The image is deployed to Kubernetes via Helm (`deploy/helm/`).

Two repository secrets are required: `GIT_TOKEN` (private Go module auth + fallback GHCR login) and `DEPLOY_GHCR_TOKEN` (preferred GHCR push token). Full setup, rollback, and Helm upgrade instructions are in [`docs/runbook-deploy.md`](docs/runbook-deploy.md).

## Development

Backend (from `fandom/`): `go build ./...`, `go test ./...`, `go test -race -count=1 ./...`, `golangci-lint run ./...`.
Frontend (from `fandom/frontend/`): `npm run build`, `npm run lint`, `npm run test`, `npx playwright test`.

This project is built task-by-task by AI agents: `agent.sh` executes the first eligible `### TODO` block in
[`plan.md`](plan.md) (format defined in [`plan-format.md`](plan-format.md)). One task is completed end-to-end at a time,
following the conventions in [`AGENTS.md`](AGENTS.md).

## Contributing

Anyone can contribute content. The editorial workflow:

1. **Register** at `/register` (email + password) — open registration grants a **contributor** account immediately.
2. **Propose** a new page or an edit to an existing page via the site's proposal editor.
3. A **moderator** reviews the proposal as a git-style unified diff, then **approves** (publishing an immutable revision) or **rejects** it.

Role ladder:

| Role | Access |
|------|--------|
| `reader` | Browse, search, graph — fully public, no login required. |
| `contributor` | Submit proposals, upload images. Granted automatically on open registration. |
| `moderator` | Review proposals (unified diff), approve (publish), reject. |
| `admin` | Manage users and roles. |
| `superadmin` | Full access. Provisioned via `WIKI_BOOTSTRAP_ADMIN_*` env at first boot. |

Moderators are managed via the **User management** screen (`/admin/users`), accessible only to the `superadmin` account. The view lists all accounts with a **Moderators / All** filter and a per-row promote/demote button. To reach it, log in as the bootstrap superadmin (see `WIKI_BOOTSTRAP_ADMIN_EMAIL`) — the nav entry appears automatically for superadmin accounts. The underlying API endpoints (`GET /api/v1/wiki/admin/users`, `PATCH /admin/users/:id/role`, `PATCH /admin/users/:id/scopes`) are also superadmin-only; see ACK-050 for bootstrap provisioning.

## Infobox frontmatter reference

Page infoboxes are built from YAML frontmatter. Layout templates (repo-embedded Go `text/template` files under
`pkg/markdown/templates/`) are selected at publish time and generate fact-grid lines for the type-specific fields;
unknown fields always fall through to the standard key/value list (ADR-0004: presentation, not validation).

**Template selection order:**

1. `infobox: <name>` key in frontmatter — use that template directly (e.g. `infobox: infobox_character`).
2. Primary category (first entry in `categories:`) — auto-selected via the built-in mapping below.
3. If the named template is not found in the registry, `infobox_default` is tried as a fallback.

**Category → template defaults:**

| Category | Template | Recognised fields |
|----------|----------|-------------------|
| `Персонажи` | `infobox_character` | `name` · `role` · `allegiance` · `status` · `home` · `era` · `species` · `gender` |
| `Страны` | `infobox_country` | `ruler` · `capital` · `government` · `founded` · `population` · `allegiance` · `status` |
| `Города` | `infobox_city` | `country` · `ruler` · `region` · `founded` · `population` · `status` |
| *(any other)* | *(none — standard extraction)* | all non-reserved frontmatter keys |

**Example — character page (no explicit `infobox:` key needed):**

```yaml
---
categories: [Персонажи]
role: Воин
allegiance: Тёмный Орден
status: alive
home: Аккардион
---
```

The `Персонажи` category auto-selects `infobox_character`, which emits fact-grid lines for the recognised fields in
semantic order. Fields not in the template's list (e.g. custom keys) are shown by the standard frontmatter extraction.

## Notice banners frontmatter reference

Pages can opt in to maintenance banners via the `notices:` frontmatter key. Banners are prepended below the infobox
(if any) and rendered as styled blockquote callouts. Unknown notice names are silently ignored.

**Allowed values** (`notices:` is a YAML list; any combination is valid):

| Key | Meaning | Template |
|-----|---------|----------|
| `stub` | Article is incomplete — needs expansion | `pkg/markdown/templates/notice_stub.tmpl` |
| `needs-citation` | Claims lack citations | `pkg/markdown/templates/notice_needs_citation.tmpl` |
| `spoiler` | Article contains spoilers | `pkg/markdown/templates/notice_spoiler.tmpl` |

**Example:**

```yaml
---
categories: [Персонажи]
notices: [stub, needs-citation]
---
```

**i18n note:** The notice text strings ("Заготовка.", "Требуются источники.", "Спойлер.") are currently embedded in
the server-side template files (`pkg/markdown/templates/`). They are a future i18n surface — when client-side
rendering of notices is introduced, they should move to the locale dictionaries under `frontend/src/i18n/`.

## Documentation map

- Product overview: this `README.md`.
- Domain glossary (ubiquitous language): [`CONTEXT.md`](CONTEXT.md).
- Architecture baseline: [`docs/aic.md`](docs/aic.md); architecture decision records: [`docs/adr/`](docs/adr/).
- Agent conventions & engineering rules: [`AGENTS.md`](AGENTS.md), plus house standards
  [`../core/AGENTS.md`](../core/AGENTS.md) and [`../backend-ig/AGENTS.md`](../backend-ig/AGENTS.md).
- Executable task queue: [`plan.md`](plan.md); task format: [`plan-format.md`](plan-format.md).
- Operations: [`docs/runbook-deploy.md`](docs/runbook-deploy.md) (release-by-tag procedure + required secrets), [`docs/runbook-backup-restore.md`](docs/runbook-backup-restore.md), [`docs/runbook-secrets.md`](docs/runbook-secrets.md).
