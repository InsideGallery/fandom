# Architecture Inception Canvas — Ackordion Wiki (BLACK HORIZON 1908)

> Method: [arc42 Architecture Inception Canvas](https://canvas.arc42.org/architecture-inception-canvas).
> This canvas is the architectural baseline for the new project under `fandom/`. The executable task
> queue derived from it lives in [`../plan.md`](../plan.md) (format: [`../plan-format.md`](../plan-format.md)).
> Guiding principle throughout: **KISS — Keep It Simple and Smart** (smallest design that stays clear,
> fast, modular, testable, and extensible). KISS > DRY > abstraction.

---

## Goals

### 🟢 Business Case

A father and son are building a **public, collaborative encyclopedia for the fantasy world _Ackordion_
(Аккардион)**, published under the vault brand **BLACK HORIZON 1908**. It works like a fandom / SCP wiki:
any visitor can **register** and **propose** a new page or an edit; a **moderator reviews and publishes** it. The son
authors lore in **Obsidian** (markdown) and that ergonomic must be preserved. The existing static site in
`fandom/Костя/` (a hand-written client-side renderer over a pre-baked data blob) proves the concept and
fixes the visual identity, but cannot support accounts, moderation, uploads, or a live editorial workflow.

The goal is a small, self-hostable web application that turns that prototype into a living, moderated wiki
without forcing the son off Obsidian, reusing the family's existing Go infrastructure (`InsideGallery/core`,
`InsideGallery/backend-ig`) to keep build-and-run cost near zero for a single maintainer.

### 🟢 Functional Overview

**Public (user mode) — no login required:**
- Site navigation, page reading with rendered markdown.
- Pages with **widgets** (infobox / fact-grid, cover hero) and **internal cross-page links** (`[[wikilinks]]`).
- An **Obsidian-style relationship graph** (nodes = pages, edges = links, backlinks panel).
- Full-text / title search.

**Admin & contributor mode (same site):**
- **Roles based on scopes** (RBAC) — reader, contributor, moderator, admin, superadmin.
- **Register** (email + password) to become a **contributor** immediately — open self-registration; proposing and editing require a logged-in contributor account.
- **Propose** a new page or a modification to an existing page (markdown, with preview).
- **Upload images** (stored in MinIO) and reference them from pages.
- **Moderator review** of a proposal rendered as a **git-style unified diff**, then approve (publish a new
  revision) or reject.
- Full, append-only **revision history** per page.

**Authoring / migration:**
- One-time (and repeatable) **Obsidian vault import** seeding the wiki from `fandom/Костя/*.md`, including
  the existing `Аккардион` lore, link graph, and cover image.

### 🟢 Quality Goals

Top three architectural quality goals (arc42 §1), in priority order:

1. **Simplicity & maintainability (KISS).** One Go API binary, two backing services (MongoDB + MinIO), a
   small dependency surface. Reuse `core` (import) and `backend-ig` (copy-paste) instead of new abstractions.
   A single developer must be able to run, understand, and extend it. _Tested by:_ one-command build/test,
   service tree mirrors the proven `backend-ig` layout, no `manager/processor/util` layers.
2. **Editorial integrity & safety.** Nothing reaches the public without moderator approval; every published
   change is an immutable revision with an auditable diff; all proposed content is untrusted and sanitized.
   _Tested by:_ propose→review→publish is the only write path to `pages`; revisions are append-only;
   HTML is sanitized (bluemonday) before storage/serving.
3. **Read performance for public traffic.** The site is overwhelmingly read-heavy. Page reads, search, and
   graph queries must be fast and cacheable; media is served from object storage. _Tested by:_ indexed Mongo
   reads + rendered HTML stored on the immutable revision, media via CDN-able URLs, p95 page read < 100 ms server-side.

_Secondary quality:_ **Obsidian compatibility** — markdown stays portable (wikilinks, frontmatter), so the
son keeps editing in Obsidian and content round-trips.

### 🟢 Organizational Constraints

- **Single family maintainer + one author.** Low operational burden is mandatory; avoid components that need
  dedicated ops (no NATS/Stripe/MFA unless a concrete need appears). One binary, one concern.
- **Reuse the house infrastructure.** Import `github.com/InsideGallery/core`; **copy-paste** the small,
  framework-light packages from `backend-ig` (the README explicitly says copy-paste, not import — this keeps
  the heavy `inside.gallery` dependency graph, Stripe/NATS/NFC, out of this project).
- **Follow house engineering rules** from `core/AGENTS.md` & `backend-ig/AGENTS.md`: `gofumpt`,
  `golangci-lint`, `log/slog` only (no `fmt.Print*`), wrapped errors, table-driven tests, clean dependency
  direction (`handler → app → domain`, repositories implement domain ports), DTO/model separation, env-based
  config, graceful shutdown. Coverage target ≥ 80%.
- **Preserve the son's Obsidian workflow** and the existing visual identity from `fandom/Костя/`.

### 🟢 Technical Constraints

| Constraint | Source / Note |
|---|---|
| **Go 1.26.x** toolchain | `core` and `backend-ig` declare `go 1.26.3`; importing module must match. |
| **Fiber v3** (`gofiber/fiber/v3`) | Handler signature `func(c fiber.Ctx) error` (value receiver). Not v2. |
| **MongoDB** via `core/db/mongodb` | Wraps **mongo-driver v1** (`primitive.ObjectID`, `options.Find()`). |
| **MinIO / S3** via `backend-ig/pkg/objectstore` | `minio-go/v7`. No `Get`/presign; `URL()` is unsigned. |
| **React 19 + TypeScript + Vite** SPA | Org frontend standard (`backend-ig/frontend`): Vite, Biome, Playwright. |
| **Podman / Docker**, **Helm / k8s** | Deployment targets named in the README; `k8s/` exists at repo root. |
| **Not in `core` — must be added** | No auth flow, no markdown, no diff. Add `goldmark` (+ wikilink ext), `bluemonday` (sanitize), `go-diff/diffmatchpatch` (diff), `golang.org/x/crypto/bcrypt`. _Note:_ `golang-jwt/jwt/v5` is **already in `core`'s `go.mod`** (used by the copied `email_jwt.go`) — no new top-level dependency. |
| **Private modules** | `GOPRIVATE=github.com/InsideGallery,github.com/FrogoAI` may be required for `go get`. |
| **Cyrillic content** | Slugs/sorting need `golang.org/x/text/collate` (ru) and percent-encoded slugs. |

### 🟢 Business Context

System under construction = **Ackordion Wiki** (one Go API service + a React SPA, deployed as one unit).

```
                 ┌─────────────────────────────────────────────────────────┐
   Anonymous     │                                                         │
   Reader  ──────┤  read pages / search / graph (public, no auth)          │
                 │                                                         │
   Contributor ──┤  register / login → propose page or edit, upload image │        ┌───────────┐
   (registered)  │                                                         ├───────►│ MongoDB   │
                 │            ACKORDION WIKI  (black box)                  │        │ pages,    │
   Moderator ────┤  review proposals (git-style diff) → approve / reject  │        │ revisions,│
                 │                                                         │        │ proposals,│
   Admin /  ─────┤  manage users & roles (scopes)                         │        │ accounts  │
   Superadmin    │                                                         │        └───────────┘
                 │                                                         │        ┌───────────┐
   Son /  ───────┤  one-time vault import (Костя/*.md → pages + images)   ├───────►│ MinIO/S3  │
   Author        │                                                         │        │ images /  │
   (Obsidian)    │                                                         │        │ media     │
                 └───────────────────────┬─────────────────────────────────┘        └───────────┘
                                          │ (optional) SMTP for auth notifications
                                          ▼
                                    Mail server
```

- **Inbound:** HTTPS from the browser — the React SPA (static assets) and the JSON API (`/api/v1/*`).
- **Outbound / backing services:** MongoDB (content, revisions, proposals, accounts), MinIO/S3 (media),
  optional SMTP (auth/notification emails).
- **Operated within:** a Kubernetes cluster fronted by an Ingress; observability/probes on the monitor port.

---

## Architectural Hypotheses

Each is a deliberate, KISS-driven decision. Items marked **(confirmed)** were chosen by the product owner;
the rest are the architect's recommendation, open to revision before implementation. Every hypothesis lists
**Context · Decision · Justification · Trade-offs**.

### H1 — Standalone Go module that imports `core` and copy-pastes small `backend-ig` packages
- **Context.** `fandom/` is a top-level sibling of `core` and `backend-ig`. The README says reuse `core` and
  *copy-paste* packages from `backend-ig`. `backend-ig` (`inside.gallery`) carries Stripe/NATS/NFC/MFA weight
  irrelevant to a wiki.
- **Decision.** Create a new module `github.com/InsideGallery/fandom`. **Import** `core` directly. **Copy-paste**
  only the framework-light, dependency-free packages: `pkg/scope`, `pkg/middlewares` (claims, email_jwt,
  scope_auth, security, rate_limit), `pkg/objectstore`, `pkg/mongomigrate`, `pkg/validate`, and the role/account
  models — rewriting their import paths to the `fandom` module.
- **Justification.** Smallest dependency graph, no coupling to `inside.gallery`'s release cycle, yet full reuse
  of battle-tested RBAC, JWT, MinIO, and migration code. Matches the README literally.
- **Trade-offs.** Copy-paste duplicates code (drift risk if `backend-ig` fixes a bug). Mitigation: copy verbatim,
  keep a `PROVENANCE` note per copied package, and keep the copies thin.

### H2 — Single JSON API binary (Fiber v3) bootstrapped by `core/app.WebMain`; SPA served as embedded static
- **Context.** `core/app.WebMain(name, cfg, initRouter)` provides logging, metrics, probes, signals, and
  graceful shutdown for free. The SPA is a static bundle after `vite build`. House rule: one binary, one concern.
- **Decision.** One API binary. `cmd/wiki/main.go` is a thin shell calling `app.WebMain`; all wiring lives in
  `internal/app/runtime.go`. The API serves under `/api/v1/*`; the built SPA (`dist/`) is embedded via `go:embed`
  and served for all other routes with SPA fallback to `index.html`. One container.
- **Justification.** Single artifact, single deploy, no separate frontend server, no CORS in production. Reuses
  the proven `backend-ig` `cmd → runtime → handlers` shape.
- **Trade-offs.** Couples backend and frontend release cadence; binary grows by the SPA size. Acceptable for a
  small site. _Alternative considered:_ nginx serving SPA + reverse-proxying the API (as `backend-ig/frontend`
  does) — kept as a documented fallback if independent frontend deploys become necessary.
- **Gotcha to honor.** `app.WebMain` builds its own `fiber.App` **without** `core`'s 16 KB read buffer or JSON
  error handler. Set the JSON error handler and any needed app config inside `initRouter`, and handle
  large markdown/image uploads with raw Fiber handlers (avoid the neutral `Router` body-copy path).

### H3 — Content model: Mongo `pages` + append-only `page_revisions` + `proposals`; diff computed server-side **(confirmed)**
- **Context.** The son edits in Obsidian, but the public flow is propose→review→publish with a "git diff"
  review. The stack is Go + MongoDB + MinIO and the reusable repos are Mongo-based.
- **Decision.** MongoDB is the canonical store. `pages` holds the current published state; `page_revisions` is
  **append-only** (one document per published version); `proposals` holds pending/approved/rejected edits with
  a `base_revision`. Images go to MinIO. The "git diff" is a **server-computed unified diff** between the
  proposed markdown and the current revision — a presentation, not a git backend. The Obsidian vault is imported
  once as the seed (see H10); ongoing edits flow through the website.
  **Stub lifecycle:** an unresolved wikilink target is a real `pages` document with **no published revision yet**
  (a "stub"). A stub is the common day-one case (5 of 6 current links are stubs). Proposing and approving content
  *for* a stub simply publishes its first revision — the same propose→approve path, no special case. The graph
  marks pages with zero published revisions as "missing/stub".
  **Conflict policy:** approval is guarded by optimistic concurrency on `current_revision`. If a proposal's
  `base_revision` is no longer the page's current revision at approval time (a competing proposal published
  first), approval is **rejected as a conflict**; the moderator must re-open the proposal against the new base
  (re-diff / ask the author to rebase). This is the explicit answer to two proposals racing on the same base.
- **Justification.** Matches the named stack and reuses the append-only/optimistic-concurrency repository
  patterns already proven in `backend-ig` (`audit_log`, `atomicStatusTransition`). No git daemon to operate.
- **Trade-offs.** No native branch/merge; diffs are recomputed on demand (cheap, two-document fetch). Round-trip
  back to Obsidian is export-only, not bidirectional sync. _Alternatives considered & rejected:_ a real
  git-backed store (true diffs but a whole new backend + sync to operate) and files-in-MinIO-as-truth
  (complicates permissions and the review flow).

### H4 — Authorization: reuse `pkg/scope` + `pkg/middlewares`; reads public, writes gated by scope RBAC
- **Context.** "Roles based on scopes" is required. `backend-ig` already has a stdlib-only scope engine and the
  JWT + scope Fiber middleware.
- **Decision.** Public read endpoints need **no auth**. Write endpoints are gated by the three-stage chain
  `NewEmailAuthMiddleware → NewScopeAuthMiddleware → (ownership/capability)`. Scope strings use the form
  `method:ownership:path` with **carefully chosen, non-overlapping path prefixes** under `/api/v1/wiki/`.
  Roles seeded on startup: **reader** (implicit/public), **contributor** (`write:own:/api/v1/wiki/proposals`),
  **moderator** (`write:admin:/api/v1/wiki/moderation`, media upload, publish), **admin** (user/role
  management), **superadmin** (`*`).
- **Justification.** Maximum reuse, zero new authz logic, public reads keep the site fast and crawlable.
- **Trade-offs.** Scope path matching is **prefix-on-first-`*`, not glob** — prefixes must be designed so e.g.
  `/api/v1/wiki/proposals` cannot be widened accidentally. Read/write is the only method granularity
  (GET/HEAD/OPTIONS = read, everything else = write).

### H5 — Authentication: email + password, HS256 JWT (copy `email_jwt` + add bcrypt) **(confirmed)**
- **Context.** A small community wiki; no external identity provider desired.
- **Decision.** Self-hosted email+password. Copy `middlewares/email_jwt.go`, `claims.go`, `scope_auth.go`,
  `security.go`, `rate_limit.go`. Store `bcrypt` password hashes on `accounts`. Login resolves `role_id` →
  scopes (merge `ExtraScopes`) and mints a JWT via `IssueEmailJWT`; middleware authorizes from the token only.
  Open self-registration creates a **contributor**; moderators/admins are promoted by an admin. A **superadmin
  account is seeded** via migration.
- **Justification.** Self-contained, KISS, reuses the entire token + scope path. No OAuth app registration, no
  SMTP dependency for the core flow.
- **Trade-offs.** The app owns password security (bcrypt cost, reset flow, rate-limiting login). Scopes are
  snapshotted into the JWT at login (8 h TTL) with **no revocation list** — role changes take effect on
  re-login; mitigate with a short TTL + refresh if needed. Email features (verification, password reset,
  notifications) reuse the shared SMTP `email.Sender` (ACK-064, `internal/email`) which is **config-gated**
  (`WIKI_SMTP_HOST` unset = no-op, service boots without SMTP). See [ADR-0005](adr/0005-in-app-notifications-synchronous-email-no-job-queue.md)
  for why email is sent synchronously inline rather than via a job queue.

### H6 — Markdown pipeline: `goldmark` + wikilink extension + `bluemonday`; store raw markdown, serve sanitized HTML
- **Context.** Content is Obsidian markdown using `[[wikilinks]]`, headings, `obsidian://` links, and a
  `#### - Key: Value` infobox convention; `core` has no markdown renderer; proposed content is untrusted.
- **Decision.** A new `pkg/markdown` wraps `goldmark` + `goldmark-wikilink` (+ tables, frontmatter). It renders
  markdown → HTML, **sanitizes with bluemonday**, and extracts outbound links, headings, and the infobox.
  `page_revisions` store **raw markdown** (portable, editable, Obsidian-native) **and the sanitized rendered
  HTML produced at publish time** — reads serve a stored field directly, with **no separate cache and no
  invalidation logic** (simpler and faster than a cache for a corpus of dozens of pages; add a real cache only if
  profiling ever shows a need). Wikilinks resolve by slug then by title (matching the existing site), emitting
  `.wiki-link` vs `.missing-link`. The `#### - Key:` infobox is supported and the importer converts it to YAML
  frontmatter going forward. The initial **widget set is `{infobox / fact-grid, cover hero}`** (all the `Костя/`
  source evidences); the renderer reserves extension points for future widgets (callouts, embeds, tables).
- **Justification.** One canonical renderer for display, search index, and diff context; sanitization is
  mandatory because anyone can propose content; raw-markdown storage keeps Obsidian portability; storing rendered
  HTML on the immutable revision removes a whole class of cache-staleness bugs.
- **Trade-offs.** Rendered HTML is recomputed only when a new revision publishes (cheap, and the revision is
  immutable so the HTML can never go stale). "Obsidian-native" here means **portable markdown + wikilinks +
  frontmatter + one-time import — not bidirectional vault sync** (see H10). Obsidian features not yet used
  (callouts, embeds, tags) are deferred but the extension points are reserved.

### H7 — Relationship graph computed server-side, rendered by the SPA; design replicated 1:1 from `Костя/` **(frontend = SPA, confirmed)**
- **Context.** The site must show an Obsidian-style graph and widgets; the product owner chose a **React SPA**
  over server-side rendering. The visual identity is fully captured in `Костя/site.css` (tokens, 3-column
  layout, cover hero, fact-grid, network panel).
- **Decision.** The API exposes a **graph endpoint** (adjacency, inbound/outbound counts, backlinks, synthetic
  "missing" nodes) computed in a `domain/graph` service from stored outbound links. The **React 19 + TS + Vite**
  SPA renders pages, infobox, sidebar/search, and the graph, replicating the `Костя/` design tokens and
  3-column shell **1:1**. The graph reproduces the prototype's **static deterministic radial SVG layout**
  (`Костя/site.js`) — _not_ a force/physics layout; pan/zoom is an optional later enhancement, not part of the
  1:1 replication. The API returns server-rendered, sanitized HTML for page bodies plus raw markdown for editing.
- **Justification.** Server-side graph keeps the heavy link math in Go and the client thin; reusing the exact
  CSS preserves the son's identity; React matches the org standard (`backend-ig/frontend`).
- **Trade-offs.** SPA loses the no-JS/SEO that SSR would give — mitigate with prerender/meta tags and a sitemap
  later if SEO matters. Adds a JS build pipeline (standard in the org). **Honest YAGNI note:** the existing
  `Костя/` prototype already delivers the public read + Cyrillic search + radial graph + backlinks + the
  3-column identity in ~470 lines of dependency-free vanilla JS with **zero build step**. The SPA's incremental
  value therefore concentrates on the **authenticated propose/edit/moderate surface**, not the public read path.
  The static prototype renderer remains a documented fallback for the public read experience if the SPA build/ops
  cost is not worth it for a single maintainer; the API is designed to serve both (sanitized HTML + JSON).

### H8 — Media in MinIO via copied `pkg/objectstore` with a configurable public base URL
- **Context.** Images upload to MinIO. `pkg/objectstore` auto-creates the bucket and gives `Upload/Delete/URL`,
  but `URL()` is **unsigned** and uses the internal endpoint host, and there is **no `Get`**.
- **Decision.** Copy `pkg/objectstore`. Add a **configurable public base URL** (CDN/Ingress host) for building
  media links. Key scheme `media/{pageID}/{uuid}{ext}` (or `media/orphan/{uuid}{ext}` before attach). Reuse the
  `services/art/photos.go` upload handler pattern: a **MIME allowlist of `jpeg/png/webp`** (exactly what
  `photos.go` provides), a 10 MB cap, and reverse key parsing for delete. Store only the public URL, attached to
  the page/revision document — no standalone media domain/port (see H6's KISS note; there is no media business
  logic to keep storage-agnostic).
- **Justification.** Direct reuse of a proven uploader; public bucket keeps reads CDN-cacheable and the app off
  the media hot path; no pass-through layer.
- **Trade-offs.** Public bucket = public media (acceptable for a public wiki). If private media is ever needed,
  add a `GetObject`/presigned-URL wrapper (not currently implemented). **GIF/SVG are deliberately excluded:**
  `photos.go` does not support them, and **SVG is an active XSS vector** (can carry `<script>`) — adding it would
  require a dedicated SVG sanitizer (bluemonday SVG policy) or non-inline serving (`Content-Disposition:
  attachment` / separate origin). Do not add SVG casually given untrusted uploads (R1).

### H9 — Schema & seed via copied `pkg/mongomigrate` JSON migrations (forward-only)
- **Context.** Indexes and seed data (roles, superadmin) must be reproducible across environments; multiple
  replicas must not fight over index creation.
- **Decision.** Copy `pkg/mongomigrate` and a `cmd/migrate` CLI. JSON migrations create indexes (unique `slug`
  on `pages`, compound unique `{page_id, revision}` on `page_revisions`, `{status, updated_at}` on `proposals`,
  unique `email` on `accounts`, a text index for search) and seed predefined roles + a superadmin account
  (templates: `seed_rbac_roles.json`, `seed_superadmin_account.json`). Production runs `migrate --apply` before
  boot; startup ownership policy guards `EnsureIndexes`.
- **Justification.** Reuses an existing, tested engine; forward-only JSON keeps schema auditable and idempotent.
- **Trade-offs.** No down-migrations; only `create_index/update_one/update_many` ops (cannot drop indexes or
  create collections) — sufficient here; one-off scripts cover anything beyond.

### H10 — Repeatable Obsidian vault importer CLI seeds initial content
- **Context.** `Костя/Аккардион.md` (+ empty stubs and a cover image) is the starting corpus and defines the
  link graph and infobox.
- **Decision.** A `cmd/import` CLI walks a vault directory, creates `pages` + initial `page_revisions`, converts
  `#### - Key:` lines and/or YAML frontmatter into the infobox, extracts wikilinks, creates **stub pages** for
  unresolved targets (mirroring the existing "missing node" behavior), and uploads referenced images + the cover
  to MinIO. Idempotent (upsert by slug).
- **Justification.** Zero manual re-entry, preserves the son's existing work, and exercises the full
  page/revision/media path as a real fixture.
- **Trade-offs.** One-directional (vault → wiki). Re-import overwrites unpublished drift; run deliberately.

### H11 — Deployment: Helm chart, Mongo + MinIO as backing services, probes on the monitor port
- **Context.** Targets are Podman/Docker locally and Helm/k8s in production; `core` exposes
  `/healthz /readyz /livez /startupz` + `/metrics` on `APP_MONITOR_ADDR` (default `:8011`).
- **Decision.** Multi-stage container (build SPA → build Go → embed `dist`). A Helm chart under
  `fandom/deploy/helm` ships Deployment, Service, Ingress, ConfigMap/Secret (env), and probes wired to `:8011`.
  MongoDB and MinIO are values-configurable (external or subcharts). Local dev uses a Podman/Docker Compose with
  Mongo + MinIO.
- **Justification.** Standard, single-artifact deploy; observability comes free from `core/profiler`.
- **Trade-offs.** In-memory rate limiting is per-pod (not global) — fine at this scale; revisit with a shared
  store if it ever runs many replicas.

### H12 — Admin user/role management + scheduled backups as first-class operational concerns
- **Context.** The Functional Overview promises that an admin "manages users & roles", and the entire product
  value is the son's hand-authored lore in Mongo + MinIO. A seeded superadmin alone cannot promote a contributor
  to moderator through any UI/route, and nothing protects the data from loss.
- **Decision.** Add a **small admin user/role management API + minimal UI** (list users, change `role_id`, set
  `ExtraScopes`) gated by an `admin`/superadmin scope, backed by the account repository's `UpdateRole`/
  `SetExtraScopes`. Add **backups/DR**: a scheduled `mongodump` (CronJob) to object storage and **MinIO bucket
  versioning** on the media bucket. The one-directional importer (H10) is **not** a backup. Until the admin UI
  ships, interim promotion is done via the `migrate` CLI / a one-off `role-migration` command (as `backend-ig`
  does with `services/auth/cmd/role-migration`).
- **Justification.** Closes a stated functional requirement and the single highest-impact operational gap for a
  self-hosted single-maintainer service; both are small and reuse existing pieces.
- **Trade-offs.** Adds two tasks. Kept deliberately minimal (no org/team hierarchy, no audit beyond the existing
  decision records) — expand only when a real need appears.

---

## Assessment

### 🔴 Technical Challenges & Risks

| # | Risk / Challenge | Impact | Mitigation |
|---|---|---|---|
| R1 | **XSS via proposed content** — anyone can submit markdown. | High (security) | Mandatory `bluemonday` sanitization of rendered HTML before storage/serving; strict allowlist; render only on the server. |
| R2 | `app.WebMain` builds its own `fiber.App` **without** the 16 KB read buffer / JSON error handler. | Medium | Set JSON error handler in `initRouter`; use raw Fiber handlers for large markdown/image uploads; avoid the neutral `Router` body-copy path. |
| R3 | `objectstore.URL()` is **unsigned** and uses the internal endpoint host; no `Get`. | Medium | Add a configurable public base URL; keep the media bucket public; add a `GetObject`/presign wrapper only if private media is ever required. |
| R4 | **Scope path matching is prefix-on-first-`*`, not glob.** A loose prefix can silently widen access. | Medium (authz) | Design deliberate, non-overlapping prefixes under `/api/v1/wiki/`; unit-test `scope.CheckAccess` for every route group. |
| R5 | **JWT scopes are snapshotted at login** (8 h TTL), no revocation list. | Medium | Accept the staleness window; shorten TTL + add refresh if role changes must take effect immediately. |
| R6 | **mongo-driver v1**; `MongoClient.Find` returns `[]interface{}` of reflected **values** (drops unexported fields). | Medium | For typed reads prefer raw `Collection()` cursor decoding; keep models with exported fields + bson tags. |
| R7 | **Cyrillic** slugs and sorting. | Medium (UX) | `x/text/collate` (ru) for page-list ordering; percent-encode Cyrillic slugs in URLs (as the existing site does). |
| R8 | The copied **`SecurityHeaders`** middleware (from `backend-ig/pkg/middlewares`, _not_ `core`) defaults CSP to `default-src 'none'`, which is API-only. | Low | Relax CSP for the SPA/static asset routes on the **copied** middleware; keep strict CSP on the API. |
| R9 | **Heavy `core` dependency graph + private modules.** | Low | Set `GOPRIVATE=github.com/InsideGallery,github.com/FrogoAI`; pin Go 1.26.x in CI and dev images. |
| R10 | **Diff correctness** for markdown/Cyrillic (line vs word granularity). | Low | Use `go-diff/diffmatchpatch` with line-mode for review hunks; unit-test on Cyrillic fixtures. |
| R11 | **Data loss** of the hand-authored lore (Mongo + MinIO) — the product's entire value (Quality Goal 2). | **High** | Scheduled `mongodump` to object storage + MinIO bucket versioning (H12); test a restore. The importer is **not** a backup. |
| R12 | **Abuse of the intentionally open write surface** — registration + proposal spam from anonymous/new users. | Medium | Rate-limit registration **and** proposal submission (not just login); per-pod limiter is per-replica — add a shared store or a CAPTCHA/queue if abuse appears. |
| R13 | **Single-maintainer operational load.** | Low | Keep moving parts to Mongo + MinIO only; defer NATS/SSE/search-engine until a concrete need appears (YAGNI). |

### Open questions to resolve during implementation (non-blocking)

- Should public reads be **fully anonymous** or require a lightweight account? (Assumed: fully anonymous.)
- **SEO** importance — if high, add SPA prerendering/meta + sitemap (deferred under H7).
- Email features (verification, password reset) — require SMTP; deferred until needed (H5).
- Tag taxonomy & per-page "related pages" beyond raw backlinks — deferred (YAGNI) until content volume warrants.
