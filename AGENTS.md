# Ackordion Wiki — Agent Guide

Execution contract for AI coding agents (Claude Code, Codex, Cursor, Copilot) working in `fandom/`. This is a
self-hosted, moderated **fandom/SCP-style wiki** for the fantasy world *Ackordion* (brand **BLACK HORIZON 1908**),
built on the InsideGallery house stack. If docs and code conflict, **do not guess** — mark the task `BLOCKED` and ask.

## 1) Canonical documentation map

Read in this order before changing code:

1. [`README.md`](README.md) — product overview, features, quick start.
2. [`CONTEXT.md`](CONTEXT.md) — domain glossary / ubiquitous language. The canonical meaning of Page, Revision, Proposal, Category, Translation group, Node/Edge, the roles, etc. Use these words exactly.
3. [`docs/aic.md`](docs/aic.md) — Architecture Inception Canvas: goals, quality goals, the H1–H12 hypotheses, R1–R13 risks. The architectural source of truth.
4. [`docs/adr/`](docs/adr/) — Architecture Decision Records. Hard-to-reverse choices and *why*: `0001` entity model (categories+infobox, no typed entities/namespaces), `0002` whole-site graph map (d3-force on Canvas), `0003` language URLs + English-base UI. Read the relevant ADR before touching that area.
5. [`plan.md`](plan.md) — the executable task queue (active backlog, ordered).
6. [`plan-format.md`](plan-format.md) — the task-block format `agent.sh` consumes.
7. House standards: [`../core/AGENTS.md`](../core/AGENTS.md) and [`../backend-ig/AGENTS.md`](../backend-ig/AGENTS.md).

## 2) Project snapshot

- **Module:** `github.com/InsideGallery/fandom` · **Go:** 1.26.x · **Architecture:** MDCA (Modular Domain-Centric Architecture) — clean dependency direction (`handler → app → domain`, repositories implement domain ports), one bounded context per `internal/domain/*` package, KISS-first. Single binary, **no NATS / no microservices** (a read-heavy moderated wiki has no async workload that needs them).
- **Stack:** Fiber v3 (`gofiber/fiber/v3`) · MongoDB (`InsideGallery/core/db/mongodb`, mongo-driver **v1**) · MinIO/S3 (`minio-go/v7`) · React 19 + TypeScript + Vite SPA · Podman/Docker · Helm/k8s.
- **Reuse:** **import** `github.com/InsideGallery/core`; **copy-paste** the framework-light `backend-ig` packages (`pkg/scope`, `pkg/middlewares`, `pkg/objectstore`, `pkg/mongomigrate`, `pkg/validate`, the role model) — recorded in [`pkg/PROVENANCE.md`](pkg/PROVENANCE.md). Do **not** import the heavy `inside.gallery` module (Stripe/NATS/NFC).
- **One binary, one concern:** `cmd/wiki/main.go` is a thin shell calling `core` `app.WebMain`; all wiring lives in `internal/app/runtime.go`. The built SPA (`frontend/dist`) is embedded via `go:embed` and served with SPA fallback (`internal/handlers/spa.go`). Auxiliary CLIs: `cmd/migrate` (schema/seed), `cmd/import` (Obsidian vault → wiki).

### Repository layout

| Path | Responsibility |
|------|----------------|
| `cmd/wiki/` | Entry point (thin; calls `app.WebMain`). |
| `cmd/migrate/`, `cmd/import/` | Migration runner CLI; Obsidian vault importer CLI. |
| `internal/app/runtime.go` | `RunInstance`: Mongo connect, index ensure, service construction, handler wiring, probes, JSON error handler. |
| `internal/config.go` | Env config (`WIKI_` prefix; plus `APP_`/`MONGO_`/`S3_`). |
| `internal/handlers/` | Fiber HTTP handlers, route groups, middleware, DTOs at the boundary, embedded SPA. |
| `internal/domain/{account,page,proposal,graph}/` | Storage- and framework-agnostic domain logic + ports. |
| `internal/repository/` | Mongo implementations of domain ports. |
| `internal/dto/` | Request/response DTOs (`json` tags only). |
| `pkg/markdown/` | `goldmark` + wikilinks + frontmatter + `bluemonday` sanitize; extracts html/links/headings/infobox. |
| `pkg/diff/` | Unified diff for moderator review. |
| `pkg/{scope,middlewares,objectstore,mongomigrate,validate,storage/models}/` | Copied `backend-ig` packages (see `PROVENANCE.md`). |
| `migrations/mongodb/` | Forward-only JSON migrations (indexes + seed). |
| `frontend/` | React 19 + Vite SPA (Biome, Vitest, Playwright). |
| `deploy/helm/` | Helm chart. `compose.yaml` for local Podman/Docker. |

## 3) Execution contract (how tasks run)

- The backlog is [`plan.md`](plan.md); the block format is [`plan-format.md`](plan-format.md). `agent.sh` finds the **first eligible** block (heading `### TODO `, `Backward compatibility: Yes`, `Status: TODO`), flips it to `TAKEN`, runs one task, and expects `Status: DONE`. On failure it reverts to `TODO`.
- **Do exactly one task block end-to-end**, then stop. Do not start the next.
- Each block's `WHERE` lists the exact files to touch and `References` the source docs — honor both.
- Keep changes unstaged for human review; **do not auto-commit**.
- Update only the executed block's `- Status:` line. Do not edit runner rules in `plan.md` (they live in `plan-format.md`).

## 4) Engineering principles (house standard)

- **KISS > DRY > abstraction.** Smallest design that stays clear, fast, modular, testable. No `manager/processor/util` layers.
- **Clean dependency direction:** `handler → app → domain`; domain never imports Fiber/Mongo/SDKs. Ports defined at the consumer (Go implicit interface satisfaction). This invariant is enforced by `depguard` in `.golangci.yml`.
- **DTO/model separation:** DTOs in `internal/dto` / handler structs (`json` only); persistence models carry `json` + `bson`; handlers exchange DTOs, not models.
- **Command-Query Separation**, small functions (5–20 lines, ≤3 args → options struct), early returns.
- **Errors:** always checked and wrapped (`fmt.Errorf("context: %w", err)`); sentinel errors at package boundaries; `errors.Is`/`As`. Lowercase, unpunctuated messages.
- **Logging:** `log/slog` only. **No `fmt.Print*` / `log.Print*`** in production code.
- **Naming:** MixedCaps, acronyms all-caps (`HTTPClient`, `pageID`), no `Get` prefix on getters, no magic numbers (named consts).
- **Formatting/linting:** `gofumpt` + `golangci-lint`; line length ≤120; import order std → blank → dot → third-party → `github.com/InsideGallery/...`.

## 5) Project-specific invariants (read before touching the backend)

These are the conventions the live codebase enforces. Violating them produces silent bugs.

1. **JSON error-handler gotcha.** `internal/app/runtime.go` `registerJSONErrorHandler` routes any non-nil error a handler returns through `core` `webserver.ErrorHandler`, which **always responds HTTP 500**. Handlers MUST write their own status/body (`c.Status(...).JSON(...)` / `c.Type(...).SendString(...)`) and **`return nil`** for client errors — follow the existing `pageError` helper. Never `return err` for a non-500 outcome.
2. **Editorial integrity is the write contract (AIC Quality Goal 2, R1).** The only path to published `pages` is **propose → moderator review → approve**. `page_revisions` is **append-only**; rendered HTML is sanitized (`bluemonday`) **before storage** and stored on the immutable revision. All proposed content is untrusted.
3. **Optimistic concurrency on publish.** `repository/revisions.go` `PublishRevision` uses `FindOneAndUpdate` filtered on `current_revision`; a stale `base_revision` is a **conflict**, not a silent overwrite. Reuse this compare-and-set pattern for any conditional update.
4. **Indexes live in two places.** Add a Mongo index to the repo's `EnsureIndexes(ctx)` **and** mirror it as a `migrations/mongodb/YYYYMMDDNNNN_*.json` migration. New repos with `EnsureIndexes(ctx) error` are wired via `ensureBaselineIndexes` in `runtime.go`.
5. **Service wiring.** Inject a new domain service with a `Set<Name>Service` setter on `*handlers.Handler` + a `domain.NewService(...)` in `runtime.go` (mirror `SetGraphService`/`SetProposalService`). Register routes in `handlers/routes.go` `InitRoutes` on the right group (`wikiRoutes.Public`/`.Proposals`/`.Moderation`/`.Admin`), **before** `RegisterSPA(h.app)`.
6. **Root (non-`/api`) routes** (e.g. `sitemap.xml`) are swallowed by the SPA catch-all `app.Get("/*")` unless registered before `RegisterSPA` or excepted in `spa.go` `isAPIPath`.
7. **Cyrillic ordering (R7).** Sort title-ordered queries with `pageRussianCollation()` (`locale: "ru", strength: 2`). Page URLs use native-script titles via `markdown.NativeSlug` (no transliteration; Cyrillic stays Cyrillic in the URL). `markdown.Slug` (transliteration) is only a wikilink-match normalization key — never the stored slug or a URL segment.
8. **Scopes are prefix-on-first-`*`, not glob (R4).** Scope strings are `method:ownership:path` under `/api/v1/wiki/`. Design deliberate, non-overlapping prefixes; unit-test every route group's allow/deny matrix. Roles: `reader` (public), `contributor`, `moderator`, `admin`, `superadmin`.
9. **Derived fields flow through publish.** Anything computed from markdown (links, headings, infobox, and future categories/redirects) is produced by `markdown.Render` (or a sibling extractor over `Infobox.Metadata`) and assigned in `domain/page` `PublishRevision`. `Render`'s 4-value signature `(html, links, headings, infobox)` is load-bearing — extend via helpers, not by changing it.
10. **Response envelope:** use `core` `webserver.GetSuccessResponse` / `GetSuccessResponseList` / `GetResponseWithError`.
11. **mongo-driver v1 quirk (R6):** `MongoClient.Find` returns reflected values (drops unexported fields). Keep models with exported fields + `bson` tags; prefer raw `Collection()` cursor decoding for typed reads.
12. **Uploads (R2/R3):** large markdown/image uploads use raw Fiber handlers (avoid the neutral `Router` body-copy). MIME allowlist is `jpeg/png/webp` only — **GIF/SVG excluded** (SVG is an XSS vector). `objectstore.URL()` is the internal host; build public links from the configured public base URL.
13. **Language model (ADR-0003).** UI language and content language are **independent**. Content URLs are `/{lang}/pages/{native-title}` for `lang ∈ {en,uk,ru}` (explicit prefix is mandatory; no unprefixed legacy alias) where `{native-title}` is the page title rendered via `markdown.NativeSlug` — native script preserved, no transliteration (a Russian article lives at its Russian title). Each translation is its own `pages` document linked by a typed, validated lowercase ASCII `translation_group` key (Wikidata-sitelink analog, e.g. `ackordion`, `main-page`); a lookup for a missing localized page **never** falls back to another language — it returns the normal missing/stub state so a translation can be proposed. The site home per language is resolved by `WIKI_MAIN_PAGE_TRANSLATION_KEY` (default `"main-page"`). The UI base/source locale is **English** (`frontend/src/i18n/en.ts` is authoritative; `uk`/`ru` translate it).
14. **Editorial roles & onboarding (CONTEXT.md).** Open self-registration grants `contributor` (`account.DefaultRegisteredRoleID`); **proposing requires login**; **publishing is moderator-only**. Do not change this matrix without updating `docs/aic.md` + `CONTEXT.md`.

## 6) Frontend conventions

- React 19 + TypeScript + Vite; **no router library** — routing is hand-rolled in `frontend/src/app/AppShell.tsx` (`history.pushState`). It is being consolidated into a **single ordered route table** in `frontend/src/app/routes.ts` (`matchRoute`/`buildPath`, `plan.md` ACK-070) so new routes (`/{lang}/...`, `/map`) are one table entry — add routes there, not as new parallel maps, and **still no router dependency**. Alias `@` → `src/`.
- **Dependency discipline:** the SPA deliberately runs on almost no runtime deps (React, plus **`d3-force`** for the map). Do **not** add a router / state-management / UI-component library without an ADR — minimal surface is a quality goal.
- One stylesheet `src/styles/global.css` over the design tokens in `src/styles/tokens.css`. **Tokens are the visual identity (`Костя` green/crimson/gold + Georgia serif) — never hardcode hex/fonts in TSX; reference tokens.**
- **Layout direction (in progress, see `plan.md` Phase 10):** the SPA is being reskinned from the Obsidian 3-column shell to a **classic Fandom/MediaWiki layout** — global top bar (brand + search + personal tools + language switcher), left wiki-nav rail, a width-filling article (no centered-card empty gutters), a floated right-rail portable infobox, page action tabs (Читать/Править/История), in-page Table of Contents, a categories footer, and the relations graph kept as a **collapsible "Связи" widget**. The main page is an ordinary editable page.
- **Graph vs map (ADR-0002):** the per-page **neighborhood** stays the small SVG "Связи" widget (`features/graph/GraphPanel.tsx`). The **whole-site map** "Карта мира" is a separate dedicated `/{lang}/map` view (`features/map/*`, `plan.md` Phase 15) — force-directed via `d3-force`, drawn on **Canvas** (not SVG) for pan/zoom over many nodes — with a static preview on the main page.
- **i18n (ADR-0003, `plan.md` Phase 16):** UI strings live in locale dictionaries under `frontend/src/i18n` (`en` = source of truth, `uk`+`ru` translate it; registry is open to more locales). The UI **defaults to English**; the language switcher changes chrome only. Never hardcode user-facing strings in TSX — add a key and use `useT()`.
- **No scattered literals (see `plan.md` ACK-055):** API bases, storage keys, site title/brand, asset paths, limits, and graph/map geometry belong in `src/config.ts`; the API base must be `import.meta.env.VITE_API_BASE`-configurable. User-facing strings are the i18n surface (locale dictionaries, above), not `config.ts`.
- Tests: Vitest (`*.test.tsx`) + Playwright (`e2e/`). Biome for lint/format.

## 7) Configuration & secrets (no hardcoding)

- All config via env (Twelve-Factor): `internal/config.go` (`WIKI_` prefix), plus `APP_`/`MONGO_`/`S3_`. Tests use struct literals.
- **No committed secrets, no usable secret defaults.** A guessable default JWT secret, `minioadmin` credentials, or a seeded admin password in a migration are defects (see `plan.md` Phase 9.5). Secrets come from env / Kubernetes Secrets; the superadmin is provisioned via first-boot bootstrap env, never baked into a migration.
- Pin images (no `:latest` in Helm/compose). Require real hosts (no `example.com` defaults). Keep `.env` gitignored; `.env.example` documents every variable.

## 8) Testing & verification (mandatory after every change)

Backend — run from `fandom/`:

```bash
go build ./...
go test ./...
go test -race -count=1 ./...
golangci-lint run ./...
```

Frontend — run from `fandom/frontend/`:

```bash
npm run build      # vite build (also produces the embedded dist/)
npm run lint       # Biome
npm run test       # Vitest
npx playwright test   # e2e (app-loads, propose-flow, moderation-flow)
```

- Table-driven tests only (`cases` + `t.Run`); `t.Helper()` on helpers; `t.Parallel()` where independent.
- Coverage target **≥80%** (goal/report for a solo maintainer, not a hard merge gate).
- Local stack via Podman: `make podman-up` / `make podman-down` / `make podman-logs`.
- Do not consider a task done until backend tests + linter and the frontend build/lint/test pass.

## 9) Rules

1. Do exactly one `plan.md` task end-to-end; keep changes unstaged for human review.
2. Run tests + linter (backend) and build/lint/test (frontend) after every change.
3. Never ignore errors; never `return err` where the client needs a non-500 status (see §5.1).
4. No `fmt.Print*`/`log.Print*`; use `log/slog`.
5. All proposed/user content is untrusted — sanitize before storage/serving (R1).
6. New indexes go in `EnsureIndexes` **and** a migration JSON.
7. No magic numbers, no scattered literals, no committed secrets (§7).
8. Domain stays framework/storage-agnostic; DTOs at the boundary.
9. Consult `docs/aic.md` before any architectural/API change; if docs and code conflict, mark `BLOCKED`.
10. Mark AI-assisted commits accordingly; do not auto-commit.
