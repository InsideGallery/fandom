# Ackordion Wiki (BLACK HORIZON 1908) — Development Plan

Executable task queue for the project under `fandom/`. Task block format and status lifecycle are defined in
[`plan-format.md`](plan-format.md); architecture rationale is in [`docs/aic.md`](docs/aic.md).

**Principle:** KISS — smallest design that stays clear, fast, modular, testable, and extensible. KISS > DRY > abstraction.
**Reuse:** import `github.com/InsideGallery/core`; the framework-light packages from `backend-ig` are already vendored.
**Stack:** Go 1.26.x · Fiber v3 · MongoDB (mongo-driver v1) · MinIO · React 19 + TypeScript + Vite (SPA) · Helm/k8s.

`agent.sh` executes the **first eligible `TODO` in physical file order** (heading starts `### TODO `, `Backward
compatibility: Yes`, `Status: TODO`). Task IDs are stable identifiers and need not be contiguous — execution follows
file order, not ID. Every block here is additive, so `Backward compatibility` is always `Yes`. Paths are relative to
`fandom/` (e.g. `frontend/src/...`, `internal/...`, `pkg/...`) or to the repo root for siblings (`../core/...`,
`../backend-ig/...`). Service tasks use the `domain`/`repository`/`handler`/`Tests`/`Swagger/docs` layer labels from
`plan-format.md`; frontend-only tasks use the extra `frontend` label, which the format permits.

## Design direction (Phase 10 onward)

This phase **pivots the UI from the Obsidian-style 3-column shell to a classic Fandom / MediaWiki layout** (reference:
the Terraria Fandom армор/article pages) while **preserving the `Костя` visual identity** (the green/crimson/gold
tokens in `frontend/src/styles/tokens.css` and the Georgia serif display font). It **supersedes the layout half of AIC
H7** ("replicate the `Костя` 3-column design 1:1"): the *tokens* are kept, the *layout* becomes Fandom. The Obsidian
relations graph is **kept as a collapsible "Связи" widget**, not a permanent column.

The new wiki features in Phase 11 port proven **algorithms and decisions from periwiki** (a MediaWiki-like wiki in Go),
re-expressed for our Mongo + Fiber stack. The periwiki source docs are cited per task as
`periwiki:docs/plans/<file>.md` (read at `https://github.com/danielledeleo/periwiki/tree/main/docs`); each task's WHAT
embeds the algorithm so the executor does **not** need to fetch them.

### Backend conventions every backend task MUST honor (from the live codebase)

1. **Error-handler gotcha (`internal/app/runtime.go` `registerJSONErrorHandler`):** `webserver.ErrorHandler` always
   returns HTTP 500 with `{ok:false,error:{...}}` for any non-nil error a handler returns. **Handlers must write their
   own status/body (`c.Status(...).JSON(...)` / `c.Type(...).SendString(...)`) and `return nil`** — never `return err`
   for a client error. Follow the existing `pageError` helper in `internal/handlers/pages.go`.
2. **New repository indexes** go in the repo's `EnsureIndexes(ctx)` (e.g. `internal/repository/pages.go` `EnsureIndexes`)
   **and** are mirrored as a JSON migration in `migrations/mongodb/` (naming `YYYYMMDDNNNN_<name>.json`). New repos with
   `EnsureIndexes(ctx) error` are wired through `ensureBaselineIndexes` in `internal/app/runtime.go`.
3. **New services** are injected via a `Set<Name>Service` setter on `*handlers.Handler` plus a `domain.NewService(...)`
   call in `internal/app/runtime.go` (mirror `SetGraphService` / `SetProposalService`), and routes are registered in
   `internal/handlers/routes.go` `InitRoutes` on the right group from `internal/handlers/middleware.go`
   (`wikiRoutes.Public` / `.Proposals` / `.Moderation` / `.Admin`), **before** `RegisterSPA(h.app)`.
4. **Root (non-`/api`) routes** (e.g. `sitemap.xml`) are swallowed by the SPA catch-all `app.Get("/*")` in
   `internal/handlers/spa.go` unless registered before `RegisterSPA` or excepted in `isAPIPath`.
5. **Russian ordering:** reuse `pageRussianCollation()` (`internal/repository/pages.go`) for any title-sorted query.
6. **Response envelope:** use `core` `webserver.GetSuccessResponse` / `GetSuccessResponseList` / `GetResponseWithError`
   (`../core/server/webserver/models.go`), exactly as the existing page handlers do.
7. **Derived fields** (anything computed from markdown) are produced in/after `markdown.Render` and assigned in
   `internal/domain/page/service.go` `PublishRevision` so they flow through the propose→approve publish path.

---

## Completed (Phase 0–9) — DONE, see git history for detail

ACK-001 bootstrap module + runnable skeleton · ACK-002 vendor `backend-ig` packages · ACK-003 Mongo + migrate CLI +
baseline indexes · ACK-004 account domain/repo (bcrypt) · ACK-005 auth API (register/login/me) + seeded roles · ACK-006
wiki RBAC scopes + middleware · ACK-024 admin user/role API · ACK-007 markdown package (goldmark + wikilinks + sanitize)
· ACK-008 page/revision domain+repo (append-only, optimistic concurrency) · ACK-009 public page read/list/search API ·
ACK-010 proposal domain+repo · ACK-011 diff package + diff endpoint · ACK-012 proposal API (submit/list/approve/reject)
· ACK-013 image upload/delete via MinIO · ACK-014 link-graph API · ACK-015 Obsidian vault importer CLI · ACK-016
frontend scaffold + tokens + shell · ACK-017 reader UI · ACK-018 graph/backlinks panel UI · ACK-019 auth + propose/edit
UI · ACK-020 moderation UI · ACK-021 containerization + Compose · ACK-022 Helm chart · ACK-025 backups/DR · ACK-023 CI
gate + docs · ACK-026 Podman quick-start.

The carried-over **multi-language** tasks ACK-027 and ACK-028 remain `TODO` in Phase 12 below, updated with the
owner's Wikipedia-style language semantics: UI language can change independently, each article language is a separate
page in a translation group, and missing translations stay missing so contributors can propose them.

---

## Phase 9.5 — Security & secret hardening (audited hard-codes — execute FIRST)

> These three blocks fix the highest-severity hard-codes found in an audit of the live tree (committed superadmin
> credentials, a guessable default JWT secret, `minioadmin`/`change-me` defaults, an `artworks`↔`wiki-media` bucket
> drift bug, and a floating `latest` image tag). They are placed **before Phase 10** so `agent.sh` runs them first —
> their IDs (ACK-050…052) are higher than the reskin's by design; execution follows **file order**, not ID. The lower-
> severity, cosmetic configuration hygiene (extracting cross-product literals, de-duplication, the frontend config
> module) is deferred to Phase 13 so it does not preempt the reskin the owner asked for.

### TODO ACK-050 (NEW): Fail-fast on secret defaults + first-boot admin bootstrap (backend)

- WHAT: Make the service refuse to boot with guessable secrets and stop baking credentials. (1) In `internal/config.go` change `JWTSecret` `envDefault:"change-me-in-production"` (line ~16) to `envDefault:""`, and in `internal/handlers/routes.go` `InitRoutes` extend the existing non-empty JWT check (~line 111) to ALSO reject the literal `change-me-in-production` (and any `change-me*` prefix) — return a startup error so a forgeable signing key cannot ship. (2) In `pkg/objectstore/store.go` change `AccessKey`/`SecretKey` `envDefault:"minioadmin"` (lines ~21-22) to `envDefault:""` and make the store constructor return an error when either is empty; **fix the config-drift bug** `Bucket envDefault:"artworks"` (line ~20) → `"wiki-media"` to match `.env.example` (`S3_BUCKET=wiki-media`, `S3_PUBLIC_BASE_URL=.../wiki-media`) so a deploy missing `S3_BUCKET` cannot silently write to the wrong bucket. (3) Add **first-boot superadmin bootstrap**: add `BootstrapAdminEmail string` (`WIKI_BOOTSTRAP_ADMIN_EMAIL`) and `BootstrapAdminPassword string` (`WIKI_BOOTSTRAP_ADMIN_PASSWORD`) to `internal/config.go` `Config`, and in `internal/app/runtime.go` (after `accountService` is built, ~line where services are constructed) idempotently upsert exactly one `superadmin` account from those env values when both are set (bcrypt-hash the password at runtime via the account service; do nothing when unset). Document the two new vars in `.env.example`. Honor the error-handler gotcha for any HTTP-facing change (none here — this is startup wiring).
- WHERE:
  Layer `handler`: `fandom/internal/config.go` (`JWTSecret`, `BootstrapAdminEmail`, `BootstrapAdminPassword`), `fandom/internal/handlers/routes.go` (`InitRoutes` placeholder-secret rejection), `fandom/internal/app/runtime.go` (bootstrap upsert).
  Layer `repository`: `fandom/pkg/objectstore/store.go` (empty cred defaults + error, `wiki-media` bucket default).
  Layer `domain`: `fandom/internal/domain/account/service.go` (reuse `CreateAccount`/an upsert for the bootstrap).
  Tests: `fandom/internal/config_test.go` (empty + `change-me*` JWT secret rejected; bootstrap vars parsed), bootstrap idempotency test in `fandom/internal/app/` or `fandom/internal/domain/account/service_test.go`.
  Swagger/docs: `fandom/.env.example` (+ `WIKI_BOOTSTRAP_ADMIN_EMAIL`/`_PASSWORD`); note in `fandom/README.md` quick-start.
- WHY: A default JWT secret that passes the boot check makes every token forgeable; `minioadmin` defaults and the `artworks` bucket-default drift are real misconfig/security risks. An env-driven bootstrap is the prerequisite for removing the committed credential migrations (ACK-051).
- References: `internal/config.go:15-22`, `internal/handlers/routes.go:54,111`, `pkg/objectstore/store.go:18-22`, `internal/domain/account/service.go` (`CreateAccount`, `WithPasswordHashCost`), `docs/aic.md` (R11, H12, H5).
- Backward compatibility: Yes (additive hardening; functionality unchanged, secrets externalized).
- Status: DONE.

### TODO ACK-051 (NEW): Rotate and scrub committed seed credentials (migrations)

- WHAT: Remove the baked superadmin credentials now that ACK-050 provides an env bootstrap. The migrations `migrations/mongodb/202604190002_seed_superadmin_account.json` and `202606210002_seed_maxim_superadmin_account.json` commit bcrypt password hashes (lines ~15) with `scopes:["*"]` for the hard-coded emails `admin@inside.gallery` and `maxim@weavers.team` (lines ~10,14). Because applied migrations are forward-only and editing them does NOT re-run, add a **new forward migration** `migrations/mongodb/2026*_rotate_seeded_admin_credentials.json` that either deletes those two seeded accounts (by their fixed `_id`s `66f0…0001`/`…0002`) or nulls their password hash so they are inert until the bootstrap (ACK-050) provisions a real superadmin. Then **scrub the literal emails + hashes** from the two committed seed JSON files (replace with the bootstrap note) so future installs do not bake a credential. Repoint the seeded-article author `published_by:"66f000000000000000000001"` in `202606210001_seed_ackordion_articles.json` (~line 279) to a stable **system-author** id created by the bootstrap (or a neutral sentinel) so the FK does not dangle once the admin account is env-provisioned. Add a short runbook noting the old hashes remain in git history and **must be treated as compromised and rotated** via the bootstrap env on next deploy.
- WHERE:
  Layer `deploy`: `fandom/migrations/mongodb/2026*_rotate_seeded_admin_credentials.json` (new), `fandom/migrations/mongodb/202604190002_seed_superadmin_account.json` (scrub), `fandom/migrations/mongodb/202606210002_seed_maxim_superadmin_account.json` (scrub), `fandom/migrations/mongodb/202606210001_seed_ackordion_articles.json` (author repoint).
  Layer `handler`: n/a (bootstrap provided by ACK-050).
  Tests: a migrate smoke test asserting the rotation migration runs and the seeded passwords are inert (extend `fandom/cmd/migrate/main_test.go` or a repository test).
  Swagger/docs: `fandom/docs/runbook-secrets.md` (new) — rotation procedure + required bootstrap env keys.
- WHY: A committed bcrypt superadmin hash with `*` scope is the single most dangerous finding (offline-crackable, full access); it must be neutralized and never shipped in a seed migration. Personal accounts (`maxim@…`) must never be a migration.
- References: `migrations/mongodb/202604190002_seed_superadmin_account.json`, `202606210002_seed_maxim_superadmin_account.json`, `202606210001_seed_ackordion_articles.json` (~279), `pkg/mongomigrate/runner.go`, ACK-050, `docs/aic.md` (R11).
- Backward compatibility: Yes (forward-only migration; superadmin re-provisioned via env bootstrap).
- Status: DONE.

### TODO ACK-052 (NEW): Externalize Helm/compose secrets, pin images, require real host (deploy)

- WHAT: Stop the chart from shipping secret defaults and floating tags. In `deploy/helm/values.yaml`: (1) REMOVE the literal secret defaults `WIKI_JWT_SECRET: change-me-in-production` (~line 27), `MONGO_USER: root` / `MONGO_PASS: secret` (~28-29), `S3_ACCESS_KEY` / `S3_SECRET_KEY: minioadmin` (~30-31); source them from an external/sealed `Secret` (add `secret.create: false` + `secret.name`, reference its keys via `envFrom`/`secretKeyRef` in the Deployment template) and template a fail-fast (`required`) so `helm install` errors when the secret/keys are absent instead of shipping defaults. (2) Change `image.tag: latest` (~line 8) to default to the chart `appVersion` (`0.1.0`) or require `--set image.tag=<version/sha>`. (3) Make `app.host` (~line 17) an empty-default **required** value and derive `ingress.host` (~145) and `minio.publicBaseURL` (~60) from it so a default install cannot ship a `wiki.example.com` ingress/TLS cert. In `compose.yaml`: pin the floating `minio/minio:latest` (~line 54) and `minio/mc:latest` (~74) to fixed release tags (the local `WIKI_JWT_SECRET`/`MONGO_PASS`/`minioadmin` values in `compose.yaml`/`.env` are dev-only and gitignored — leave them). Run `helm lint` + `helm template` in CI to prove the chart fails without the secret and host.
- WHERE:
  Layer `deploy`: `fandom/deploy/helm/values.yaml`, `fandom/deploy/helm/templates/*` (Deployment env `secretKeyRef`/`required`, Ingress host), `fandom/compose.yaml` (pin minio image tags).
  Layer `handler`: n/a.
  Tests: `helm lint` + `helm template` in CI assert failure on missing secret/host; smoke that a values override renders.
  Swagger/docs: `fandom/deploy/helm/values.yaml` comments documenting required external secret keys; `fandom/docs/runbook-secrets.md` (shared with ACK-051).
- WHY: `image.tag: latest` breaks reproducible deploys/rollbacks; shipping `change-me`/`secret`/`minioadmin` and a `wiki.example.com` host as chart defaults means a default install is insecure and points at a placeholder domain.
- References: `deploy/helm/values.yaml:8,17,27-31,60,145`, `compose.yaml:54,74`, `../k8s/`, `docs/aic.md` (H11, R11).
- Backward compatibility: Yes (additive; real installs already override these via values/secret).
- Status: DONE.

---

## Phase 9.6 — Seed integrity gap (review 2026-06-27 — execute before the main-page work)

> Review finding: ACK-051 repointed the seeded-article author to the **string sentinel** `"system-author"`
> (`migrations/mongodb/202606210001_seed_ackordion_articles.json:279`), but **no account document with that id
> exists** — the rotation migration `202606210004` only neutered the two old admin accounts, it did not create a
> system author. So every seeded revision's `published_by` is a dangling reference, and ACK-037 (next TODO) is told to
> author the main page "with the system id from ACK-051" — an id that does not resolve. Account `_id` is a plain
> `string` (`internal/domain/account/entity.go:19`), so a fixed-id inert account is the simplest fix. This block runs
> before Phase 10 so the system author exists when ACK-037 seeds the main page.

### TODO ACK-060 (NEW): Seed an inert "system" author account so `published_by` resolves

- WHAT: Create a real but **inert** system author account so seeded/imported content and the ACK-037 main page reference a resolvable author instead of a dangling sentinel. Add a forward migration `migrations/mongodb/2026*_seed_system_author_account.json` that upserts one account with the **fixed id** `"system-author"` (matches the existing `published_by:"system-author"` in `202606210001_seed_ackordion_articles.json:279`, so no article repoint is needed — verify the string id round-trips through `repository/accounts.go` decode since `account.Account.ID` is `string`), `email:"system@local"` (or empty), `password:null` (login-disabled, like the ACK-051 rotation), `role_id:"reader"`, `extra_scopes:[]`, and a human display field `name:"Система"` (add a `Name string bson:"name,omitempty" json:"name,omitempty"` field to `internal/domain/account/entity.go` if one does not exist — additive). The account must be unable to log in (null password is already rejected by the bcrypt compare path; confirm `account.Service` login rejects a null/empty hash). This account is the canonical author id that ACK-037's main-page seed and any future seed/import default should use. Do NOT grant it any write scope. Honor forward-only migration rules (no edits to applied migrations).
- WHERE:
  Layer `domain`: `fandom/internal/domain/account/entity.go` (additive `Name` field if missing), `fandom/internal/domain/account/service.go` (confirm null/empty password hash cannot authenticate).
  Layer `repository`: n/a (reuses `repository/accounts.go` decode; verify string `_id` decodes).
  Layer `deploy`: `fandom/migrations/mongodb/2026*_seed_system_author_account.json` (new).
  Tests: a migrate smoke test asserting the `system-author` account exists, has no usable password, and `reader` role (extend `fandom/cmd/migrate/main_test.go`); an `account` service test that a null/empty password hash is rejected at login.
  Swagger/docs: note in `fandom/docs/runbook-secrets.md` that `system-author` is an inert seed identity (not a credential).
- WHY: A `published_by` that points at no account makes the revision-history change log (ACK-042/043), breadcrumbs/tools (ACK-033), and any future contributions view show an unresolvable author, and ACK-037 cannot honor its own instruction to author the main page with the "system id from ACK-051". A fixed-id, login-disabled account closes the dangling reference with one additive migration (KISS) and stays consistent with the no-baked-credential rule (ACK-050/051).
- References: `migrations/mongodb/202606210001_seed_ackordion_articles.json:279`, `migrations/mongodb/202606210004_rotate_seeded_admin_credentials.json`, `internal/domain/account/entity.go:19`, `internal/domain/account/service.go`, `internal/repository/accounts.go`, ACK-051, ACK-037, `docs/aic.md` (R11, H12).
- Backward compatibility: Yes (additive seed + optional additive field; existing `published_by` strings now resolve).
- Status: DONE.

---

## Phase 10 — Classic Fandom reskin (frontend)

> Tokens in `frontend/src/styles/tokens.css` are **not changed** by any Phase 10 task. All layout lives in
> `frontend/src/styles/global.css`. After every task, `npm run build`, `npm run lint` (Biome), `npm run test` (Vitest),
> and the Playwright `e2e/app-loads.spec.ts` must still pass. Do not change the public read API or any DTO in Phase 10.

### TODO ACK-030 (NEW): Top global utility bar (brand + search + personal tools)

- WHAT: Add a Fandom-style **global utility bar** as the topmost element of the app. Create `frontend/src/features/chrome/TopBar.tsx` exporting `TopBar` with props `{ query: string; onQueryChange: (q: string) => void; brandHref?: string; onNavigateHome: () => void; personalTools: ReactNode }`. It renders `<header className="global-bar">` containing: (1) the **brand** `<a className="brand">` → `<span>BLACK HORIZON</span><strong>1908</strong>` (Georgia serif, click → `onNavigateHome`), (2) the **search box** `<label className="search-box"><span>Поиск</span><input type="search" value={query} onChange=...></label>` moved verbatim out of `PageListSidebar`, pushed right with `margin-left:auto; max-width:380px`, and (3) the `personalTools` slot at far right. In `AppShell.tsx`, render `<TopBar .../>` ABOVE `<div className="site-shell">`, pass `query`/`setQuery`, and pass the existing `AuthPanel` actions as `personalTools` (reuse the same handlers already wired: `navigateToRoute({kind:'login'})`, `register`, `auth.logout`, `onPropose`, `onModeration`, `onPasswordChange`). REMOVE the brand and search-box markup from `PageListSidebar.tsx` and remove the `authPanel` slot from the sidebar (the sidebar keeps only the page list + meta for now). Add `.global-bar` CSS to `global.css`: `position:sticky; top:0; z-index:30; display:flex; align-items:center; gap:16px; height:52px; padding:0 18px; color:#fff; background:var(--green); border-bottom:3px solid var(--gold);` and `.global-bar .search-box{margin-left:auto;flex:0 1 380px;}` `.global-bar .search-box span{position:absolute;width:1px;height:1px;overflow:hidden;clip:rect(0 0 0 0);}` (visually hide the label). Keep `AuthPanel` usable inside the bar (a compact horizontal variant is fine; logged-out shows Войти/Регистрация, logged-in shows email + Предложить правку/Модерация(if `canModerate`)/Пароль/Выйти).
- WHERE:
  Layer `frontend`: `frontend/src/features/chrome/TopBar.tsx` (new), `frontend/src/app/AppShell.tsx`, `frontend/src/features/search/PageListSidebar.tsx`, `frontend/src/features/auth/AuthPanel.tsx`, `frontend/src/styles/global.css`.
  Tests: `frontend/src/features/chrome/TopBar.test.tsx` (new: renders brand, search calls `onQueryChange`, personal tools slot), update `frontend/src/features/search/PageListSidebar.test.tsx` and `frontend/src/app/AppShell.test.tsx` for the moved search/brand.
- WHY: The global bar is the defining Fandom chrome and the anchor for search + login; relocating brand/search/auth out of the dark Obsidian sidebar is the first step of the reskin. Doing it before the grid change (ACK-031) keeps each diff reviewable.
- References: `frontend/src/app/AppShell.tsx` (lines ~265–290 render the sidebar + `authPanel`), `frontend/src/features/search/PageListSidebar.tsx`, `frontend/src/features/auth/AuthPanel.tsx`, `frontend/src/styles/tokens.css`, `docs/aic.md` (H7).
- Backward compatibility: Yes (additive/parity-preserving change).
- Status: DONE.

### TODO ACK-031 (NEW): Content-grid restructure that removes the empty space

- WHAT: Replace the 3-column shell with a Fandom **left-nav + width-filling article** content grid and eliminate the empty horizontal gutters. ROOT CAUSE of the empty space (verify in `global.css`): `.site-shell{grid-template-columns:248px minmax(0,1fr) 300px;}` (line ~51) gives the middle track far more width than `.note{width:min(1020px,calc(100% - 32px));margin:16px auto 42px;}` (line ~312) uses, and `margin:auto` centers the card → two empty side gutters. FIX, all in `frontend/src/styles/global.css`: (1) change `.site-shell` to a single content grid `display:grid; grid-template-columns:236px minmax(0,1fr); gap:0; max-width:1320px; margin:0 auto; min-height:calc(100vh - 52px);` (the 52px = global-bar height). (2) Change `.note` to `width:100%; max-width:1100px; margin:16px 0 42px;` (drop `auto` → left-aligned, fills toward the nav). (3) `.reader{min-width:0; padding:0 24px; background:transparent;}` (kill the faint full-width background that revealed the gap). (4) Retune the infobox into a Fandom **portable infobox**: `.fact-grid{... float:right; clear:right; width:min(300px,38%); margin:0 0 14px 18px;}` (from `min(340px,43%)`). (5) The relations graph third column becomes **opt-in**: keep `.network-panel` but only render it when a `has-meta` flag is set — add `.site-shell.has-meta{grid-template-columns:236px minmax(0,1fr) 312px;}`. In `AppShell.tsx`, change the shell wrapper to `<div className={"site-shell" + (showGraph ? " has-meta" : "")}>`, default `showGraph=false` (the toggle is wired in ACK-032/ACK-035); the left column now holds the existing `<PageListSidebar>` (page list + meta) and the middle holds `<main className="reader">`. Update the media queries (lines ~1262 and ~1272): at `max-width:1160px` collapse to `grid-template-columns:212px minmax(0,1fr)` and force-hide `.network-panel`; at `max-width:760px` keep `display:block` stacking and the existing `.fact-grid{float:none;width:100%}` rule.
- WHERE:
  Layer `frontend`: `frontend/src/styles/global.css` (`.site-shell` ~51, `.reader` ~256, `.note` ~312, `.fact-grid` ~495, `.network-panel` ~1147, media queries ~1262/~1272), `frontend/src/app/AppShell.tsx` (shell wrapper class + `showGraph` state).
  Tests: update `frontend/src/app/AppShell.test.tsx` (shell renders sidebar + reader, graph column hidden by default); Playwright `frontend/e2e/app-loads.spec.ts` must still pass.
- WHY: This is the core fix for the owner's complaint ("too much empty space"). Killing `margin:auto` on `.note` and dropping the always-on 300px graph column makes the article fill the width like a Fandom page; the graph survives as an opt-in column.
- References: `frontend/src/styles/global.css`, `frontend/src/app/AppShell.tsx`, `docs/aic.md` (Quality Goal 3, H7).
- Backward compatibility: Yes (additive/parity-preserving change).
- Status: DONE.

### TODO ACK-032 (NEW): Left wiki-navigation rail (links + page list + TOC slot)

- WHAT: Turn the left column into a classic wiki **navigation rail**. Create `frontend/src/features/chrome/SiteNav.tsx` exporting `SiteNav` with props `{ homeSlug?: string; onNavigateHome: () => void; onAllPages: () => void; onCategories: () => void; onRandom: () => void; onRecentChanges: () => void; onToggleGraph: () => void; graphVisible: boolean; tocSlot?: ReactNode; children?: ReactNode }`. Render `<nav className="wiki-rail" aria-label="Навигация">` with a `.wiki-rail-nav` block of links: **Главная** (→ home), **Все страницы** (→ all-pages view), **Категории** (→ categories index), **Случайная страница** (pick a random slug from the loaded page list and `onNavigate`), **Свежие правки** (→ recent changes), and a **Связи** toggle button (`aria-pressed={graphVisible}`, calls `onToggleGraph`). Below the links render the `children` slot (the existing `<PageListSidebar>` page list, now without brand/search) and the `tocSlot` (filled by ACK-034). In `AppShell.tsx`, render `<SiteNav ...><PageListSidebar .../></SiteNav>` as the left grid child; wire `onToggleGraph` to flip the `showGraph` flag from ACK-031; wire `onRandom` to `navigateTo(sortedPages[Math.floor(... )].slug)` (use a deterministic non-`Math.random` pick is unnecessary here — UI only). For **Все страницы**, **Категории**, **Свежие правки**, add new `AppRoute` kinds `{kind:'allPages'}`, `{kind:'categories'}` (full impl in ACK-041), `{kind:'recentChanges'}` and corresponding `routePath`/`readRouteFromLocation` entries `/pages`, `/categories`, `/recent`; for this task **Все страницы** renders the full sorted page list in the main column (reuse `sortPagesByTitle`) and **Свежие правки** renders the page list sorted by `updated_at` desc; **Категории** may render a "скоро" placeholder until ACK-041. Style `.wiki-rail` in `global.css`: `padding:14px 12px; border-right:1px solid var(--line); background:var(--panel);` and `.wiki-rail-nav a,.wiki-rail-nav button{display:block;width:100%;text-align:left;padding:7px 10px;border-radius:6px;color:var(--green);font-weight:700;text-decoration:none;background:none;border:1px solid transparent;}` `.wiki-rail-nav a:hover,.wiki-rail-nav a.is-active{background:#fff;border-color:var(--line);}` `.wiki-rail-nav button[aria-pressed="true"]{background:var(--green);color:#fff;}`.
- WHERE:
  Layer `frontend`: `frontend/src/features/chrome/SiteNav.tsx` (new), `frontend/src/app/AppShell.tsx` (new routes `allPages`/`categories`/`recentChanges`, render `SiteNav`, random + toggle wiring), `frontend/src/styles/global.css`.
  Tests: `frontend/src/features/chrome/SiteNav.test.tsx` (new: links fire callbacks, Связи toggle flips `aria-pressed`), update `frontend/src/app/AppShell.test.tsx` for the new routes.
- WHY: A persistent left navigation menu (Главная / Все страницы / Категории / Случайная / Свежие правки) is the classic Fandom/MediaWiki sidebar; it gives the wiki real navigation instead of only a flat page list, and hosts the Связи toggle (ACK-035) and the page TOC (ACK-034).
- References: `frontend/src/app/AppShell.tsx` (`AppRoute`, `readRouteFromLocation`, `routePath`, `sortPagesByTitle`), `frontend/src/features/search/PageListSidebar.tsx`, `docs/aic.md` (Functional Overview).
- Backward compatibility: Yes (additive/parity-preserving change).
- Status: DONE.

### TODO ACK-033 (NEW): Article anatomy — breadcrumbs, action tabs, categories footer, tools

- WHAT: Restyle `ReaderArticle.tsx` to the Fandom article anatomy. Add, in this order inside the article column: (1) **Breadcrumbs** `<nav className="breadcrumbs">` → `Главная › {page.title}` (Главная click → home); when the page has categories (ACK-040 surfaces them) show `Главная › {firstCategory} › {title}`, else just `Главная › {title}`. (2) **Action tabs** `<ul className="article-tabs">` → `Читать` (active), `Править` (calls existing `onEdit(page)`; only when `onEdit` provided / user can propose), and `История` (new prop `onHistory?: (page) => void`, right-aligned via `.article-tabs .tab-right`); the existing inline `Редактировать` button in `.note-title-row` is REMOVED in favor of the `Править` tab. (3) Keep `<h1>` page title (the "first heading"). (4) Keep the floated `FactGrid` portable infobox. (5) Keep `.note-body`. (6) Add a **categories footer** `<footer className="page-categories">` rendering `Категории:` + `page.categories?.map(...)` as links (calls a new `onNavigateCategory?: (name) => void`); render nothing when empty (full data wiring lands in ACK-041; for now read `page.categories ?? []`). (7) Add an **article tools line** `<div className="article-tools">` with a "Что ссылается сюда" affordance (wired in ACK-035) and the existing `published_at` date. Add CSS: `.breadcrumbs{color:var(--muted);font-size:.85rem;margin:8px 0;}` `.article-tabs{display:flex;gap:2px;list-style:none;margin:0 0 14px;padding:0;border-bottom:2px solid var(--green);}` `.article-tabs li>button,.article-tabs li>a{padding:7px 14px;border:1px solid var(--line);border-bottom:none;border-radius:6px 6px 0 0;background:var(--panel);color:var(--green);font-weight:700;}` `.article-tabs .is-active{background:#fff;border-color:var(--green);}` `.article-tabs .tab-right{margin-left:auto;}` `.page-categories{margin-top:28px;padding:10px 14px;border-top:1px solid var(--line);font-size:.9rem;}` `.page-categories a{color:var(--crimson);font-weight:700;}`. Cover hero: keep `.cover` for the home page only (when `page.slug === homeSlug`); on inner articles render a compact title block without the large hero to match Fandom (gate the `<section className="cover">` render on a new optional prop `showCover?: boolean`, default by `page?.slug === homeSlug`).
- WHERE:
  Layer `frontend`: `frontend/src/features/reader/ReaderArticle.tsx` (breadcrumbs, tabs, categories footer, tools, cover gating; add props `onHistory`, `onNavigateCategory`, `showCover`), `frontend/src/app/AppShell.tsx` (pass `onHistory` → `navigateToRoute({kind:'history', slug})` placeholder until ACK-043, pass `homeSlug` for cover gating), `frontend/src/styles/global.css`.
  Tests: `frontend/src/features/reader/ReaderArticle.test.tsx` (tabs render, Править calls `onEdit`, categories footer hidden when empty, cover only on home).
- WHY: Tabs (Читать/Править/История), breadcrumbs, and a categories footer are the unmistakable Fandom page furniture and the hooks the later feature tasks (history UI, categories UI, backlinks) attach to.
- References: `frontend/src/features/reader/ReaderArticle.tsx`, `frontend/src/api/client.ts` (`PageRead`), `docs/aic.md` (H7).
- Backward compatibility: Yes (additive/parity-preserving change).
- Status: DONE.

### TODO ACK-034 (NEW): In-page Table of Contents from existing headings

- WHAT: Build a classic wiki **Table of Contents** from the headings the API already returns. The read API surfaces `headings: { level:number; text:string; id:string }[]` on `PageRead` (from `markdown.Render`), and the rendered HTML already contains matching `id` anchors on `h1`–`h6` — so NO backend change is needed. Create `frontend/src/features/reader/TableOfContents.tsx` exporting `TableOfContents({ headings, title }: { headings: Heading[]; title?: string })` plus a pure helper `buildTocTree(headings: Heading[]): TocNode[]` (`TocNode = { id; text; level; children: TocNode[] }`) that nests the flat level-ordered list into a tree (push deeper levels as children of the last shallower node; tolerate skipped levels). Render `<nav className="toc" aria-label="Содержание">` with a `.toc-header` "Содержание" + a `[скрыть]`/`[показать]` toggle button (`useState` collapsed=false) and a nested `<ol>` of `<a href={"#"+id}>` links; clicking smooth-scrolls to the heading (`document.getElementById(id)?.scrollIntoView({behavior:'smooth'})`, `preventDefault`). Render the TOC only when `headings.length >= 3`. Wire it into the **left rail** via `SiteNav`'s `tocSlot` (pass `<TableOfContents headings={activePage.headings}/>` from `AppShell` when a page is active) AND keep a copy at the top of `.note-body` is optional — left-rail placement matches the chosen design. CSS: `.toc{margin:12px 0;padding:8px 10px;border:1px solid var(--line);border-radius:6px;background:#fff;font-size:.85rem;}` `.toc-header{display:flex;justify-content:space-between;font-weight:800;color:var(--green);margin-bottom:6px;}` `.toc ol{margin:0;padding-left:1.1em;}` `.toc a{color:var(--green);text-decoration:none;}` `.toc a:hover{color:var(--crimson);}` and CSS counters for numbering: `.toc{counter-reset:toc;}` `.toc li{counter-increment:toc;}` `.toc li>a::before{content:counters(toc,".") " ";color:var(--muted);}` (nested `<ol>` add `counter-reset:toc;`).
- WHERE:
  Layer `frontend`: `frontend/src/features/reader/TableOfContents.tsx` (new), `frontend/src/app/AppShell.tsx` (pass `tocSlot` into `SiteNav` when `activePage` set), `frontend/src/features/chrome/SiteNav.tsx` (render `tocSlot`), `frontend/src/styles/global.css`.
  Tests: `frontend/src/features/reader/TableOfContents.test.tsx` (new: `buildTocTree` nests correctly incl. skipped levels; toggle hides/shows; hidden when <3 headings).
- WHY: A navigable, numbered TOC is essential for multi-section lore pages and is a top-value periwiki feature (rank 5) that needs zero backend work because `headings` + HTML anchors already exist.
- References: periwiki:docs/plans/2026-02-03-nested-toc.md (flat-headings → nested `<ol>` + CSS counters + collapsible "Contents [hide]"), `frontend/src/api/client.ts` (`Heading`, `PageRead.headings`), `pkg/markdown/render.go` (`Heading`, `collectHeadings`, auto heading IDs), `docs/aic.md`.
- Backward compatibility: Yes (additive/parity-preserving change).
- Status: DONE.

### TODO ACK-035 (NEW): Relations graph as collapsible "Связи" widget + backlinks promotion

- WHAT: Demote the always-on relations graph to an opt-in **collapsible widget** and promote backlinks to a Fandom-style "Что ссылается сюда" list. (1) `GraphPanel.tsx` keeps rendering `.network-panel` (radial SVG + backlinks) but is only mounted when `showGraph` is true (the `site-shell.has-meta` third column from ACK-031, toggled by `SiteNav`'s "Связи" button from ACK-032). Add a `.panel-header` close affordance that calls back to flip `showGraph` off (`onClose?: () => void`). (2) Always render a compact **backlinks list** in the article tools area regardless of the graph toggle: in `ReaderArticle.tsx` `.article-tools`, add a "Что ссылается сюда" section listing the page's inbound links. Source the data from the already-loaded `pageGraph` (`PageGraph.backlinks: GraphNode[]`) passed down from `AppShell` as a new optional prop `backlinks?: GraphNode[]` on `ReaderArticle`; render each as a link via `onNavigate(node.slug)`; show "Нет обратных ссылок" when empty. (3) The "Связи" toggle text reflects state (e.g. show count `outbound/inbound` from `pageGraph.center`). CSS: `.article-tools{margin-top:20px;padding-top:14px;border-top:1px solid var(--line);font-size:.9rem;color:var(--muted);}` `.backlinks-inline ul{list-style:none;margin:6px 0 0;padding:0;display:flex;flex-wrap:wrap;gap:8px;}` `.backlinks-inline a{color:var(--crimson);font-weight:700;}`. Keep `GraphPanel`'s own backlinks block inside the widget (no behavior change there).
- WHERE:
  Layer `frontend`: `frontend/src/features/graph/GraphPanel.tsx` (add `onClose`, conditional mount), `frontend/src/app/AppShell.tsx` (mount `GraphPanel` only when `showGraph`, pass `pageGraph.backlinks` to `ReaderArticle`), `frontend/src/features/reader/ReaderArticle.tsx` (inline backlinks in `.article-tools`), `frontend/src/styles/global.css`.
  Tests: update `frontend/src/features/graph/GraphPanel.test.tsx` (close affordance), `frontend/src/features/reader/ReaderArticle.test.tsx` (inline backlinks render + empty state).
- WHY: Fandom has no relations graph; keeping it as a collapsible widget preserves the distinctive Obsidian feature without re-introducing the empty third column, while the inline "Что ссылается сюда" delivers the genuinely MediaWiki-equivalent backlinks affordance on every page.
- References: `frontend/src/features/graph/GraphPanel.tsx`, `frontend/src/api/client.ts` (`PageGraph`, `GraphNode`), periwiki:special/what_links_here.go (the "What links here" concept), `docs/aic.md` (H7).
- Backward compatibility: Yes (additive/parity-preserving change).
- Status: DONE.

### TODO ACK-036 (NEW): De-gutter auth/editor/moderation screens + responsive pass

- WHAT: Apply the same empty-space fix to the non-article full-screen views and finish the responsive pass. In `global.css`: change the shared rule `.auth-screen,.editor-workspace,.moderation-workspace{width:min(1080px,calc(100% - 32px));margin:18px auto 44px;}` (line ~545) to `{width:100%;max-width:1100px;margin:18px 0 44px;}` so these screens left-align inside the article column instead of centering with empty gutters (they now live in the same `.reader` middle track as articles). Verify the `@media (max-width:760px)` block still sets these to `width:calc(100% - 24px)` and the `.proposal-editor`/`.moderation-layout` single-column collapse still holds. Add responsive handling for the new chrome: `.global-bar{flex-wrap:wrap}` is undesirable — instead at `max-width:760px` collapse the global-bar search to a smaller `flex-basis` and stack the `.wiki-rail` above the content (the existing `.site-shell{display:block}` mobile rule already stacks the grid children, so ensure `.wiki-rail{border-right:none;border-bottom:1px solid var(--line)}` on mobile). Confirm no remaining `margin:... auto ...` centered content card exists outside the home cover. Do a final visual self-check: on a wide viewport the article text and infobox must reach near the right edge of the content track with only the page's right padding as margin.
- WHERE:
  Layer `frontend`: `frontend/src/styles/global.css` (lines ~545 shared card rule, ~1262/~1272 media queries, `.global-bar`/`.wiki-rail` responsive rules).
  Tests: Playwright `frontend/e2e/app-loads.spec.ts` and `frontend/e2e/propose-flow.spec.ts` / `frontend/e2e/moderation-flow.spec.ts` must still pass (the editor/moderation screens still render and submit).
- WHY: The auth/propose/moderation screens reproduced the same centered-card gutters; this finishes the "no empty space" goal across every view and makes the reskin coherent on small screens.
- References: `frontend/src/styles/global.css`, `frontend/e2e/`, `docs/aic.md` (Quality Goal 3).
- Backward compatibility: Yes (additive/parity-preserving change).
- Status: DONE.

### TODO ACK-037 (NEW): Main page as a regular, editable, proposable wiki page

- WHAT: Make the site's **main page an ordinary `pages` document** that is read, proposed, edited, and versioned exactly like any article — not a hardcoded shell (reference: `demo.peri.wiki/wiki/Main_Page` and the Terraria Fandom main page, which are normal editable pages). (1) Backend: add `MainPageSlug string` to `internal/config.go` (`WIKI_MAIN_PAGE_SLUG`, default e.g. `glavnaya`) and expose it to the SPA via a tiny public endpoint `GET /api/v1/wiki/site` returning `{ "main_page_slug": "...", "site_title": "..." }` (register on `wikiRoutes.Public` before `RegisterSPA`, honor the error-handler gotcha). Add a seed migration `migrations/mongodb/2026*_seed_main_page.json` that creates the main page + its first published revision (welcome markdown with a few `[[wikilinks]]`) so a fresh install has an editable home; author it with the inert **`system-author`** account id seeded by ACK-060 (not a baked credential; ACK-051 only neutered the old admins and did not create a system author). (2) Frontend: in `frontend/src/app/AppShell.tsx`, fetch `/site` on load and set `homeSlug` from `main_page_slug` (fall back to `sortedPages[0]` when unset); make the `/` route resolve to that slug and render it through the normal `ReaderArticle` so the **Читать / Править / История** tabs (ACK-033) and the propose→review→publish flow all operate on the main page. Show the cover hero (the ACK-033 `showCover` gate) on the main page. Keep `/` and `/pages/{main_page_slug}` as equivalent URLs. Add `getSite()` to `frontend/src/api/client.ts`.
- WHERE:
  Layer `handler`: `fandom/internal/config.go` (`MainPageSlug`), `fandom/internal/handlers/site.go` (new, `GET /api/v1/wiki/site`) or `pages.go`, `fandom/internal/handlers/routes.go`.
  Layer `frontend`: `fandom/frontend/src/api/client.ts` (`getSite`), `fandom/frontend/src/app/AppShell.tsx` (home → `main_page_slug`, `homeSlug`), `fandom/frontend/src/features/reader/ReaderArticle.tsx` (cover on main).
  Tests: `fandom/internal/handlers/site_test.go`; `frontend/src/app/AppShell.test.tsx` (/ renders main page via reader with Edit/History tabs).
  Swagger/docs: `fandom/.env.example` (+ `WIKI_MAIN_PAGE_SLUG`); `fandom/migrations/mongodb/2026*_seed_main_page.json`.
- WHY: Like MediaWiki/Fandom, the most-visited page must be ordinary editable content so contributors can propose changes to it; hardcoding the home blocks the editorial workflow on the main page.
- References: `demo.peri.wiki/wiki/Main_Page` and the Terraria Fandom main page (UX reference), `internal/domain/page/service.go` (`GetBySlug`), `internal/handlers/pages.go`, `frontend/src/app/AppShell.tsx` (`homeSlug`, `sortedPages[0]`), `docs/aic.md` (H3).
- Backward compatibility: Yes (additive; falls back to first page when `MainPageSlug` unset).
- Status: DONE.

---

## Phase 11 — Wiki features ported from periwiki (backend + UI)

> Each backend task MUST honor the seven conventions listed under "Design direction" above (error-handler gotcha,
> index+migration, service wiring, SPA route ordering, Russian collation, response envelope, derived-field publish path).

### TODO ACK-040 (NEW): Category taxonomy — model, extraction, indexes, and read API

- WHAT: Add **categories** to the content model and expose category browsing. Decision (from periwiki): categories are declared in **frontmatter** (`categories: [Лор, Война]` or a single `category:`), NOT inline `[[Category:X]]`. (1) Add `Categories []string` (bson `categories`, json `categories`, `validate:"dive,max=128"`) to BOTH `Page` (`internal/domain/page/entity.go`) and `PageRevision` (`internal/domain/page/revision.go`). (2) In `pkg/markdown/infobox.go` extend `isReservedMetadataKey` to also reserve `categories`/`category` (so they are not shown as infobox fact rows) and add a helper `func ExtractCategories(meta map[string]any) []string` that reads `Infobox.Metadata["categories"]` (a `[]any` or comma string) and `["category"]` (single), normalizing to a deduped trimmed `[]string` preserving order. (3) In `internal/domain/page/service.go` `PublishRevision`, after `markdown.Render`, set `revision.Categories = markdown.ExtractCategories(infobox.Metadata)`; when advancing the page, persist the same list onto `Page.Categories` (extend `revisionPageUpdate` in `internal/repository/revisions.go` to `$set` `categories`). (4) In `internal/repository/pages.go` add a **multikey index** `categories_1` to `EnsureIndexes` and a repo method `ListByCategory(ctx, name string, cursor PageCursor) ([]page.Page, error)` filtering `{categories: name}` reusing `pageFindOptions` + `pageRussianCollation`, and `ListCategories(ctx) ([]CategoryCount, error)` via an aggregation (`$unwind` `$categories` → `$group` count → `$sort` by `_id` with the ru collation) returning `{Name string; Count int}`. (5) Add a migration `migrations/mongodb/2026*_pages_categories_index.json` mirroring the multikey index. (6) Handlers in `internal/handlers/pages.go` (or new `internal/handlers/categories.go`): `GET /api/v1/wiki/categories` → `ListCategories` (envelope list of `{name,count}`); `GET /api/v1/wiki/categories/:name` → `ListByCategory` (paginated page summaries, same shape as `ListPages`). Register both on `wikiRoutes.Public` in `routes.go` before `RegisterSPA`. (7) Add `Categories []string` to `PageReadResponse` and the list summary DTO so the UI can read them. Honor the error-handler gotcha (write status, return nil).
- WHERE:
  Layer `domain`: `fandom/internal/domain/page/entity.go`, `fandom/internal/domain/page/revision.go`, `fandom/internal/domain/page/service.go` (`PublishRevision`).
  Layer `repository`: `fandom/internal/repository/pages.go` (`EnsureIndexes`, `ListByCategory`, `ListCategories`), `fandom/internal/repository/revisions.go` (`revisionPageUpdate`).
  Layer `handler`: `fandom/internal/handlers/categories.go` (new) or `pages.go`, `fandom/internal/handlers/routes.go`, `fandom/internal/handlers/pages.go` (`PageReadResponse.Categories`).
  Layer `domain` (markdown): `fandom/pkg/markdown/infobox.go` (`isReservedMetadataKey`, `ExtractCategories`).
  Tests: `fandom/pkg/markdown/infobox_test.go` (extraction), `fandom/internal/repository/pages_test.go` (`ListByCategory`/`ListCategories`), `fandom/internal/handlers/categories_test.go`.
  Swagger/docs: godoc on the category endpoints; `fandom/migrations/mongodb/2026*_pages_categories_index.json`.
- WHY: Categories are the core organizing principle of a fandom wiki (Персонажи, Локации, События); embedding `categories[]` with a Mongo multikey index is the simplest faithful port of periwiki's taxonomy and powers both the article footer (ACK-041) and the left-nav Категории browser.
- References: periwiki:docs/plans/2026-02-02-taxonomy-system-design.md (frontmatter categories, member listing = `find({categories:X})`, hybrid category page, `$graphLookup` for future hierarchy), `pkg/markdown/infobox.go` (`isReservedMetadataKey`, `Infobox.Metadata`), `internal/repository/pages.go` (`pageRussianCollation`, `pageFindOptions`, `EnsureIndexes`), `internal/domain/page/service.go` (`PublishRevision`), `docs/aic.md`.
- Backward compatibility: Yes (additive; pages without categories get an empty list).
- Status: DONE.

### TODO ACK-041 (NEW): Category UI — footer links, category index, and category pages

- WHAT: Surface categories in the SPA. (1) In `frontend/src/api/client.ts` add `categories?: string[]` to `PageSummary`/`PageRead`, add types `CategorySummary = { name: string; count: number }` and `CategoryPage = { name: string; pages: PageSummary[]; next_cursor?: string }`, and add client methods `listCategories(): Promise<CategorySummary[]>` (GET `/categories`) and `getCategory(name, query?): Promise<CategoryPage>` (GET `/categories/{name}`). (2) Wire the **categories footer** in `ReaderArticle.tsx` (region added in ACK-033) to render `page.categories` as links calling `onNavigateCategory(name)`. (3) Implement the routes stubbed in ACK-032: `{kind:'categories'}` (`/categories`) renders a `CategoryIndex` component listing all categories with counts (link each to its page); `{kind:'category', name}` (`/categories/:name`) renders a `CategoryView` component showing the category name as `<h1>` and its member pages as a list (reuse the page-list item styling), with "load more" via `next_cursor`. (4) Add `routePath`/`readRouteFromLocation` entries for `/categories` and `/categories/:name` (regex `^/categories/([^/]+)$`, `decodeURIComponent`). (5) Wire `SiteNav`'s `onCategories` to navigate to `/categories`.
- WHERE:
  Layer `frontend`: `frontend/src/api/client.ts` (types + `listCategories`/`getCategory`), `frontend/src/features/categories/CategoryIndex.tsx` + `CategoryView.tsx` (new), `frontend/src/app/AppShell.tsx` (routes `categories`/`category`, render new views, pass `onNavigateCategory`), `frontend/src/features/reader/ReaderArticle.tsx` (footer wiring), `frontend/src/features/chrome/SiteNav.tsx` (`onCategories`).
  Layer `handler`: n/a (consumes ACK-040).
  Tests: `frontend/src/features/categories/CategoryView.test.tsx` (renders members, load-more), update `frontend/src/app/AppShell.test.tsx` for the new routes.
- WHY: Categories are only useful if readers can see and browse them; the footer bar + a category index/page is the standard Fandom browsing path and completes the taxonomy feature.
- References: periwiki:docs/plans/2026-02-02-taxonomy-system-design.md (category page = intro + member list), `frontend/src/api/client.ts`, `frontend/src/app/AppShell.tsx`, `frontend/src/features/reader/ReaderArticle.tsx`, `docs/aic.md`.
- Backward compatibility: Yes (additive/parity-preserving change).
- Status: DONE.

### TODO ACK-042 (NEW): Revision-history read API (domain + repo already exist)

- WHAT: Expose the **already-implemented** revision history through HTTP — this is a handler-only addition. The domain (`internal/domain/page/service.go` `ListRevisions(ctx, pageID, cursor)` → `RevisionListResult{Revisions, NextCursor}` and `GetRevision(ctx, id)`) and repo (`internal/repository/revisions.go` `ListByPage`, indexes `page_id_1__id_1` and `page_id_1_published_at_-1`) exist but no route calls them. Add: (1) `GET /api/v1/wiki/pages/:slug/revisions` — resolve `:slug`→`pageID` via the page service `GetBySlug`/`GetPageBySlug`, then `ListRevisions`; respond with a list DTO `RevisionSummaryResponse { id; base_revision?; slug; title; summary?; published_by; published_at }` (do NOT include the full `markdown`/`rendered_html` in the list — keep it light) plus `next_cursor`. (2) `GET /api/v1/wiki/revisions/:id` — `GetRevision`; respond with a full DTO `RevisionReadResponse` including `markdown`, `rendered_html`, `headings`, `infobox`, `links`, `published_by`, `published_at` (reuse the existing `revisionPublishResponse` mapping in `internal/handlers/proposals.go` or extract a shared mapper). Register both on `wikiRoutes.Public` in `routes.go` before `RegisterSPA`, guarded by `if h.pageService != nil`. Honor the error-handler gotcha (write `pageError`-style status + return nil). Add a cursor parser mirroring `parsePageCursor`.
- WHERE:
  Layer `handler`: `fandom/internal/handlers/revisions.go` (new) or `pages.go`, `fandom/internal/handlers/routes.go` (register two public routes).
  Layer `domain`: n/a (reuses `page.Service.ListRevisions`/`GetRevision`).
  Layer `repository`: n/a (reuses `revisions.ListByPage`).
  Tests: `fandom/internal/handlers/revisions_test.go` (list by slug, get by id, not-found, cursor paging).
  Swagger/docs: godoc on the two endpoints.
- WHY: Append-only revision history is non-negotiable for a wiki (vandalism/mistake recovery); the storage is done, so this is a small, high-value handler task that unblocks the История tab (ACK-043).
- References: `internal/domain/page/service.go` (`ListRevisions` ~254, `GetRevision` ~280, `GetBySlug` ~173), `internal/repository/revisions.go` (`ListByPage` ~69, indexes), `internal/handlers/proposals.go` (`revisionPublishResponse`), `internal/handlers/pages.go` (`parsePageCursor`, `pageError`), periwiki:docs/plans/2026-02-02-old-revision-restore-design.md, `docs/aic.md`.
- Backward compatibility: Yes (additive/parity-preserving change).
- Status: DONE.

### TODO ACK-043 (NEW): Revision-history UI (История tab → list, view, diff)

- WHAT: Build the **История** view behind the tab added in ACK-033. (1) In `frontend/src/api/client.ts` add `RevisionSummary`/`RevisionRead` types and methods `listРevisions`→`listRevisions(slug, query?): Promise<{revisions: RevisionSummary[]; next_cursor?: string}>` (GET `/pages/{slug}/revisions`) and `getRevision(id): Promise<RevisionRead>` (GET `/revisions/{id}`). (2) Add `AppRoute` `{kind:'history'; slug:string; revisionID?:string}` mapped to `/pages/:slug/history` (and `/pages/:slug/history/:revisionID`); wire `ReaderArticle`'s `onHistory` to navigate there. (3) Create `frontend/src/features/history/RevisionHistory.tsx`: a list of revisions (published_at via `Intl.DateTimeFormat('ru')`, `published_by`, `summary`), each row links to view that revision (renders `RevisionRead.rendered_html` read-only in a `.note-body`, with a "это старая версия" banner) and offers "сравнить с текущей". (4) **Diff between revisions:** reuse the existing unified-diff renderer — extract `UnifiedDiffView` from `frontend/src/features/moderation/ModerationDashboard.tsx` into a shared `frontend/src/features/diff/UnifiedDiffView.tsx` (no behavior change; update the moderation import) and render a client-side line diff of two revisions' `markdown` (a small line-diff helper is acceptable; or call a future endpoint — keep it client-side for now). (5) Style reuses `.note`, `.note-body`, `.unified-diff`.
- WHERE:
  Layer `frontend`: `frontend/src/api/client.ts` (types + methods), `frontend/src/features/history/RevisionHistory.tsx` (new), `frontend/src/features/diff/UnifiedDiffView.tsx` (extracted shared), `frontend/src/features/moderation/ModerationDashboard.tsx` (import the shared diff view), `frontend/src/app/AppShell.tsx` (history routes + `onHistory` wiring).
  Layer `handler`: n/a (consumes ACK-042).
  Tests: `frontend/src/features/history/RevisionHistory.test.tsx` (lists revisions, opens a revision, shows old-version banner), keep moderation tests green after the diff-view extraction.
  Swagger/docs: n/a.
- WHY: The История tab gives readers/moderators the auditable change log and old-version viewing that defines a wiki; reusing the proven unified-diff view avoids duplicate diff code.
- References: `frontend/src/features/moderation/ModerationDashboard.tsx` (`UnifiedDiffView`), `frontend/src/api/client.ts`, `frontend/src/app/AppShell.tsx`, periwiki:docs/plans/2026-02-02-old-revision-restore-design.md, `docs/aic.md`.
- Backward compatibility: Yes (additive/parity-preserving change).
- Status: DONE.

### TODO ACK-044 (NEW): Redirects / aliases — model, resolution, one-hop + loop guard

- WHAT: Add MediaWiki-style **redirects** and **aliases**. Decisions (from periwiki): declared in frontmatter `redirect: Целевая_страница`; resolve **one hop only** (never follow chains); a redirect loop (target itself redirects back) serves the page with a banner instead of looping; `?redirect=no` suppresses the redirect. (1) Add `RedirectTarget string` (bson `redirect_target,omitempty`) and `Aliases []string` (bson `aliases,omitempty`) to `Page` (`internal/domain/page/entity.go`). (2) `pkg/markdown/infobox.go`: reserve `redirect` in `isReservedMetadataKey` (`aliases`/`alias` are already reserved) and add `func ExtractRouting(meta map[string]any) (redirect string, aliases []string)` reading `Metadata["redirect"]` (normalize to a slug via `NormalizeTarget`+`Slug`) and `Metadata["aliases"]`/`["alias"]`. (3) In `PublishRevision`, set these onto the page update (`$set redirect_target`, `$set aliases`) via `revisionPageUpdate`. (4) Repo `internal/repository/pages.go`: add a `GetBySlugOrAlias(ctx, slug) (Page, error)` that first matches `{slug}` then `{aliases: slug}`; add a **partial index** `redirect_target_1` `{partialFilterExpression:{redirect_target:{$exists:true}}}` and a sparse multikey index on `aliases` (non-unique to avoid collisions blocking publish; document the trade-off), plus a migration. (5) Domain `Service.GetBySlug`: after loading the page, if `RedirectTarget != ""` resolve **one hop** — load the target; if the target ALSO has a non-empty `RedirectTarget` (loop/double-redirect) do NOT follow, return the original page flagged as a loop. Return a small result struct `ResolvedPage{ Page; Revision; RedirectedFrom string; RedirectLoop bool }` (or add fields to the existing read result). (6) Handler `GetPage` in `internal/handlers/pages.go`: accept `?redirect=no` (when present, skip resolution and serve the literal slug). When a redirect resolves, return **200** with the target page plus `redirected_from: <original slug>` in `PageReadResponse` (the SPA performs the address-bar update — avoids a server 301 that the SPA router doesn't expect); when `RedirectLoop`, return the page with `redirect_loop: true`. Honor the error-handler gotcha.
- WHERE:
  Layer `domain`: `fandom/internal/domain/page/entity.go` (fields), `fandom/internal/domain/page/service.go` (`GetBySlug` one-hop resolution, result struct), `fandom/pkg/markdown/infobox.go` (`isReservedMetadataKey`, `ExtractRouting`).
  Layer `repository`: `fandom/internal/repository/pages.go` (`GetBySlugOrAlias`, partial+sparse indexes, `EnsureIndexes`), `fandom/internal/repository/revisions.go` (`revisionPageUpdate` sets redirect/aliases).
  Layer `handler`: `fandom/internal/handlers/pages.go` (`GetPage` `?redirect=no`, `redirected_from`/`redirect_loop` in DTO).
  Tests: `fandom/pkg/markdown/infobox_test.go`, `fandom/internal/domain/page/service_test.go` (one-hop, loop, alias), `fandom/internal/handlers/pages_test.go` (`?redirect=no`, redirected_from).
  Swagger/docs: godoc; `fandom/migrations/mongodb/2026*_pages_redirect_alias_index.json`.
- WHY: Redirects/aliases handle misspellings, renames, and "Аккардион"↔"Akkardion"-style aliases; the one-hop + loop-guard rules are periwiki's exact, battle-tested decisions and avoid the classic infinite-redirect bug. Returning a 200 + `redirected_from` (not a 301) keeps the SPA router simple.
- References: periwiki:docs/plans/alias-redirect-design.md (frontmatter `redirect`, one-hop, `?redirect=no`, loop → 200 + banner, double-redirect warning, partial index), `internal/domain/page/service.go` (`GetBySlug`), `internal/repository/pages.go` (`GetPageBySlug`, `EnsureIndexes`), `pkg/markdown/slug.go` (`Slug`, `normalizeTarget`), `docs/aic.md`.
- Backward compatibility: Yes (pages without `redirect`/`aliases` behave exactly as today).
- Status: DONE.

### TODO ACK-045 (NEW): Redirect UI — follow target + "Перенаправлено с …" banner

- WHAT: Make the reader honor redirects. (1) In `frontend/src/api/client.ts` add `redirected_from?: string` and `redirect_loop?: boolean` to `PageRead`. (2) In `AppShell.tsx`/`ReaderArticle.tsx`, when a fetched page has `redirected_from`, update the address bar to the resolved slug (`window.history.replaceState` to `/pages/{resolvedSlug}`) and render a `.redirect-banner` "Перенаправлено с **{redirected_from}**" with a link that re-requests the original slug with `?redirect=no` (so the user can reach the literal redirect page). When `redirect_loop` is true, render a warning banner "Эта страница образует цикл перенаправлений." and show the page content as-is. (3) Add a `redirectNo?: boolean` option to `wikiApiClient.getPage(slug, { redirectNo })` that appends `?redirect=no`. (4) CSS `.redirect-banner{margin:8px 0;padding:8px 12px;border:1px solid var(--gold);border-radius:6px;background:#fff;color:var(--muted);font-size:.9rem;}` `.redirect-banner.is-loop{border-color:var(--crimson);color:var(--crimson);}`.
- WHERE:
  Layer `frontend`: `frontend/src/api/client.ts` (`PageRead` fields + `getPage` option), `frontend/src/app/AppShell.tsx` (address-bar replace on redirect), `frontend/src/features/reader/ReaderArticle.tsx` (banner), `frontend/src/styles/global.css`.
  Layer `handler`: n/a (consumes ACK-044).
  Tests: `frontend/src/features/reader/ReaderArticle.test.tsx` (banner on `redirected_from`, loop banner).
  Swagger/docs: n/a.
- WHY: Redirects are invisible without the reader following them and showing the standard "redirected from" affordance; the loop banner surfaces the guarded edge case to editors.
- References: periwiki:docs/plans/alias-redirect-design.md, `frontend/src/api/client.ts`, `frontend/src/app/AppShell.tsx`, `frontend/src/features/reader/ReaderArticle.tsx`, `docs/aic.md`.
- Backward compatibility: Yes (additive/parity-preserving change).
- Status: DONE.

### TODO ACK-046 (NEW): HTTP caching — no-store on writes, ETag/304 on page reads

- WHAT: Add periwiki's tiered HTTP caching. **Tier 3 (uncacheable):** add a tiny middleware that sets `Cache-Control: no-store` and attach it to the `Proposals`, `Moderation`, `Admin`, and `/auth` groups in `internal/handlers/middleware.go`/`routes.go` (safe blanket since these never cache). **Tier 2 (conditional) on `GET /api/v1/wiki/pages/:slug`:** in `internal/handlers/pages.go` `GetPage`, after resolving the page+current revision but BEFORE serializing the body, compute a **weak ETag** from the revision identity (`W/"<page.current_revision>"`) and a `Last-Modified` from `revision.PublishedAt` (RFC1123). Read `If-None-Match`/`If-Modified-Since`; if the ETag matches (or not-modified since), `c.Set` the validators + `Cache-Control: public, no-cache` and `return c.SendStatus(fiber.StatusNotModified)` (304) WITHOUT serializing — this is the CPU short-circuit. Otherwise set the same validators + `Cache-Control: public, no-cache` and return the JSON as today. Do the same lightweight treatment for `GET /api/v1/wiki/pages/:slug/revisions/:id` reads if cheap (a revision is immutable → `Cache-Control: public, max-age=86400` Tier 1). Keep this **per-handler** (not a global middleware) because the validator depends on fetched data — exactly as periwiki notes. Ensure it coexists with the global `registerJSONErrorHandler` (return nil paths only) and the IP rate limiter (caching does not bypass it).
- WHERE:
  Layer `handler`: `fandom/internal/handlers/middleware.go` (a `noStore` middleware + attach to write groups), `fandom/internal/handlers/routes.go` (attach `noStore` to `/auth` group), `fandom/internal/handlers/pages.go` (`GetPage` ETag/Last-Modified/304; revision read max-age).
  Layer `domain`/`repository`: n/a (uses existing `current_revision` + `PublishedAt`).
  Tests: `fandom/internal/handlers/pages_test.go` (304 on matching `If-None-Match`; 200 + ETag otherwise), `fandom/internal/handlers/scope_routes_test.go` or a small test asserting `no-store` on a write route.
  Swagger/docs: godoc note on caching behavior.
- WHY: Read performance for public traffic is AIC Quality Goal 3; the ETag 304 short-circuit (skip serialization on revalidation) and `no-store` on mutations are periwiki's exact, low-effort wins, and `current_revision` is a perfect immutable validator. (Full Tier-1 `max-age` for `?revision=` and asset fingerprinting can come later.)
- References: periwiki:docs/plans/2026-02-28-http-caching-design.md (3 tiers, weak ETag from revision hash, 304 short-circuit, per-handler not middleware, `no-store` on auth/admin), `internal/handlers/pages.go` (`GetPage`, `pageReadResponse`), `internal/handlers/middleware.go` (`newWikiRouteGroups`), `internal/domain/page/revision.go` (`PublishedAt`), `docs/aic.md` (Quality Goal 3).
- Backward compatibility: Yes (additive headers; bodies unchanged on 200).
- Status: DONE.

### TODO ACK-047 (NEW): Auto-generated "Relevant links" table (from backlinks + graph)

- WHAT: Render an **auto-generated "Relevant links" / "Связанные страницы" table** on every page, computed from the link graph — **no manual authoring**. The relevance set is derived from the page's **backlinks** (inbound "what links here") merged with its **outbound** links: rank **mutual** links (both inbound and outbound) first, then inbound-only (pure backlinks), then by inbound count, then Russian-collated title; exclude `missing`/`stub` nodes (no real target); cap at a constant (e.g. 24). **It is dynamic by nature** — backlinks change whenever other pages link in — so it is **computed at read time from the graph and NOT baked into the immutable revision HTML** (that would go stale). (1) Backend: add `RelevantLinks(ctx, slug string, limit int) ([]Node, error)` to `internal/domain/graph/service.go`, reusing the existing `buildGraph` output (`Adjacency` for outbound, `Backlinks` for inbound, `nodeIDFromPage`/node lookup); add a `Relevant []Node` field to the existing `Neighborhood` struct and populate it in `Service.Neighborhood` so it ships with the data the SPA **already fetches** via `GET /api/v1/wiki/pages/:slug/graph` — **no new endpoint, no extra round-trip, no extra per-read cost** beyond the existing neighborhood call. (Honor the error-handler gotcha for any handler-facing change; the graph handler already returns `nil` after writing.) (2) Frontend: add `relevant: GraphNode[]` to the `PageGraph` type in `frontend/src/api/client.ts`; in `frontend/src/features/reader/ReaderArticle.tsx` render `pageGraph.relevant` as a Fandom navbox-style `<table className="rel-links">` (columns: **Страница** + a relation marker such as ↔ mutual / ← ссылается сюда, derived from inbound/outbound membership) in the article footer/meta area; each row navigates via `onNavigate(node.slug)`; hide the table when empty. This **supersedes/upgrades the compact inline backlinks list** from ACK-035 into the ranked table (keep one presentation, not two). (3) Style `.rel-links` in `frontend/src/styles/global.css`: full-width bordered table, `var(--panel)` header row, `var(--crimson)` links, `var(--line)` borders — preserving the `Костя` tokens. No `pkg/markdown` change and no bluemonday change (the table is React-rendered from JSON graph data, not injected HTML). Inline `[[wikilinks]]` are unchanged.
- WHERE:
  Layer `domain`: `fandom/internal/domain/graph/service.go` (`RelevantLinks`, `Neighborhood.Relevant`, populate in `Neighborhood`).
  Layer `handler`: `fandom/internal/handlers/graph.go` (the `PageGraphResponse`/`Neighborhood` alias surfaces `relevant` automatically; add the json mapping/DTO field if a separate response struct is used).
  Layer `frontend`: `fandom/frontend/src/api/client.ts` (`PageGraph.relevant`), `fandom/frontend/src/features/reader/ReaderArticle.tsx` (render the table; replace the ACK-035 inline list), `fandom/frontend/src/styles/global.css` (`.rel-links`).
  Tests: `fandom/internal/domain/graph/service_test.go` (ranking order: mutual → backlinks → by inbound count; missing/stub excluded; limit honored; empty when isolated), `fandom/frontend/src/features/reader/ReaderArticle.test.tsx` (table renders rows + relation markers, hidden when empty).
  Swagger/docs: godoc on `RelevantLinks`; a one-line note in `fandom/README.md`.
- WHY: The owner wants a table of relevant links **auto-generated from backlinks**, not hand-maintained. Computing it from the existing link graph keeps it always-current with zero author effort, and folding it into the neighborhood response the reader already loads avoids endpoint sprawl and extra round-trips (KISS). Keeping it read-time (not in stored HTML) is required because backlinks change as other pages are published.
- References: `internal/domain/graph/service.go` (`buildGraph` ~130, `Neighborhood` ~78, `Backlinks`/`Adjacency`, `nodeIDFromPage`), `internal/handlers/graph.go` (`GetPageGraph`, `PageGraphResponse`), `frontend/src/api/client.ts` (`PageGraph`, `GraphNode`), `frontend/src/features/reader/ReaderArticle.tsx`, ACK-014 (link-graph API), ACK-035 (inline backlinks it upgrades), `docs/aic.md` (H7, Functional Overview — backlinks).
- Backward compatibility: Yes (additive `relevant` field + UI table; pages with no backlinks hide the table).
- Status: DONE.

---

## Phase 12 — Multi-language wiki support (carried over from the prior plan)

> These two blocks carry over the previous multi-language plan and remain `TODO`, with corrected Wikipedia-style
> semantics: changing language changes the UI and the active content language; page existence is scoped by language;
> translation links are shown only for localized pages with published content in the target language; and there is no
> automatic fallback from Ukrainian/English/etc. to Russian content. If `/uk/...` is opened and only the Russian page
> exists, the Ukrainian page is shown as missing/stub and can receive a normal translation proposal.

### TODO ACK-027 (NEW): Language-aware page model and routing

- WHAT: Add first-class language support to pages and revisions with Wikipedia-style content semantics. Store `language` (BCP-47, default `ru`) and a shared `translation_group` key so `ru/akkardion`, `uk/akordion`, `en/ackordion`, etc. are separate localized pages linked as translations of the same concept. Make slug uniqueness scoped by language, add indexes for `{language, slug}` and `{translation_group, language}`, expose language-aware public routes with an **explicit, mandatory language prefix** `/api/v1/wiki/{lang}/pages/{slug}` for `lang ∈ {en,uk,ru}` as the **only** canonical content URLs — **do NOT** preserve the old unprefixed Russian routes (the wiki is pre-launch; breaking legacy URLs is accepted per ADR-0003, so no default-language alias and no redirect are required). Also language-scope the full-graph read (`GET /api/v1/wiki/graph` gains an optional `?lang=` filter) so the Phase 15 map can render one content language at a time. A page lookup MUST NOT fall back to another language: if `uk/foo` does not exist but `ru/foo` or another page in the translation group exists, return the normal missing/stub response for `uk/foo` so a contributor can propose the Ukrainian translation. Expose translation availability on page reads as a list/map of localized pages with published current revisions only; do not include languages without a page or with only a missing/stub placeholder. Publishing a translation uses the same propose→moderator approve path and writes derived fields for that language's revision only.
- WHERE:
  Layer `domain`: `fandom/internal/domain/page/{entity.go,revision.go,service.go}`.
  Layer `repository`: `fandom/internal/repository/{pages.go,revisions.go}` plus Mongo indexes/migrations.
  Layer `handler`: `fandom/internal/handlers/pages.go`, `fandom/internal/handlers/routes.go`.
  Tests: page/revision repository tests for language-scoped uniqueness and translation-group lookup; handler tests for default-language compatibility, explicit-language lookup, no cross-language fallback, and missing-language proposal targets.
  Swagger/docs: `fandom/docs/aic.md` language model notes.
- WHY: Translations should not be duplicate unrelated articles, but readers must never see Russian content silently substituted for a missing Ukrainian/English/etc. page. Language-scoped pages plus translation groups make real translation work visible; explicit `/{lang}/` URLs are clear, cacheable, and shareable per language (ADR-0003).
- References: `docs/adr/0003-language-url-scheme-and-english-base.md`, `docs/aic.md`, `fandom/pkg/markdown/slug.go`, `CONTEXT.md` (Language).
- Backward compatibility: Yes (additive language model; pre-launch, legacy unprefixed URLs intentionally dropped per ADR-0003).
- Status: DONE.

### TODO ACK-028 (NEW): Localized UI, language switcher, and proposal workflow

- WHAT: Add frontend language selection and translation navigation. **The base/source UI locale is English** (per ADR-0003): the UI defaults to English, `en` is the source-of-truth dictionary, and `uk`/`ru` are translations — the i18n machinery, English-default, hardcoded-string extraction, and the UI switcher are built in **ACK-080/081/082** (this block's UI-string concerns are satisfied by those). Keep UI strings in locale dictionaries and let the user switch the **UI** locale from the global bar (ACK-082); **content** language is chosen by navigating `/{lang}/...` (independent of UI locale). Reader pages show language links only for translations returned by the backend for the current page's translation group; hide languages that have no published corresponding page. If the user manually opens a missing localized URL (for example `/uk/pages/foo` while only Russian exists), render the normal missing-page/proposal state for Ukrainian instead of navigating to or displaying the Russian page. Proposal creation must carry target `language` and `translation_group` so "create translation" starts a proposal for the missing localized page; moderation must display language/translation-group context. Search/list/category views filter by the active content language, while page cards may surface available translation badges/links for existing translations only.
- WHERE:
  Layer `frontend`: `fandom/frontend/src/app`, `fandom/frontend/src/features/{reader,search,propose,moderation,auth}`, `fandom/frontend/src/i18n`.
  Layer `handler`: proposal DTOs and moderation responses include language and translation group.
  Layer `domain`: proposal entity/service includes target language.
  Tests: frontend route tests for language switcher, hidden unavailable translations, explicit missing localized route behavior, and proposal tests for missing translation creation.
  Swagger/docs: README usage notes for default language and translation workflow.
- WHY: Multi-language support must be visible and ergonomic for readers and contributors: switching language should reveal real localized pages when they exist, and missing localized pages should invite translation proposals instead of masking the gap with another language's content.
- References: `docs/adr/0003-language-url-scheme-and-english-base.md`, ACK-080/081/082 (i18n machinery), Wikipedia language links and Terraria Fandom language links as UX references; `docs/aic.md`, `CONTEXT.md` (Language).
- Backward compatibility: Yes (additive; UI defaults to English per ADR-0003, with ru/uk available).
- Status: DONE.

---

## Phase 13 — Configuration hygiene & de-duplication (audited hard-codes — lower severity)

> The remaining audited hard-codes: non-secret literals that should be config or shared constants. Placed after the
> reskin/features so they do not preempt the owner's priorities. The Russian UI-string surface (13 files) is the i18n
> concern handled by ACK-028 and is deliberately NOT duplicated here.

### TODO ACK-053 (NEW): Extract cross-product & operational literals to `WIKI_` config

- WHAT: Move hard-coded cross-product/operational literals (inherited from the InsideGallery platform) into `WIKI_` env config. (1) **CORS:** `pkg/middlewares/security.go` `DefaultCORSOrigins` (lines ~11-16) is an `inside.gallery` allowlist used as the fallback because `internal/handlers/middleware.go:21` calls `NewCORS(nil)` — this wiki cannot override it. Add `CORSOrigins []string` (`WIKI_CORS_ORIGINS`, comma-separated) to `internal/config.go`, thread it through `useGlobalMiddleware` so `NewCORS(cfg.CORSOrigins)` is used; keep the gallery list only as a commented example in `.env.example`. (2) **JWT identity:** `pkg/middlewares/claims.go` `JWTIssuer="inside.gallery"` (~22) and the email audience (~25) → `WIKI_JWT_ISSUER` / `WIKI_JWT_AUDIENCE`, threaded into `IssueEmailJWT` and verification. (3) **JWT TTL:** `EmailTokenDuration=8h` (~37) → `WIKI_JWT_TTL` (the wiki uses only the email token). (4) **publicBaseURL require:** `internal/handlers/routes.go:54` bakes `publicBaseURL:"http://localhost:8080"` into `handlers.New` (overwritten by `SetPublicBaseURL` but a footgun) — initialize it empty and treat unset as a startup error in `InitRoutes`. (5) **Rate limits (optional):** promote `proposalSubmitIPMax`/`proposalSubmitIPWindow` (`routes.go:18-19`) and `DefaultIPMax`/`AuthIPMax`/`AuthIPWindow` (`pkg/middlewares/rate_limit.go`) to `WIKI_RATE_*` so anti-abuse limits change without a rebuild. Keep current values as documented defaults. Honor the error-handler gotcha for handler-facing changes.
- WHERE:
  Layer `handler`: `fandom/internal/config.go` (`CORSOrigins`, `JWTIssuer`, `JWTAudience`, `JWTTTL`, rate-limit fields), `fandom/internal/handlers/middleware.go` (`NewCORS(cfg.CORSOrigins)`), `fandom/internal/handlers/routes.go` (publicBaseURL require, rate-limit wiring).
  Layer `repository`: n/a.
  Layer `domain`: `fandom/pkg/middlewares/claims.go` (issuer/audience/TTL as params), `fandom/pkg/middlewares/security.go` (drop hardcoded-default reliance), `fandom/pkg/middlewares/rate_limit.go`.
  Tests: `fandom/internal/config_test.go` (new env parsed), a CORS test asserting configured origins win.
  Swagger/docs: `fandom/.env.example` (+ `WIKI_CORS_ORIGINS` / `WIKI_JWT_ISSUER` / `WIKI_JWT_AUDIENCE` / `WIKI_JWT_TTL` / `WIKI_RATE_*`).
- WHY: The service currently inherits another product's CORS allowlist and JWT issuer with no override, and a compile-time 8 h token TTL; a distinct service must own these as per-env config (and the publicBaseURL localhost default is a prod footgun).
- References: `pkg/middlewares/security.go:11-16`, `pkg/middlewares/claims.go:22-40`, `internal/handlers/middleware.go:21`, `internal/handlers/routes.go:18-19,54`, `pkg/middlewares/rate_limit.go:13-40`, `docs/aic.md` (H4, H5, R8).
- Backward compatibility: Yes (env-driven with current values as defaults).
- Status: DONE.

### TODO ACK-054 (NEW): De-duplicate shared literals + delete inherited dead code

- WHAT: Collapse duplicated literals into single sources and remove gallery-platform cruft (verify each removal with `grep` first). (1) `serviceName="fandom-wiki"` is defined twice — `internal/app/runtime.go:29` and `cmd/wiki/main.go:15`; extract one exported const (e.g. `wiki.ServiceName`) imported by both. (2) The 10 MB cap is duplicated as `maxMediaSize=10<<20` (`internal/handlers/media.go:23`) and `importMaxMediaSize=10<<20` (`cmd/import/main.go:38`), and the "10 MB"/MIME-allowlist error strings are duplicated (`media.go:94`, `cmd/import/main.go:645,680`) — extract one exported `MaxMediaSize` const + a shared MIME allowlist/error in the `domain/page` (or a small `media`) package, and build the human message from the const. (3) The wiki scope path-prefixes in `internal/domain/account/roles.go:18-23` duplicate the route group prefixes in `internal/handlers/middleware.go:33-41`; introduce one shared `wikiAPIPrefix="/api/v1/wiki"` const feeding both so routes and seeded scopes cannot drift (the seed migration `202604190001_seed_rbac_roles.json` stays as seed data). (4) Delete inherited dead code after a grep proves it is unreferenced in the wiki: the legacy `/v1/art/dashboard/seller/` scope-bypass in `pkg/middlewares/scope_auth.go:79-94` (`allowLegacySellerOnboarding`), the unused `ScanIPMax`/`ChallengePolling*`/`NFCTokenDuration`/`ArtTokenDuration` consts (`rate_limit.go`/`claims.go`), and the gallery role set in `pkg/storage/models/role.go` (owner/artist/gallery/art-expert). (5) `cmd/import/main.go:36` `defaultPublishedByID="66f0…0001"` magic ObjectID → require the `-published-by` flag (no default) or document it as a seed sentinel. Run `go build ./... && go test ./... && golangci-lint run` after the removals.
- WHERE:
  Layer `handler`: `fandom/internal/app/runtime.go`, `fandom/cmd/wiki/main.go` (`ServiceName`), `fandom/internal/handlers/media.go`, `fandom/cmd/import/main.go` (`MaxMediaSize`/MIME), `fandom/internal/handlers/middleware.go` + `fandom/internal/domain/account/roles.go` (`wikiAPIPrefix`).
  Layer `domain`: `fandom/pkg/middlewares/scope_auth.go`, `fandom/pkg/middlewares/rate_limit.go`, `fandom/pkg/middlewares/claims.go`, `fandom/pkg/storage/models/role.go` (delete dead consts/roles).
  Tests: existing tests must pass; remove tests covering deleted code.
  Swagger/docs: note in `fandom/pkg/PROVENANCE.md` that copied middlewares were trimmed of gallery-only code.
- WHY: Duplicated literals drift (the `artworks` vs `wiki-media` bucket bug in ACK-050 is exactly this class), and the inherited inside.gallery seller/NFC/art code is dead weight and an unnecessary authz surface in a wiki — removing it shrinks the attack surface and maintenance load (KISS).
- References: `internal/app/runtime.go:29`, `cmd/wiki/main.go:15`, `internal/handlers/media.go:23,94`, `cmd/import/main.go:36,38,645,680`, `internal/domain/account/roles.go:18-23`, `internal/handlers/middleware.go:33-41`, `pkg/middlewares/scope_auth.go:79-94`, `pkg/middlewares/rate_limit.go:13-40`, `pkg/storage/models/role.go`, `docs/aic.md` (KISS).
- Backward compatibility: Yes (behavior-preserving dedupe + removal of unreachable code; verified by grep + tests).
- Status: DONE.

### TODO ACK-055 (NEW): Frontend central config module (`frontend/src/config.ts`)

- WHAT: Replace scattered frontend literals with one config module. Create `frontend/src/config.ts` exporting: `API = { wikiBase, authBase }` reading `import.meta.env.VITE_API_BASE` with the current literals as fallback (`/api/v1/wiki`, `/api/v1/auth`); `STORAGE_KEYS = { authToken:'ackordion_auth_token', authAccount:'ackordion_auth_account', pendingProposals:'ackordion_pending_proposals' }`; `SITE = { title:'BLACK HORIZON 1908', brandPrimary:'BLACK HORIZON', brandSecondary:'1908' }`; `ASSETS = { storyCover }`; `LIMITS = { pageLimit:100, proposalLimit:50, maxStoredProposals:12, titleMaxLength:512 }`; `GRAPH = { size:300, knownRadius:90, missingRadius:126 }`; `ROLES = { moderator:'moderator', superadmin:'superadmin' }`; `SCOPES = { adminOwnership:'admin' }`. Replace the duplicated base-URL literals in `api/client.ts:136`, `features/propose/api.ts:50`, `features/moderation/api.ts:72`, `features/auth/api.ts:67` and the derived paths in `features/moderation/permissions.ts:3-4` with `API.*`; the storage keys in `features/auth/AuthContext.tsx:6-7` and `features/propose/pendingProposals.ts:5-6` with `STORAGE_KEYS`/`LIMITS`; the brand/title literals in `app/AppShell.tsx:163`, `features/reader/ReaderArticle.tsx:30`, `features/search/PageListSidebar.tsx:45,55-56` (and the ACK-030 `TopBar`) with `SITE`; the magic numbers (`pageLimit`, `proposalLimit`, `maxStoredProposals`, graph geometry, `maxLength={512}`) with `LIMITS`/`GRAPH`; the role/scope sets in `permissions.ts:5,36` with `ROLES`/`SCOPES`. **Relocate the cover asset** out of the prototype folder: copy `Костя/assets/story-cover.png` → `frontend/src/assets/story-cover.png` and import it in `config.ts` (`new URL('./assets/story-cover.png', import.meta.url)`), removing the fragile `../../../Костя/...` path at `app/AppShell.tsx:16`. **Fix the latent bug** at `features/reader/ReaderArticle.tsx:373`: `pageStatus()` returns the site title as a fallback "status" — return an empty/stub kicker instead and source the title from `SITE.title`. Do NOT route Russian UI strings through `config.ts` (that is ACK-028's i18n surface).
- WHERE:
  Layer `frontend`: `fandom/frontend/src/config.ts` (new), `fandom/frontend/src/assets/story-cover.png` (relocated), and edits to `api/client.ts`, `features/propose/api.ts`, `features/moderation/api.ts`, `features/auth/api.ts`, `features/moderation/permissions.ts`, `features/auth/AuthContext.tsx`, `features/propose/pendingProposals.ts`, `app/AppShell.tsx`, `features/reader/ReaderArticle.tsx`, `features/search/PageListSidebar.tsx`.
  Tests: a `frontend/src/config.test.ts` smoke test; update existing tests for the moved constants; `npm run build` must resolve the relocated asset.
  Swagger/docs: a `VITE_API_BASE` note in `fandom/frontend` env docs / README.
- WHY: The API base is duplicated 4× and not deploy-configurable; storage keys, brand, limits, and graph geometry are scattered; the cover asset reaches outside `frontend/` into the prototype folder (build-fragile). One config module makes the SPA deploy-configurable and removes the drift, and fixes the `pageStatus` bug surfaced by the audit.
- References: `frontend/src/api/client.ts:136`, `features/propose/api.ts:50`, `features/moderation/api.ts:72`, `features/auth/api.ts:67`, `features/moderation/permissions.ts:3-5,36`, `features/auth/AuthContext.tsx:6-7`, `features/propose/pendingProposals.ts:5-6`, `app/AppShell.tsx:16-17,163`, `features/reader/ReaderArticle.tsx:30,373`, `features/search/PageListSidebar.tsx:45,55-56`, ACK-028 (i18n), `docs/aic.md`.
- Backward compatibility: Yes (values preserved as fallbacks; behavior unchanged).
- Status: DONE.

---

## Phase 14 — Architecture & integrity gaps (review 2026-06-27)

> Findings from an MDCA/KISS architecture review of the live tree. The codebase is fundamentally sound — dependency
> direction is clean (no domain package imports Fiber/Mongo/net/http/minio), ports are defined in the domain and
> implemented by `internal/repository`, there are no `util/common/manager` layers, and the importer reuses the same
> `page.Service.PublishRevision` write path as the website (so Phase 11's new derived fields flow to imported content
> for free). These blocks close the few real gaps the review found. They are placed after the owner-priority reskin
> and features, and are additive/behavior-preserving.

### TODO ACK-061 (NEW): Enforce the dependency-direction rule with a linter (not convention only)

- WHAT: Make the MDCA dependency rule machine-checked instead of convention-only. Today `.golangci.yml` enables `forbidigo`/`goimports` etc. but **nothing forbids the domain from importing infrastructure** — the clean import direction is maintained by hand. Add a `depguard` rule set to `.golangci.yml` (it is already a golangci-lint built-in, no new tool): (1) deny any import of `github.com/gofiber/*`, `go.mongodb.org/*`, `github.com/minio/*`, `net/http`, and `github.com/InsideGallery/fandom/internal/repository` **from files under** `internal/domain/...`; (2) deny `internal/handlers` from importing `internal/repository` directly (handlers go through domain services); (3) deny `pkg/...` (the framework-light copied packages + markdown/diff) from importing `internal/...`. Keep the rules as an allow/deny list keyed by path prefix. Run `golangci-lint run ./...` to prove the current tree passes, and confirm the CI workflow (`.github/workflows/ci.yml`, the `golangci-lint-action@v7` step) picks up the new config so a future violation fails the build. Do not change any production code — this is a guardrail only.
- WHERE:
  Layer `handler`: n/a (lint config only).
  Layer `repository`: n/a.
  Layer `domain`: n/a (the rule protects it; no code change).
  Tests: `fandom/.golangci.yml` (depguard rules); `fandom/.github/workflows/ci.yml` (verify the lint step runs the rules); a deliberate throwaway import test is **not** required — the green run on the existing tree is the assertion.
  Swagger/docs: a one-line note in `fandom/CLAUDE.md` §4 that the dependency direction is now linter-enforced.
- WHY: MDCA explicitly says "enforce with package-import linters (`go-arch-lint`, `depguard`) where possible." The architecture's central invariant (imports flow inward, domain is infra-free) is currently protected only by reviewer discipline; one careless `import "go.mongodb.org/..."` in a domain file would pass CI today. Encoding it in `depguard` is the cheapest durable guarantee and matches the house standard.
- References: `.golangci.yml`, `.github/workflows/ci.yml`, `internal/domain/`, `docs/aic.md` (Quality Goal 1), `frogoai:mdca.md` (The Dependency Rule, "Enforce with package-import linters").
- Backward compatibility: Yes (lint-only guardrail; current tree already complies).
- Status: DONE.

### TODO ACK-062 (NEW): Stop sharing `pkg/markdown` types as both persistence fields and transport DTOs

- WHAT: Close the one genuine DTO/model-separation violation the review found. The goldmark output types `markdown.Link` / `markdown.Heading` / `markdown.Infobox` (`pkg/markdown/{wikilink.go,render.go,infobox.go}`, **`json` tags only**) are embedded simultaneously into (a) the persistence model `PageRevision` (`internal/domain/page/revision.go:25-27`, with field-level `bson` tags) **and** (b) the transport DTOs `PageReadResponse`/`RevisionPublishResponse` (`internal/handlers/pages.go:42-44`, `proposals.go:61-63`). One `pkg` type is thus the DB document shape *and* the public API shape, coupling storage to transport through a helper package. Separately, `graph.PageLinks` (`internal/domain/graph/service.go:18-24`) is a **bson-tagged Mongo projection living inside the domain package**, decoded directly by `repository/pages.go` `decodePageLinks` — the domain owns a persistence layout. Fix, **preserving the current JSON and BSON wire/document shapes exactly** (additive, no data migration): (1) introduce explicit storage structs in `internal/domain/page` (or a small persistence type) for the stored derived fields with their own `bson` tags, and explicit response DTO structs in `internal/handlers` (or `internal/dto`) with `json` tags, and map `markdown.*` → storage at `PublishRevision` and storage → DTO at the handler boundary; (2) move the bson-tagged projection out of `domain/graph` into a `repository`-owned struct, leaving the graph port returning a clean tag-free domain value. Keep `markdown.Render`'s 4-value signature unchanged (CLAUDE.md §5.9). Verify byte-for-byte identical JSON via the existing handler tests and identical BSON via a round-trip repository test before/after.
- WHERE:
  Layer `domain`: `fandom/internal/domain/page/revision.go` (storage structs for `links`/`headings`/`infobox`), `fandom/internal/domain/page/service.go` (`PublishRevision` maps `markdown.*` → storage), `fandom/internal/domain/graph/service.go` (port returns tag-free `PageLinks`).
  Layer `repository`: `fandom/internal/repository/pages.go` (`decodePageLinks` + its own bson projection struct), `fandom/internal/repository/revisions.go` (decode/encode of the new storage shape).
  Layer `handler`: `fandom/internal/handlers/pages.go` (`PageReadResponse` DTO mapping), `fandom/internal/handlers/proposals.go` (`RevisionPublishResponse` DTO mapping).
  Tests: `fandom/internal/handlers/pages_test.go`/`proposals_test.go` (JSON shape unchanged), `fandom/internal/repository/revisions_test.go`/`pages_test.go` (BSON round-trip unchanged), `fandom/internal/domain/graph/service_test.go`.
  Swagger/docs: none (shapes unchanged); optional godoc on the new mapper.
- WHY: MDCA's core rule is "DTOs and models are separate types, even when fields look identical" — reusing a single `json`-tagged `pkg` type as the stored field *and* the API payload means a change to `markdown.Link`'s JSON silently alters both the database documents and the public contract. Decoupling at the boundary (with shapes preserved) restores the separation and removes the domain's ownership of a Mongo projection layout. **KISS caveat for the executor:** keep the mapping thin — do not introduce a parallel type hierarchy or a mapping framework; if a field genuinely never diverges, a direct struct copy is enough. The goal is removing the *shared* type, not adding ceremony.
- References: `internal/domain/page/revision.go:25-27`, `internal/handlers/pages.go:42-44`, `internal/handlers/proposals.go:61-63`, `pkg/markdown/{wikilink.go,render.go,infobox.go}`, `internal/domain/graph/service.go:18-24`, `internal/repository/pages.go` (`decodePageLinks`), `docs/aic.md` (Quality Goal 1), `frogoai:mdca.md` (DTO vs model; "Repository returns DTOs" / "Handler reads model" anti-patterns), CLAUDE.md §5.9.
- Backward compatibility: Yes (wire/document shapes preserved byte-for-byte; pure internal type refactor).
- Status: DONE.

### TODO ACK-063 (NEW): Resolve `published_by` to an author display name in revision/page responses

- WHAT: Surface a human author instead of a raw id wherever `published_by` is shown. `PageRevision.PublishedBy` and the response DTOs carry only the raw account id string (`internal/handlers/proposals.go:64,234`); the revision-history list/read (ACK-042), the article tools/breadcrumbs (ACK-033), and any future contributions view render that id verbatim. Add author resolution: (1) in the revision-history handlers (ACK-042's `RevisionSummaryResponse`/`RevisionReadResponse`) and `PageReadResponse`, include an `author` object `{ id, name, email? }` resolved from the account repository — **batch-resolve** the distinct `published_by` ids for a revision list in one `accounts.find({_id:{$in:[...]}})` call (no N+1), reusing the `system-author`/`Name` field from ACK-060. (2) When an id does not resolve (legacy/deleted), fall back to a neutral label (e.g. the id or "—") rather than failing. (3) Frontend (`frontend/src/features/history/RevisionHistory.tsx` from ACK-043 and `ReaderArticle.tsx` tools) render `author.name` with the email as a title/tooltip. Add a small `account.Service`/repo method `NamesByIDs(ctx, ids []string) (map[string]AuthorRef, error)` (domain port + repo impl) so the resolution stays in the account bounded context and is reused by both handlers. Honor the error-handler gotcha.
- WHERE:
  Layer `domain`: `fandom/internal/domain/account/{port.go,service.go}` (`NamesByIDs` / `AuthorRef`).
  Layer `repository`: `fandom/internal/repository/accounts.go` (`$in` batch lookup).
  Layer `handler`: `fandom/internal/handlers/revisions.go` (ACK-042) + `fandom/internal/handlers/pages.go` (author in `PageReadResponse`); inject the account service where revisions/pages are wired (`internal/app/runtime.go`).
  Layer `frontend`: `fandom/frontend/src/features/history/RevisionHistory.tsx`, `fandom/frontend/src/features/reader/ReaderArticle.tsx`, `fandom/frontend/src/api/client.ts` (author field on revision/page types).
  Tests: `fandom/internal/repository/accounts_test.go` (`NamesByIDs` batch), `fandom/internal/handlers/revisions_test.go` (author resolved, unresolved fallback), `frontend` history/reader tests render the name.
  Swagger/docs: godoc on the new endpoints; note the author shape.
- WHY: A wiki's change log is worthless if it shows opaque ids; "who changed this" is the point of revision history (Editorial integrity, Quality Goal 2). Resolving names in a single batched lookup keeps the read path fast (Quality Goal 3) and the logic inside the account context (MDCA bounded context). Depends on ACK-042/043 (history endpoints + UI) and ACK-060 (a resolvable system author).
- References: `internal/handlers/proposals.go:64,234`, `internal/domain/page/revision.go:28`, `internal/domain/account/entity.go`, ACK-042, ACK-043, ACK-060, `docs/aic.md` (Quality Goals 2 & 3).
- Backward compatibility: Yes (additive `author` field alongside the existing `published_by`).
- Status: DONE.

### TODO ACK-064 (NEW): Keep + config-gate the email sender as a shared, optional SMTP dependency

- WHAT: Resolve the half-disabled email wiring by **keeping and generalizing the sender** (not removing it), because notifications (ACK-111, ADR-0005) reuse it for optional inline email. Today `internal/app/runtime.go` constructs an email confirmation sender (`internal/email/confirmation.go`) and `internal/handlers/routes.go` (~line 154-155) wires it, but the confirm route is **commented out** — dead code that must go, while the sender stays. Do this: (1) **Generalize** `internal/email/confirmation.go` into a small reusable `email.Sender` (a `Send(ctx, to, subject, body) error`-style port) that is **config-gated and no-op/disabled when SMTP env is unset**, so the service still boots with zero email config (H5 "until needed" is honored — email is opt-in, never required). Add `WIKI_SMTP_*` (host/port/user/pass/from) + a derived "email enabled" flag to `internal/config.go`. (2) **Remove only the dead commented confirmation route** in `routes.go` (the registration-confirmation *feature* stays deferred under H5) — but **keep** the sender construction in `runtime.go` and expose the sender so ACK-111 can inject it. If `accounts`' confirmation fields are unused, leave them (additive, harmless) or drop them only if a `grep` proves nothing references them. (3) Add a unit test: sender is a no-op (returns nil, sends nothing) when disabled; attempts a send when configured (mock/skip actual SMTP). Run `go build ./... && go test ./... && golangci-lint run` after.
- WHERE:
  Layer `handler`: `fandom/internal/handlers/routes.go` (remove the dead commented confirm route only), `fandom/internal/app/runtime.go` (keep + expose the sender for injection).
  Layer `domain`: `fandom/internal/email/confirmation.go` → generalize to a reusable `email.Sender` (config-gated, no-op when disabled).
  Layer `config`: `fandom/internal/config.go` (`WIKI_SMTP_*` + enabled flag), `fandom/internal/config_test.go` (parse + disabled-by-default).
  Tests: `fandom/internal/email/*_test.go` (no-op when disabled; send path when configured, mocked); existing suite stays green.
  Swagger/docs: `fandom/.env.example` (+ `WIKI_SMTP_*`, documented as optional); note in `fandom/docs/aic.md` H5 and reference `docs/adr/0005-in-app-notifications-synchronous-email-no-job-queue.md`.
- WHY: The sender is no longer dead code — it is the **shared, optional email channel** that ACK-111 notifications send through (best-effort, inline, no job queue). Removing it would force ACK-111 to re-create it; keeping it config-gated (disabled by default) satisfies both "no dead code / no required SMTP to boot" (KISS, H5) and the notification requirement. Deleting just the unreachable commented route removes the actual smell.
- References: `internal/app/runtime.go`, `internal/handlers/routes.go` (~154-155), `internal/email/confirmation.go`, `docs/aic.md` (H5), `docs/adr/0005-in-app-notifications-synchronous-email-no-job-queue.md`, ACK-111 (consumer), CLAUDE.md §4 (no dead code).
- Backward compatibility: Yes (sender disabled by default; additive SMTP config; only unreachable dead route removed).
- Status: DONE.

### TODO ACK-065 (NEW): SPA session validation + 401 auto-recovery (stop trusting stale localStorage tokens)

- WHAT: Make the SPA's logged-in state reflect a **valid** token, not just a present one, and recover gracefully when the server rejects it. Today `loadStoredAuth()` (`frontend/src/features/auth/AuthContext.tsx:101-115`) reads the token from `localStorage` and trusts it with no validation, so the UI shows the user as authenticated (email + "Предложить правку") even after the token has **expired** (8 h `EmailTokenDuration`) or was signed with a **different `WIKI_JWT_SECRET`** by an earlier server run. The failure only surfaces as `invalid or expired token` (HTTP 401) on the first protected write (e.g. `POST /api/v1/wiki/proposals`), which is confusing. Fix two things: (1) **Validate on load** — in `AuthProvider` (`AuthContext.tsx:25`), when a stored token exists, call `authClient.me(token)` once on mount; on success refresh the stored `account` from the `MeResponse`, on failure (any error / 401) call `clearStoredAuth()` + reset to logged-out so the UI immediately shows the login affordance instead of a dead session. Expose a transient `status: 'loading' | 'authenticated' | 'anonymous'` (or `isValidating` boolean) so the chrome can avoid flashing a logged-in state before validation resolves. (2) **401 auto-recovery** — centralize handling so that any API 401 clears the session and surfaces a "session expired, please log in again" message rather than a raw error. Both `WikiApiError` (`api/client.ts:118-124`) and `AuthApiError` (`features/auth/api.ts:50-55`) already carry `.status`; add a small shared hook/util (e.g. in `AuthContext` expose an `onUnauthorized()` that runs `logout()`) and have the propose/moderation/admin call sites (`features/propose/api.ts`, `features/moderation/api.ts`) route a caught `status === 401` through it. Keep it KISS — no token-refresh flow (H5 has no refresh token); expired = re-login. Do NOT change any backend behavior; this is frontend-only.
- WHERE:
  Layer `frontend`: `frontend/src/features/auth/AuthContext.tsx` (validate stored token via `me()` on mount, `status`/`isValidating`, `onUnauthorized`/`logout` on 401), `frontend/src/app/AppShell.tsx` (consume validating state; route caught 401s from propose/moderation through `onUnauthorized`), `frontend/src/features/propose/api.ts` / `frontend/src/features/moderation/api.ts` call sites (surface 401 as session-expired), optionally `frontend/src/api/client.ts` (shared 401 detection helper).
  Layer `handler`/`domain`/`repository`: n/a (frontend-only; reuses existing `GET /api/v1/auth/me`).
  Tests: `frontend/src/features/auth/AuthContext.test.tsx` (new or extended: invalid stored token is cleared on mount via a mocked failing `me()`; valid token refreshes account), a propose/moderation test asserting a 401 response clears auth and shows the login/“session expired” state.
  Swagger/docs: none.
- WHY: A logged-in UI backed by an unvalidated token makes a normal, expected condition (8 h expiry, or a dev restart with a changed `WIKI_JWT_SECRET`) look like a broken propose flow — exactly the `invalid or expired token` confusion observed locally. Validating on load and treating 401 as “session expired → re-login” aligns the client with the server's snapshot-at-login, no-revocation model (H5/R5) and is a small, self-contained frontend fix.
- References: `frontend/src/features/auth/AuthContext.tsx:101-115,25,70-72`, `frontend/src/features/auth/api.ts:63,87` (`me`), `frontend/src/api/client.ts:118-124`, `frontend/src/features/propose/api.ts:95,105-111`, `pkg/middlewares/email_jwt.go:76-89` (the 401 source), `pkg/middlewares/claims.go:37` (8 h TTL), `docs/aic.md` (H5, R5).
- Backward compatibility: Yes (frontend-only; a valid session behaves exactly as today, an invalid one now self-clears instead of dead-ending).
- Status: DONE.

---

## Phase 15 — Whole-site map "Карта мира" (frontend; ADR-0002)

> Implements the owner's requirement: a main page that can draw the **full site-map as a graph (Obsidian-style)**.
> The full-graph backend already exists (`GET /api/v1/wiki/graph` → `graphService.Full`, `internal/handlers/graph.go`);
> these tasks build the **view**. Decisions are recorded in [`docs/adr/0002-full-site-map-graph-d3-force.md`](docs/adr/0002-full-site-map-graph-d3-force.md):
> a dedicated `/{lang}/map` view (pan/zoom/drag, force-directed) rendered with **`d3-force` on Canvas**, with a static
> preview on the main page. The existing small "Связи" widget (`frontend/src/features/graph/GraphPanel.tsx`) is the
> per-page **neighborhood** and is left unchanged. After every task: `npm run build && npm run lint && npm run test`
> and the Playwright suite must pass. Frontend-only unless a task says otherwise.

### TODO ACK-070 (NEW): Extract one ordered route table in AppShell (prerequisite refactor)

- WHAT: Behavior-preserving refactor that replaces the two hand-synced maps in `frontend/src/app/AppShell.tsx` (`readRouteFromLocation` ↔ `routePath`, flagged in the Borderline review findings) with a **single ordered route table** so later tasks can add `/map` and `/{lang}/` prefixes without maintaining two parallel maps. Create `frontend/src/app/routes.ts` exporting (1) a `Route` discriminated union covering the **existing 11 route kinds exactly** (no new kinds here), (2) an ordered `const routeTable: { kind; match(pathname): params | null; build(params): string }[]`, (3) `matchRoute(pathname): Route` (first table entry whose `match` returns non-null; falls through to the existing default/home kind) and (4) `buildPath(route): string`. Rewrite `AppShell.tsx` to call `matchRoute`/`buildPath` instead of the inline maps; delete the now-dead `readRouteFromLocation`/`routePath`. Every current URL must resolve to the identical route kind and params as before (assert via the existing `AppShell.test.tsx` mappings — extend them into a table-driven `routes.test.ts` round-trip: `buildPath(matchRoute(p))` is stable for every known path). Do NOT add a router library (H7 keeps routing dependency-free). No visible behavior change.
- WHERE:
  Layer `frontend`: `frontend/src/app/routes.ts` (new), `frontend/src/app/AppShell.tsx` (consume `matchRoute`/`buildPath`, remove the parallel maps).
  Tests: `frontend/src/app/routes.test.ts` (new, table-driven match/build round-trip for all 11 kinds), `frontend/src/app/AppShell.test.tsx` (unchanged behavior).
  Swagger/docs: none.
- WHY: Phase 15 (`/map`) and Phase 16 (`/{lang}/` prefixes) both add route kinds; the existing two-map design (~729-line AppShell) is already at its limit and drifts when edited by hand. Extracting the table first turns each later routing change into a one-line table entry — essential for a weaker executor model to add routes safely (KISS, de-risks ACK-075/082).
- References: `frontend/src/app/AppShell.tsx` (`readRouteFromLocation`, `routePath`, the 11 route kinds), `plan.md` Borderline review findings ("Hand-rolled SPA router approaching its limit"), `docs/aic.md` (H7), CLAUDE.md §6.
- Backward compatibility: Yes (pure refactor; identical routes).
- Status: DONE.

### TODO ACK-071 (NEW): Add d3-force dependency + full-graph fetch hook

- WHAT: Add the project's first frontend runtime dependency and a typed accessor for the full graph. (1) `npm install d3-force` (the physics simulation only — NOT the full `d3` bundle) in `frontend/`, and add `@types/d3-force` to devDependencies; commit the lockfile. (2) Confirm `frontend/src/api/client.ts` already exposes the full-graph fetch (`getWikiGraph()` → `WikiGraph` at `/graph`, present today ~line 159); if it returns the typed `WikiGraph` keep it, otherwise add it mirroring the existing pattern. (3) Add a small hook `frontend/src/features/map/useWikiGraph.ts` that fetches the full graph once (loading/error/data states), reusing the existing API client and error types — no rendering yet. Add a Vitest test mocking the client. Honor the no-scattered-literals rule: any base URL stays in the API client/`config.ts`, not the hook.
- WHERE:
  Layer `frontend`: `frontend/package.json` + lockfile (`d3-force`, `@types/d3-force`), `frontend/src/features/map/useWikiGraph.ts` (new), `frontend/src/api/client.ts` (verify/confirm `getWikiGraph`).
  Tests: `frontend/src/features/map/useWikiGraph.test.ts` (new; mocked fetch success/error).
  Swagger/docs: note the new dependency rationale points to `docs/adr/0002-full-site-map-graph-d3-force.md`.
- WHY: `d3-force` is the accepted lock-in (ADR-0002) that makes an Obsidian-grade layout feasible without hand-rolling physics; isolating the dependency add + data fetch in one tiny task keeps the heavier rendering task (ACK-072) focused.
- References: `docs/adr/0002-full-site-map-graph-d3-force.md`, `frontend/src/api/client.ts:159` (`getWikiGraph`/`/graph`), `internal/handlers/graph.go` (`GetWikiGraph`), CLAUDE.md §6 (config, no scattered literals).
- Backward compatibility: Yes (additive; nothing renders the graph yet).
- Status: DONE.

### TODO ACK-072 (NEW): SiteMapCanvas — d3-force simulation rendered on Canvas (static)

- WHAT: Create `frontend/src/features/map/SiteMapCanvas.tsx` rendering the full `WikiGraph` as a force-directed map on an HTML `<canvas>`. Props `{ graph: WikiGraph; onNavigate?: (slug: string) => void }` (navigation wired in ACK-073). Build a `d3-force` simulation in a `useEffect` (`forceLink` over `graph.edges` keyed by node id, `forceManyBody` charge, `forceCenter`, `forceCollide` by node radius); on each `tick`, draw edges then nodes onto the canvas 2D context (clear + redraw). Node radius scales with `inbound_count + outbound_count`; **missing/stub** nodes (per `isMissingNode` logic already in `GraphPanel.tsx`) draw hollow/dashed; draw the node title next to large nodes only (avoid clutter). Stop the simulation on unmount (`simulation.stop()`); cap iterations / use `alphaDecay` so it settles and idles (no infinite CPU). Pull all geometry constants (charge, radii, link distance, font) from `frontend/src/config.ts` (create the map-config section there; if ACK-055 has not yet created `config.ts`, create it minimally for these constants) — **no magic numbers**, no hardcoded hex (use the CSS token values read from `tokens.css` via getComputedStyle or passed in). No pan/zoom/drag yet — fixed viewport sized to its container. Add a Vitest test that mounts it with a small mocked graph and asserts a canvas is present and the simulation initializes without throwing (jsdom: stub `getContext`).
- WHERE:
  Layer `frontend`: `frontend/src/features/map/SiteMapCanvas.tsx` (new), `frontend/src/config.ts` (map geometry constants), `frontend/src/styles/global.css` (canvas container sizing only).
  Tests: `frontend/src/features/map/SiteMapCanvas.test.tsx` (new; mounts with mocked graph, stubbed canvas context).
  Swagger/docs: none.
- WHY: This is the core of the Obsidian-style map. Splitting the simulation+draw from interaction (ACK-073) keeps each step small enough for a weaker model and independently testable; idling the simulation honors the read-performance quality goal.
- References: `docs/adr/0002-full-site-map-graph-d3-force.md`, `frontend/src/features/graph/GraphPanel.tsx` (`isMissingNode`, node fields, token usage), `frontend/src/api/client.ts` (`WikiGraph`, `GraphNode` types), `frontend/src/styles/tokens.css`, CLAUDE.md §6.
- Backward compatibility: Yes (additive component, not yet routed).
- Status: DONE.

### TODO ACK-073 (NEW): Map interaction — pan, zoom, drag, click-to-navigate (Canvas hit-testing)

- WHAT: Add interaction to `SiteMapCanvas`. (1) **Pan/zoom**: maintain a `{x, y, k}` transform in state; wheel zooms toward the cursor, drag on empty space pans; apply the transform to the 2D context before drawing (`ctx.translate`/`ctx.scale`). Clamp `k` to a sensible min/max from `config.ts`. (2) **Node drag**: on `mousedown` within a node's radius, fix that node (`fx`/`fy`) and follow the pointer, releasing on `mouseup` (re-heat the simulation slightly). (3) **Click-to-navigate**: a click (not a drag) that lands on a node with a `slug`+`page_id` calls `onNavigate(slug)`; missing/stub nodes are non-navigable (cursor feedback). Implement **hit-testing** as a pure helper `hitTest(nodes, point, transform): nodeId | null` (inverse-transform the pointer, nearest node within radius) so it is unit-testable without a DOM. Provide keyboard/accessibility fallback: a visually-hidden list of node links (reuse the node→`/{lang}/pages/{slug}` paths) so the map is navigable without the canvas. Add Vitest tests for the pure `hitTest` and transform math (table-driven).
- WHERE:
  Layer `frontend`: `frontend/src/features/map/SiteMapCanvas.tsx` (interaction handlers), `frontend/src/features/map/hitTest.ts` (new pure helper), `frontend/src/config.ts` (zoom clamp constants).
  Tests: `frontend/src/features/map/hitTest.test.ts` (new; pure hit-test + transform math).
  Swagger/docs: none.
- WHY: Pan/zoom/drag + click-through is what makes it feel like Obsidian rather than a static chart (ADR-0002); isolating the math in pure helpers keeps it testable and within a weaker model's reach. The hidden link list keeps the feature accessible and gives Playwright a stable navigation target.
- References: `docs/adr/0002-full-site-map-graph-d3-force.md`, `frontend/src/features/map/SiteMapCanvas.tsx` (ACK-072), `frontend/src/app/routes.ts` (`buildPath` for page links, ACK-070), CLAUDE.md §6.
- Backward compatibility: Yes (additive interaction on a not-yet-routed component).
- Status: DONE.

### TODO ACK-074 (NEW): Colour map nodes by category + category filter (backend + frontend)

- WHAT: Make the map readable by **category** (the chosen entity model — ADR-0001 — has no types, so categories are the grouping). (1) **Backend**: extend the graph node projection with the page's categories. In `internal/domain/graph/service.go`, add `Categories []string` to `PageLinks` and to the graph `Node` (json `categories`), and populate it in `build`; in `internal/repository/` (the `ListOutboundLinks` projection backing `graph.PageLinkRepository`) include `categories` in the projected fields. Mirror any new index need (none expected — read-only projection). Add/extend a repository test asserting categories round-trip into the projection, and a graph service test asserting nodes carry categories. (2) **Frontend**: in `SiteMapCanvas`, map each node's **first/primary category** to a stable colour (a deterministic palette derived from category name → token-based hues; legend-friendly). Add a `CategoryFilter` control (`frontend/src/features/map/CategoryFilter.tsx`) listing the categories present in the graph with toggles; filtering dims/hides non-matching nodes and their now-orphaned edges (client-side, no refetch). Constants/palette in `config.ts`. Vitest tests for the pure colour-mapping and filter-predicate helpers.
- WHERE:
  Layer `domain`: `internal/domain/graph/service.go` (`PageLinks.Categories`, `Node.Categories`, populate in `build`), `internal/domain/graph/service_test.go`.
  Layer `repository`: `internal/repository/pages.go` (or wherever `ListOutboundLinks` projects) — add `categories` to the projection; `internal/repository/pages_test.go`.
  Layer `frontend`: `frontend/src/features/map/SiteMapCanvas.tsx` (colour by category), `frontend/src/features/map/CategoryFilter.tsx` (new), `frontend/src/features/map/colors.ts` (new pure helper), `frontend/src/config.ts` (palette), `frontend/src/api/client.ts` (`GraphNode.categories` type).
  Tests: `frontend/src/features/map/colors.test.ts` (new), `internal/domain/graph/service_test.go`, `internal/repository/pages_test.go`.
  Swagger/docs: update the `GetWikiGraph` godoc note in `internal/handlers/graph.go` to mention `categories` on nodes.
- WHY: Without category colour/filter, a whole-site graph of many countries/characters/cities is an undifferentiated hairball. Categories are the only grouping signal in the chosen model (ADR-0001), so the graph must carry and use them. Keep the backend change a pure additive projection field (no DTO/persistence coupling — honors ACK-062's separation rule).
- References: `docs/adr/0001-categories-infobox-not-typed-entities.md`, `internal/domain/graph/service.go` (`PageLinks`, `Node`, `build`), `internal/repository/pages.go` (`ListOutboundLinks`), `internal/domain/page/entity.go` (`Categories`), ACK-040 (category model), `docs/aic.md` (R6, derived fields).
- Backward compatibility: Yes (additive node field; existing graph consumers ignore it).
- Status: DONE.

### TODO ACK-075 (NEW): Route the map at /{lang}/map + main-page preview entry

- WHAT: Surface the map. (1) Add a `map` route kind to the route table (ACK-070) at path `/{lang}/map` (after Phase 16 lands `/{lang}/`; until then register it at `/map` and let the language work move it — note this dependency in the block). The route renders a full-height `MapView` (`frontend/src/features/map/MapView.tsx`) composing `useWikiGraph` + `SiteMapCanvas` + `CategoryFilter`, titled "Карта мира" (use the i18n key once ACK-081 exists; a literal is acceptable here and gets replaced by ACK-081). (2) Add a **main-page preview**: a `MapPreview` component (a small, non-interactive `SiteMapCanvas` variant — static settled layout, no wheel/drag, capped node count) rendered as a block the main page can include, wrapped in a link to the `/map` route. Wire a nav entry to the map in the left wiki-nav rail / global bar. (3) Playwright `e2e/map-loads.spec.ts`: visiting `/map` shows the canvas and the hidden node-link list; clicking the main-page preview navigates to the map. Keep geometry/limits in `config.ts`.
- WHERE:
  Layer `frontend`: `frontend/src/app/routes.ts` (add `map` kind), `frontend/src/app/AppShell.tsx` (render `MapView` for the kind; nav entry), `frontend/src/features/map/MapView.tsx` (new), `frontend/src/features/map/MapPreview.tsx` (new), `frontend/src/features/reader/ReaderArticle.tsx` (include the preview on the main page, gated like the cover), `frontend/src/config.ts` (preview node cap).
  Tests: `frontend/e2e/map-loads.spec.ts` (new), `frontend/src/features/map/MapView.test.tsx` (new; renders with mocked graph), `frontend/src/app/AppShell.test.tsx` (map route resolves).
  Swagger/docs: `README.md` — add the map view to the feature list.
- WHY: Completes the owner's requirement #1 (full site-map on/from the main page). The static preview keeps the main page fast (read-performance quality goal) while the dedicated view gives the interactive graph room. Depends on ACK-070 (route table) and is enhanced by ACK-074 (colours) and Phase 16 (`/{lang}/`).
- References: `docs/adr/0002-full-site-map-graph-d3-force.md`, `frontend/src/app/routes.ts` (ACK-070), `frontend/src/features/map/*` (ACK-072/073/074), `frontend/src/features/reader/ReaderArticle.tsx` (cover gate, ACK-033/037), CLAUDE.md §6.
- Backward compatibility: Yes (additive route + optional main-page block).
- Status: DONE.

---

## Phase 16 — English-base UI + multi-language wiki (frontend + backend; ADR-0003)

> Implements the owner's language requirement and **revises** the carried-over ACK-027/028. Decisions in
> [`docs/adr/0003-language-url-scheme-and-english-base.md`](docs/adr/0003-language-url-scheme-and-english-base.md):
> **English is the base/source UI locale**, `uk`+`ru` are translations, the dictionary system is open to more locales;
> content URLs are `/{lang}/pages/{slug}` for `{en,uk,ru}` with **no legacy-URL compatibility** (pre-launch); UI language
> and content language are independent; no silent cross-language content fallback. ACK-027 (backend language model) and
> ACK-028 (frontend localization) above are revised per this ADR; the tasks below add the i18n machinery and the
> English-base specifics. Run backend + frontend test/lint gates after each task.

### TODO ACK-080 (NEW): i18n dictionary scaffold (English source of truth, extensible registry)

- WHAT: Add the UI-localization machinery with **no visible change yet**. Create `frontend/src/i18n/` with: (1) `en.ts` as the **source-of-truth** dictionary (a flat, typed key→string map; English values), (2) `uk.ts` and `ru.ts` as same-shape dictionaries (start as copies of `en` to be filled in ACK-081), (3) `index.ts` exposing a `locales` **registry** (`{ code, label, dict }[]`) designed so adding a 4th locale is one entry — **no hardcoded 3-language assumptions** anywhere (iterate the registry), (4) a `LocaleProvider` + `useT()` hook returning `t(key, vars?)` that looks up the active locale's dict and **falls back to `en`** for missing keys (UI fallback is fine and expected; this is the UI layer, not content). Active locale defaults to **`en`**, is read from `localStorage` (key in `config.ts`) then `navigator.language` if it matches a registered locale, else `en`. Type the key set from `en` so `uk`/`ru` are compile-checked for completeness. No component consumes `useT()` yet. Vitest tests: fallback-to-en for a missing key, locale selection precedence, registry-driven locale list.
- WHERE:
  Layer `frontend`: `frontend/src/i18n/{en.ts,uk.ts,ru.ts,index.ts}` (new), `frontend/src/i18n/LocaleProvider.tsx` (new, `useT`), `frontend/src/config.ts` (locale storage key, default locale), `frontend/src/app/AppShell.tsx` (wrap tree in `LocaleProvider`).
  Tests: `frontend/src/i18n/i18n.test.ts` (new; fallback, precedence, registry).
  Swagger/docs: none.
- WHY: A typed, registry-driven dictionary with English as the source is the foundation the switcher (ACK-082) and string extraction (ACK-081) build on; doing it as a no-op-visible scaffold keeps the big extraction task mechanical and low-risk for a weaker model. The "more locales later" requirement is met by the registry shape.
- References: `docs/adr/0003-language-url-scheme-and-english-base.md`, `plan.md` ACK-028 (frontend localization, revised), `frontend/src/app/AppShell.tsx`, CLAUDE.md §6 (i18n is the locale dictionaries, not `config.ts`).
- Backward compatibility: Yes (additive; no string is switched yet, UI stays Russian until ACK-081).
- Status: DONE.

### TODO ACK-081 (NEW): Extract hardcoded UI strings into the dictionaries (en/uk/ru)

- WHAT: Replace **every hardcoded user-facing UI string** in the SPA with a `t('key')` call against the ACK-080 dictionaries, and fill `en` (source), `ru` (the current literals, moved verbatim), and `uk` (Ukrainian translation). Work component-by-component (chrome/TopBar, wiki-nav, reader tabs Читать/Править/История, graph "Связи"/"Обратные ссылки", search "Поиск", auth, propose, moderation, map "Карта мира", empty/loading notes like "Загрузка связей.", "Пока нет."). Use stable hierarchical keys (e.g. `graph.relations`, `reader.tabs.history`, `search.label`). Do NOT touch page **content** (articles stay in their content language) — only chrome. After extraction the **default UI is English** (ACK-080 default), with the same text available in `ru`/`uk`. Update affected component tests to query by role/test-id or the English string. Keep the `en` key set authoritative; ensure `uk`/`ru` have no missing keys (type-checked).
- WHERE:
  Layer `frontend`: `frontend/src/i18n/{en,uk,ru}.ts` (fill), and every component with literals — `frontend/src/features/{chrome,graph,reader,search,auth,propose,moderation,map}/**`, `frontend/src/app/AppShell.tsx`.
  Tests: update `frontend/src/**/*.test.tsx` that assert on Russian literals to the new default (English) or role/test-id queries.
  Swagger/docs: none.
- WHY: This is the concrete realization of "base language = English" (ADR-0003): today's strings are hardcoded Russian, so English-base is impossible until they live in dictionaries. Doing it as one mechanical pass after the scaffold keeps it reviewable; splitting from ACK-080 keeps each step small.
- References: `docs/adr/0003-language-url-scheme-and-english-base.md`, `frontend/src/i18n/*` (ACK-080), `frontend/src/features/graph/GraphPanel.tsx` (example literals: "Связи", "Обратные ссылки", "Загрузка связей."), CLAUDE.md §6.
- Backward compatibility: Yes (text relocated, not removed; ru/uk preserve all strings).
- Status: DONE.

### TODO ACK-082 (NEW): Language switcher in the global bar (UI locale, independent of content)

- WHAT: Add a **UI language switcher** to the global utility bar (`frontend/src/features/chrome/TopBar.tsx`), driven by the ACK-080 `locales` registry (renders one option per registered locale — no hardcoded list). Selecting a locale updates the `LocaleProvider` active locale and persists it to `localStorage`; the whole UI re-renders via `useT()`. The switcher changes **UI chrome only** — it does **not** change the content language or navigate (ADR-0003: UI and content language are independent). Default selection is English. Add `<html lang>` syncing to the active UI locale for accessibility. Vitest test: switching updates rendered chrome strings and persists; default is English; the registry drives the option list. (Content-language switching — choosing which translation of an article to read — is the ACK-027/028 + ACK-075 concern, not this control.)
- WHERE:
  Layer `frontend`: `frontend/src/features/chrome/TopBar.tsx` (switcher UI), `frontend/src/i18n/LocaleProvider.tsx` (setter/persist), `frontend/src/app/AppShell.tsx` (pass-through), `frontend/src/config.ts` (storage key).
  Tests: `frontend/src/features/chrome/TopBar.test.tsx` (new/extended; switch + persist + default + registry-driven).
  Swagger/docs: `README.md` — note the UI language switcher and supported locales.
- WHY: Lets readers/contributors use the wiki in English/Ukrainian/Russian (and future locales) regardless of which content language they are reading — the visible payoff of Phase 16. Keeping it chrome-only avoids conflating it with content translation (a frequent source of bugs the ADR guards against).
- References: `docs/adr/0003-language-url-scheme-and-english-base.md`, `frontend/src/i18n/index.ts` (registry, ACK-080), `frontend/src/features/chrome/TopBar.tsx` (ACK-030), CLAUDE.md §6.
- Backward compatibility: Yes (additive control; default English preserves ACK-081 behavior).
- Status: DONE.

### TODO ACK-083 (NEW): Seed an English main page in the main page's translation group

- WHAT: Ensure the home page exists in the **base content language (English)** as a member of the main page's translation group, so an English-base wiki has an English home while the existing Russian main page (ACK-037) stays. Add a forward migration `migrations/mongodb/2026*_seed_main_page_en.json` that creates an English main `pages` document + first published revision (welcome markdown with a few `[[wikilinks]]`), in the **same `translation_group`** as the seeded Russian main page (per the ACK-027 language model: `language:"en"`, shared group key), authored by the inert **`system-author`** account (ACK-060). Keep the Russian main page (`language:"ru"`) as-is — no auto-translation, no fallback. The `/` route resolves to the active content language's main page (English by default), falling back to the configured `WIKI_MAIN_PAGE_SLUG` page when a language's home is missing per the normal missing-page rules. Add a migrate smoke test asserting both main pages exist, share a translation group, and resolve independently.
- WHERE:
  Layer `deploy`: `migrations/mongodb/2026*_seed_main_page_en.json` (new).
  Layer `handler`: `internal/handlers/site.go` / `internal/config.go` — only if `GET /wiki/site` must expose a per-language main slug (extend minimally; otherwise none).
  Tests: `cmd/migrate/main_test.go` (extend; both main pages exist, shared translation_group, independent resolution).
  Swagger/docs: `migrations/mongodb/2026*_seed_main_page_en.json`; note in `README.md`.
- WHY: With English as the base language and `/{lang}/` URLs (ADR-0003), `/en/...` is the default entry, so a fresh install must have an English home; relying on the Russian page would violate the no-fallback rule. Depends on ACK-027 (translation groups) and ACK-060 (`system-author`).
- References: `docs/adr/0003-language-url-scheme-and-english-base.md`, `plan.md` ACK-027 (translation groups, revised), ACK-037 (main page), ACK-060 (`system-author`), `migrations/mongodb/202606210001_seed_ackordion_articles.json` (seed pattern).
- Backward compatibility: Yes (additive seed; Russian main page unchanged).
- Status: DONE.

---

## Phase 17 — Contributor onboarding clarity (docs + test)

### TODO ACK-090 (NEW): Make the contributor-onboarding model explicit and correct the AIC

- WHAT: Resolve the documented contradiction and lock in the chosen onboarding model: **open self-registration grants `contributor`** (already implemented — `account.DefaultRegisteredRoleID = RoleIDContributor`, assigned in `internal/handlers/auth.go` `Register`), **proposing requires login**, and **publishing stays moderator-only**. (1) Correct `docs/aic.md`: the Business Case says "any visitor can propose" while the design requires login — change it to the accurate "any visitor can **register** and propose; moderators publish" (and reconcile the Functional Overview wording). (2) Add a short **"Contributing"** section to `README.md` describing register → propose → moderator review → publish, and the role ladder. (3) Add a Playwright `e2e/register-propose.spec.ts` (or extend the existing propose-flow e2e) asserting a freshly **registered** account can immediately submit a proposal (proving the auto-contributor grant end-to-end) and that an anonymous user cannot. No code/behavior change to the backend is expected — if the e2e reveals registration is gated or the scope is not granted, fix that minimally and note it.
- WHERE:
  Layer `handler`: `internal/handlers/auth.go` / `internal/domain/account/roles.go` — verify only (change only if the e2e proves a gap).
  Layer `frontend`: `frontend/e2e/register-propose.spec.ts` (new) or extend `frontend/e2e/propose-flow.spec.ts`.
  Tests: the new/extended e2e; any existing auth/proposal tests stay green.
  Swagger/docs: `docs/aic.md` (Business Case + Functional Overview wording), `README.md` (Contributing section).
- WHY: The owner's requirement #3 ("invite more people to add; moderators apply changes") is already implemented but mis-documented, which will mislead future contributors and agents. Making it explicit + an end-to-end test guards the invite path; correcting the AIC removes a doc/code conflict that CLAUDE.md §9 says must be resolved, not left to "guess".
- References: `internal/domain/account/roles.go` (`DefaultRegisteredRoleID`), `internal/handlers/auth.go` (`Register`), `internal/handlers/middleware.go` (proposals require auth), `docs/aic.md` (Business Case, Functional Overview), `CONTEXT.md` (Editorial workflow), CLAUDE.md §9.
- Backward compatibility: Yes (docs + test; code unchanged unless a gap is found).
- Status: DONE.

---

## Phase 18 — MediaWiki-parity features (from `docs/mediawiki-gap.md`)

> Adopts the eight high-value MediaWiki features identified in [`docs/mediawiki-gap.md`](docs/mediawiki-gap.md), reshaped
> for our KISS / single-binary / fully-moderated model. Two architectural decisions govern this phase:
> [ADR-0004](docs/adr/0004-infoboxes-and-templates-via-trusted-go-templates.md) (infoboxes + reusable layout via
> **repo-embedded, trusted Go `text/template`** — contributor page bodies are NEVER executed as templates; this replaces
> MediaWiki transclusion) and [ADR-0005](docs/adr/0005-in-app-notifications-synchronous-email-no-job-queue.md)
> (notifications written **synchronously**, optional inline SMTP, **no job queue**). Honor all backend conventions in
> AGENTS.md §5 (error-handler gotcha, derived-fields-through-publish §5.9, indexes in two places, service wiring,
> response envelope, Russian collation) and run the full test+lint gates after each block. Coverage target ≥80%.

### TODO ACK-100 (NEW): Trusted Go text/template render stage (sandboxed) + embedded registry

- WHAT: Add a **trusted templating pre-pass** to the markdown pipeline so infobox/notice layout can be produced from a page's frontmatter, per ADR-0004. (1) In `pkg/markdown`, add `ExpandTemplates(source string, registry Registry) (string, error)`: parse the page's YAML frontmatter to a **plain `map[string]any`** (reuse the existing meta extraction; do NOT pass any domain struct), and, when frontmatter names a template (`infobox: <name>` and/or `notices: [<name>...]`), execute the corresponding **repo-embedded** Go `text/template` with that map as data and **prepend** the produced markdown to the body (infobox first, then notices). Pages with no template keys are returned unchanged. (2) **Sandbox** exactly as ADR-0004 requires: data is the plain map only; a small vetted `template.FuncMap` (e.g. `label`, `default`, `join` — **no** generators like `seq`/`until`, no file/network/time funcs); execute through a **size-capped writer** that returns an error past a configured byte cap (named const, not magic) so a runaway template halts; set `Option("missingkey=zero")`. (3) Provide the `Registry` as an `embed.FS` of `*.tmpl` files (`pkg/markdown/templates/` or `internal/templates/`), parsed once at startup. (4) Wire it into the publish path: in `internal/domain/page/service.go` `PublishRevision`, call `ExpandTemplates` on the raw source **before** `markdown.Render`, so links/headings/infobox are derived from the expanded markdown and the rendered HTML stored on the immutable revision already contains the template output (§5.9; do NOT change `Render`'s 4-value signature). Add table-driven tests: a template renders from frontmatter; an oversized output is rejected by the cap; a body with no template keys is untouched; method-bearing data is never passed (compile-time: signature takes `map[string]any`).
- WHERE:
  Layer `domain`: `internal/domain/page/service.go` (`PublishRevision` calls `ExpandTemplates` before `Render`), `internal/domain/page/service_test.go`.
  Layer `repository`: n/a (output flows through existing revision storage).
  Layer `handler`: n/a.
  Tests: `pkg/markdown/template_test.go` (new; render, size-cap halt, no-op passthrough), `internal/domain/page/service_test.go` (publish path expands).
  Swagger/docs: `docs/adr/0004-infoboxes-and-templates-via-trusted-go-templates.md` (reference), `pkg/markdown/templates/` (the embedded dir).
- WHY: This is the engine for gap #1 (infoboxes) and the safe replacement for gap #2 (transclusion). Doing the sandboxed engine first, with infobox/notice templates layered on top (ACK-101/102), keeps each step small and the security boundary in one reviewable place.
- References: `docs/adr/0004-infoboxes-and-templates-via-trusted-go-templates.md`, `docs/adr/0001-categories-infobox-not-typed-entities.md`, `pkg/markdown/render.go` (`Render`, meta extraction), `pkg/markdown/infobox.go`, `internal/domain/page/service.go` (`PublishRevision`), AGENTS.md §5.9, `CONTEXT.md` (Template).
- Backward compatibility: Yes (additive; pages without template frontmatter render exactly as before).
- Status: DONE.

### TODO ACK-101 (NEW): Category-keyed infobox layout templates (Страны / Персонажи / Города)

- WHAT: Author the first **repo-embedded infobox templates** and select them by category. (1) Add `*.tmpl` files to the ACK-100 registry: `infobox_character.tmpl`, `infobox_country.tmpl`, `infobox_city.tmpl`, and a generic `infobox_default.tmpl` fallback — each emitting a markdown infobox block (the existing `> [!infobox]` / fact-grid form the reader already styles) from frontmatter fields, showing only present fields (ADR-0004: presentation, not validation; missing fields just don't render; unknown fields fall through to the generic key/value list). (2) Selection: if frontmatter sets `infobox: <name>` use it; else derive a default from the page's **primary category** (Страны→country, Персонажи→character, Города→city) so existing categorized pages get a sensible box without editing; else `infobox_default`. Keep the mapping in one named place (a small map in `pkg/markdown`, not scattered). (3) Frontend: confirm `ReaderArticle`/infobox component renders the produced block (it already renders the extracted infobox — verify no change needed; adjust styling only if required, via tokens). Table-driven tests for each template (present/absent/extra fields) and the category→template selection.
- WHERE:
  Layer `domain`: `pkg/markdown/templates/infobox_{character,country,city,default}.tmpl` (new), `pkg/markdown` (category→template selection map + test).
  Layer `frontend`: `frontend/src/features/reader/*` (verify infobox rendering; token-only styling tweaks if needed).
  Tests: `pkg/markdown/template_infobox_test.go` (new; per-template + selection), a reader test if the component changes.
  Swagger/docs: `README.md` (document the `infobox:` frontmatter key + the category defaults).
- WHY: Standardized fact-boxes are the backbone of a worldbuilding wiki (ruler, capital, allegiance, status). Category-derived defaults mean contributors get structure for free without per-type validation — the ADR-0001/0004 reconciliation in practice.
- References: `docs/adr/0004-infoboxes-and-templates-via-trusted-go-templates.md`, ACK-100 (engine), `pkg/markdown/infobox.go` (existing extraction/shape), `frontend/src/features/reader/`, ACK-040 (categories), `CONTEXT.md` (Infobox).
- Backward compatibility: Yes (additive templates; pages without frontmatter/categories use the generic fallback).
- Status: DONE.

### TODO ACK-102 (NEW): Notice / banner templates (stub, needs-citation, spoiler)

- WHAT: Add a small set of repo-embedded **notice templates** opt-in via frontmatter `notices: [stub, needs-citation, spoiler]` (and/or a per-notice key), rendered by the ACK-100 engine and prepended above the article (after the infobox). Author `notice_stub.tmpl` ("Эта статья — заготовка…"), `notice_needs_citation.tmpl`, `notice_spoiler.tmpl` as markdown callouts the reader already styles. Keep the allowed-notice set in one named list; unknown notice names are ignored (not an error). User-facing notice text must be i18n-ready (use the locale dictionaries from ACK-080/081 on the frontend side if the notice renders client-side; if rendered into markdown server-side, keep the strings in the template files and note they are a future i18n surface). Table-driven tests: each notice renders; unknown names ignored; multiple notices stack in order.
- WHERE:
  Layer `domain`: `pkg/markdown/templates/notice_{stub,needs_citation,spoiler}.tmpl` (new), `pkg/markdown` (allowed-notices list + test).
  Layer `frontend`: `frontend/src/styles/global.css` / reader (callout styling via tokens only, if not already present).
  Tests: `pkg/markdown/template_notice_test.go` (new).
  Swagger/docs: `README.md` (document the `notices:` frontmatter key + allowed values).
- WHY: Stub/needs-citation/spoiler banners are standard wiki maintenance affordances and a cheap payoff of the ACK-100 engine; keeping the set small and allow-listed preserves the trusted-template boundary (ADR-0004).
- References: `docs/adr/0004-infoboxes-and-templates-via-trusted-go-templates.md`, ACK-100, `frontend/src/styles/tokens.css`, ACK-081 (i18n).
- Backward compatibility: Yes (additive; no notices unless frontmatter opts in).
- Status: DONE.

### TODO ACK-103 (NEW): Recent changes — read API + "Свежие правки" UI

- WHAT: Add a **recent-changes** stream of published revisions (gap #3). (1) Backend: a read endpoint `GET /api/v1/wiki/recent-changes?limit=&before=` on `wikiRoutes.Public` returning published `page_revisions` reverse-chronologically (`published_at` desc), each item `{page_id, slug, title, language, revision_id, published_at, published_by, author_name, summary}` (resolve `author_name` via the same author-resolution as ACK-063). Add the `{published_at:-1}` index to the revisions repo `EnsureIndexes` **and** a migration JSON. Cursor pagination by `before=<published_at>` (KISS; no offset). Honor the error-handler gotcha and the response envelope. (2) Frontend: a `/{lang}/recent-changes` route (route table, ACK-070) + a "Свежие правки" view listing changes with page link, author, summary, relative time; add a nav entry. Tests: repository test (order + cursor), handler test (envelope + limit cap), frontend list test.
- WHERE:
  Layer `domain`: `internal/domain/page/service.go` (a `RecentRevisions` query method) or a small `revisions` read method; `internal/domain/page/service_test.go`.
  Layer `repository`: `internal/repository/revisions.go` (reverse-chron query + index), `internal/repository/revisions_test.go`, `migrations/mongodb/2026*_index_revisions_published_at.json` (new).
  Layer `handler`: `internal/handlers/pages.go` or a new `internal/handlers/activity.go` (`GET /recent-changes`), `internal/handlers/routes.go` (register on Public before `RegisterSPA`).
  Layer `frontend`: `frontend/src/app/routes.ts` (`recent-changes` kind), `frontend/src/features/activity/RecentChanges.tsx` (new), `frontend/src/api/client.ts` (`getRecentChanges`).
  Tests: as above + `frontend/src/features/activity/RecentChanges.test.tsx`.
  Swagger/docs: godoc on the handler; `README.md` feature list.
- WHY: A maintainer pulse over approved changes; you already store immutable revisions, so this is one indexed query + a list. Foundation for the Atom feed (ACK-104) and notifications (ACK-111).
- References: `docs/mediawiki-gap.md` (RecentChanges), `internal/repository/revisions.go`, ACK-063 (author resolution), AGENTS.md §5 (indexes, envelope, root routes), `CONTEXT.md` (Recent changes).
- Backward compatibility: Yes (additive read endpoint + route).
- Status: DONE.

### TODO ACK-104 (NEW): Atom feed of recent changes

- WHAT: Expose the ACK-103 recent-changes stream as an **Atom feed** at a root route `GET /feed.atom` (gap #3). Build valid Atom XML (entries = recent published revisions: title, link to the page, updated=`published_at`, author=resolved name, summary). Register the route **before** `RegisterSPA` (or except it in `spa.go` `isAPIPath`) so the SPA catch-all does not swallow it (§5.6). Set `Content-Type: application/atom+xml`. Keep entry count bounded (named const). Optionally per-language via `?lang=`. Handler writes its own body and returns nil (error-handler gotcha). Tests: handler test asserting well-formed Atom (parse it back), correct content-type, and that the route is reachable (not SPA-swallowed).
- WHERE:
  Layer `handler`: `internal/handlers/activity.go` (or `feed.go`, `GET /feed.atom`), `internal/handlers/routes.go` (register at root before `RegisterSPA`), possibly `internal/handlers/spa.go` (`isAPIPath` exception if needed).
  Layer `domain`: reuse the ACK-103 recent-revisions query.
  Tests: `internal/handlers/feed_test.go` (new; parse Atom, content-type, reachability).
  Swagger/docs: `README.md` (feed URL).
- WHY: A standard, low-cost off-site way to follow the wiki; pairs with RecentChanges. Cheap once ACK-103 exists.
- References: `docs/mediawiki-gap.md` (RSS/Atom), ACK-103, AGENTS.md §5.6 (root routes vs SPA), `internal/handlers/spa.go`.
- Backward compatibility: Yes (additive root route).
- Status: DONE.

### TODO ACK-105 (NEW): Wanted / orphan / dead-end page reports

- WHAT: Add three **link-graph reports** (gap #5) computed from the existing graph data. **Wanted** = link targets that resolve to no published page (the `missing` nodes already in the graph). **Orphan** = published pages with zero inbound links (no backlinks). **Dead-end** = published pages with zero outbound links. (1) Backend: add methods on `internal/domain/graph/service.go` (`Wanted`, `Orphans`, `DeadEnds`) computed from the already-built graph (`build`) — reuse adjacency/backlinks; no new storage. Expose `GET /api/v1/wiki/reports/{wanted|orphans|dead-ends}` on Public (or one endpoint with a `kind` param), title-sorted with `pageRussianCollation` semantics where applicable. (2) Frontend: a `/{lang}/reports` view (route table) listing the three reports with counts and page links; nav entry. Tests: graph service tests for each report against a small fixture graph; handler test; frontend list test.
- WHERE:
  Layer `domain`: `internal/domain/graph/service.go` (`Wanted`/`Orphans`/`DeadEnds`), `internal/domain/graph/service_test.go`.
  Layer `handler`: `internal/handlers/graph.go` or `internal/handlers/reports.go` (new), `internal/handlers/routes.go` (Public, before SPA).
  Layer `frontend`: `frontend/src/app/routes.ts` (`reports` kind), `frontend/src/features/reports/Reports.tsx` (new), `frontend/src/api/client.ts` (`getReport`).
  Tests: as above + `frontend/src/features/reports/Reports.test.tsx`.
  Swagger/docs: handler godoc; `README.md`.
- WHY: Directly surfaces worldbuilding gaps — redlinked countries with no page, characters nobody links to, dead-end stubs. Pure aggregations over the graph you already build; very high value-to-effort for a growing lore corpus.
- References: `docs/mediawiki-gap.md` (Wanted/Lonely/Deadend), `internal/domain/graph/service.go` (`build`, adjacency, backlinks), AGENTS.md §5, `CONTEXT.md` (Report).
- Backward compatibility: Yes (additive read endpoints + route).
- Status: DONE.

### TODO ACK-106 (NEW): AllPages / prefix index browse + random page

- WHAT: Add **discovery/navigation** views (gap #8). (1) **AllPages / prefix index**: `GET /api/v1/wiki/pages?prefix=&lang=` already lists pages — extend listing to support an alphabetical, Russian-collated prefix browse (reuse `pageRussianCollation`); a `/{lang}/all` view groups published pages by first letter with optional `?prefix=`. (2) **Random**: `GET /api/v1/wiki/random?lang=` (and optional `?category=`) returns one random published page via Mongo `$sample`; a "Случайная страница" nav action navigates to it. Both on Public. Tests: repository test for prefix/collation and `$sample` returning a published page; handler tests; a frontend test for the AllPages grouping and the random action.
- WHERE:
  Layer `domain`/`repository`: `internal/domain/page/service.go` + `internal/repository/pages.go` (prefix-filtered collated list; `$sample` random; language + optional category filter), `internal/repository/pages_test.go`.
  Layer `handler`: `internal/handlers/pages.go` (extend list; add `GET /random`), `internal/handlers/routes.go`.
  Layer `frontend`: `frontend/src/app/routes.ts` (`all` kind), `frontend/src/features/browse/AllPages.tsx` (new), random nav action in the wiki-nav/global bar, `frontend/src/api/client.ts`.
  Tests: as above + `frontend/src/features/browse/AllPages.test.tsx`.
  Swagger/docs: handler godoc; `README.md`.
- WHY: An alphabetical roster of named entities and a "surprise me" button are strong discovery for a lore wiki; Mongo prefix queries + `$sample` make them near-zero cost.
- References: `docs/mediawiki-gap.md` (AllPages/PrefixIndex/Random), `internal/repository/pages.go` (`pageRussianCollation`, listing), AGENTS.md §5.7.
- Backward compatibility: Yes (additive endpoints + route; existing list behavior preserved).
- Status: DONE.

### TODO ACK-107 (NEW): Page-info panel

- WHAT: Add a **page-info** read view (gap #7): `GET /api/v1/wiki/pages/{slug}/info` returning derived metadata — revision count, distinct contributors (resolved author names), inbound/outbound link counts (from the graph), categories, created/updated timestamps, current revision id, available translations (from the translation group). Compose from existing services (revisions, graph, page) — no new storage. Frontend: an "Информация о странице" view reachable from the article tools/footer (route table or a panel). Honor the envelope + error-handler gotcha. Tests: handler test composing a fixture page's info; frontend render test.
- WHERE:
  Layer `domain`: small read composition in `internal/domain/page/service.go` (or a thin handler-level aggregation) using revisions + graph; `*_test.go`.
  Layer `handler`: `internal/handlers/pages.go` (`GET /pages/:slug/info`), `internal/handlers/routes.go`.
  Layer `frontend`: `frontend/src/features/reader/PageInfo.tsx` (new) + a tools link, `frontend/src/api/client.ts` (`getPageInfo`).
  Tests: `internal/handlers/pages_test.go`, `frontend/src/features/reader/PageInfo.test.tsx`.
  Swagger/docs: handler godoc; `README.md`.
- WHY: Per-page metadata aids navigation and editorial awareness as the corpus grows; pure read composition, high value-to-effort.
- References: `docs/mediawiki-gap.md` (SpecialPageInfo), `internal/domain/graph/service.go` (counts), `internal/repository/revisions.go`, ACK-063 (authors), ACK-027 (translations), `CONTEXT.md` (Page info).
- Backward compatibility: Yes (additive read endpoint + view).
- Status: DONE.

### TODO ACK-108 (NEW): Site statistics dashboard

- WHAT: Add a small **site-statistics** read endpoint `GET /api/v1/wiki/stats` (gap #7): counts of published pages, stub/missing pages, total revisions, images, accounts by role, categories — computed via Mongo aggregations/counts. A "Статистика" view renders them. Public (or moderation-only if the owner prefers; default Public — it's non-sensitive counts). Cache-friendly. Tests: handler test asserting the count shape against a fixture; frontend render test.
- WHERE:
  Layer `domain`/`repository`: count/aggregation helpers in the relevant repos (`pages.go`, `revisions.go`, `accounts.go`), or a small `stats` aggregation; `*_test.go`.
  Layer `handler`: `internal/handlers/site.go` (`GET /stats`) or `internal/handlers/activity.go`, `internal/handlers/routes.go`.
  Layer `frontend`: `frontend/src/features/activity/Stats.tsx` (new) + route/nav, `frontend/src/api/client.ts` (`getStats`).
  Tests: handler + `frontend/src/features/activity/Stats.test.tsx`.
  Swagger/docs: handler godoc; `README.md`.
- WHY: A cheap, motivating overview of the wiki's growth; pure read counts.
- References: `docs/mediawiki-gap.md` (SpecialStatistics), `internal/repository/*`, AGENTS.md §5.10.
- Backward compatibility: Yes (additive read endpoint + view).
- Status: DONE.

### TODO ACK-109 (NEW): Moderation audit log (append-only) + admin view

- WHAT: Add an **append-only audit log** of moderator/admin actions (gap #6). (1) Backend: a new `domain/audit` module + `audit_log` collection with entries `{_id, at, actor_id, actor_name, action, target_type, target_id, summary}` for actions: proposal approve/reject, page delete/rename (if/when added), role/scope change. Write an entry **synchronously** inside the existing actions: in `internal/handlers/moderation.go` (approve/reject) and `internal/handlers/admin_users.go` (role/scope change), call an injected `auditService.Record(...)` after the action succeeds. Wire the service via a `SetAuditService` setter + `audit.NewService(...)` in `runtime.go`; add the `{at:-1}` index in `EnsureIndexes` + a migration. (2) Read: `GET /api/v1/wiki/moderation/audit?limit=&before=` on `wikiRoutes.Moderation` (moderators/admins only), reverse-chron, cursor-paginated. (3) Frontend: an "Журнал действий" view in the moderation/admin area. Tests: audit repo test (append + order), a moderation test asserting an approve writes an audit entry, handler auth test (non-moderator denied), frontend list test.
- WHERE:
  Layer `domain`: `internal/domain/audit/{entity.go,port.go,service.go,errors.go}` (new), `*_test.go`.
  Layer `repository`: `internal/repository/audit.go` (new, `EnsureIndexes`), `internal/repository/audit_test.go`, `migrations/mongodb/2026*_index_audit_log.json` (new).
  Layer `handler`: `internal/handlers/moderation.go` + `internal/handlers/admin_users.go` (emit entries), `internal/handlers/audit.go` (new, `GET /moderation/audit`), `internal/handlers/routes.go`, `internal/app/runtime.go` (`SetAuditService` wiring).
  Layer `frontend`: `frontend/src/features/moderation/AuditLog.tsx` (new) + route/nav, `frontend/src/api/client.ts`.
  Tests: as above + `frontend/src/features/moderation/AuditLog.test.tsx`.
  Swagger/docs: handler godoc; `README.md`.
- WHY: An append-only accountability trail fits the immutable, fully-moderated model perfectly and matters for a multi-contributor family wiki; distinct from per-page content revision history.
- References: `docs/mediawiki-gap.md` (includes/logging), `internal/handlers/{moderation.go,admin_users.go}`, AGENTS.md §5 (service wiring, indexes, scopes), `CONTEXT.md` (Audit log).
- Backward compatibility: Yes (additive collection + endpoint; existing actions unchanged except an extra synchronous write).
- Status: DONE.

### TODO ACK-110 (NEW): Watchlists — follow/unfollow + "Watched pages" view

- WHAT: Add **watchlists** (gap #4, the data half). A new `domain/watch` module + `watches` collection `{_id, account_id, page_id, created_at}` with a unique `{account_id, page_id}` index (in `EnsureIndexes` + migration). Endpoints on an authenticated group (reuse the proposals auth chain): `POST /api/v1/wiki/watches` (body `{page_id}`), `DELETE /api/v1/wiki/watches/{page_id}`, `GET /api/v1/wiki/watches` (the caller's watched pages, with page title/slug). Frontend: a "Следить"/"Не следить" toggle on the article (for logged-in users) and a "Отслеживаемое" view listing watched pages. Wire the service (`SetWatchService` + `runtime.go`). Tests: watch repo test (idempotent follow via unique index, unfollow), handler auth tests (anonymous denied), frontend toggle test.
- WHERE:
  Layer `domain`: `internal/domain/watch/{entity.go,port.go,service.go,errors.go}` (new), `*_test.go`.
  Layer `repository`: `internal/repository/watches.go` (new, `EnsureIndexes` unique compound), `internal/repository/watches_test.go`, `migrations/mongodb/2026*_index_watches.json` (new).
  Layer `handler`: `internal/handlers/watches.go` (new), `internal/handlers/routes.go` (authenticated group), `internal/app/runtime.go` (`SetWatchService`).
  Layer `frontend`: `frontend/src/features/watch/WatchToggle.tsx` + `WatchedPages.tsx` (new) + route/nav, `frontend/src/api/client.ts`.
  Tests: as above + `frontend/src/features/watch/WatchToggle.test.tsx`.
  Swagger/docs: handler godoc; `README.md`.
- WHY: "Follow a page" is the prerequisite data for notifications (ACK-111) and useful on its own; a unique compound index makes follow idempotent with no read-modify-write.
- References: `docs/mediawiki-gap.md` (watchlists), AGENTS.md §5 (service wiring, indexes, scopes), `CONTEXT.md` (Watchlist).
- Backward compatibility: Yes (additive module + endpoints).
- Status: DONE.

### TODO ACK-111 (NEW): Notifications — in-app inbox + optional synchronous email

- WHAT: Add **notifications** (gap #4, the delivery half) per ADR-0005. (1) A `domain/notification` module + `notifications` collection `{_id, account_id, kind, target_type, target_id, summary, read, created_at}` (index `{account_id, read, created_at:-1}` + migration). (2) **Emit synchronously**: when a moderator approves/rejects a proposal (`internal/handlers/moderation.go`), notify the proposal's author; when a page publishes, notify its watchers (query ACK-110 `watches` for that page, write one notification each) — all inside the request, no job queue. (3) **Optional email**: if SMTP is configured, also send each notification by email **inline, best-effort** (log+continue on failure; never fail the moderation action) — reuse/finish the email sender (`internal/email/confirmation.go` / ACK-064; this resolves ACK-064 toward keeping the sender, config-gated). (4) Read/mark: `GET /api/v1/wiki/notifications` (caller's, unread first), `POST /api/v1/wiki/notifications/{id}/read` (and a mark-all). Frontend: a bell with unread count + a dropdown/inbox. Wire `SetNotificationService`. Tests: approve writes an author notification; publishing a watched page notifies watchers; email send failure does not fail approval (mock sender erroring); handler auth tests; frontend bell test.
- WHERE:
  Layer `domain`: `internal/domain/notification/{entity.go,port.go,service.go,errors.go}` (new), `*_test.go`; depends on `domain/watch` (ACK-110) for the watcher fan-out (inject a watcher-lister port).
  Layer `repository`: `internal/repository/notifications.go` (new, `EnsureIndexes`), `*_test.go`, `migrations/mongodb/2026*_index_notifications.json` (new).
  Layer `handler`: `internal/handlers/moderation.go` (emit on approve/reject + publish), `internal/handlers/notifications.go` (new, list/read), `internal/handlers/routes.go`, `internal/app/runtime.go` (`SetNotificationService`; pass the SMTP sender when configured).
  Layer `email`: `internal/email/confirmation.go` (reuse/generalize the sender; config-gated), cf. ACK-064.
  Layer `frontend`: `frontend/src/features/notifications/NotificationsBell.tsx` (new) in the global bar, `frontend/src/api/client.ts`.
  Tests: as above + `frontend/src/features/notifications/NotificationsBell.test.tsx`.
  Swagger/docs: handler godoc; `README.md`; note ADR-0005 + the ACK-064 resolution.
- WHY: Closes the loop for contributors ("your proposal was approved/rejected") and watchers, which is what makes inviting more people work; synchronous + optional-inline-email keeps it within the no-job-queue, no-required-SMTP constraints (ADR-0005).
- References: `docs/adr/0005-in-app-notifications-synchronous-email-no-job-queue.md`, ACK-110 (watches), ACK-103 (publish events), ACK-064 (email sender), `internal/handlers/moderation.go`, AGENTS.md §5, `CONTEXT.md` (Notification).
- Backward compatibility: Yes (additive; email only when SMTP configured, best-effort).
- Status: DONE.

---

## Phase 19 — Deployment: GitHub image build + GitOps autodeploy (match backend-ig / brf.im)

> Brings `fandom` in line with the house deployment pattern (verified against `../backend-ig` and `../brf.im`): a
> **tag-based GitOps pull model**. On a `v*.*.*` git tag, CI builds + pushes the GHCR image, then bumps the image tag in
> the central **`InsideGallery/k8s`** repo; **ArgoCD** (an ApplicationSet auto-discovering `services/*/*`) syncs it into
> the cluster — there is **no `kubectl`/KUBECONFIG in CI**. `fandom` already has a working multi-stage `Containerfile`
> (builds `wiki` + `migrate`, image `ghcr.io/insidegallery/fandom-wiki`), a CI **gate** (`.github/workflows/ci.yml`), and
> a rich standalone `deploy/helm` chart (with migrate-job + backup-cronjob). What's missing is the image-build/push
> workflow, the autodeploy wiring, and the central-repo service manifest. **Note:** `../k8s` is a *separate git repo*;
> tasks ACK-132/133 author files there (a separate PR/commit), so the "keep changes unstaged in fandom" rule does not
> apply to them — keep a reference copy + runbook under `fandom/deploy/` as well.

### TODO ACK-130 (NEW): GitHub Actions — build + push the image on a version tag

- WHAT: Add `fandom/.github/workflows/deploy.yml` triggered `on: push: tags: ['v*.*.*']` (do NOT trigger on branch merge — releases are by tag, like the siblings). A `push-image` job: checks out, logs in to GHCR (`docker login ghcr.io -u insidegallery --password-stdin` using `secrets.DEPLOY_GHCR_TOKEN` with fallback to `secrets.GIT_TOKEN`), sets `RELEASE_VERSION=${GITHUB_REF#refs/*/}`, and **builds the existing `Containerfile`** → `docker build -f Containerfile -t ghcr.io/insidegallery/fandom-wiki:${RELEASE_VERSION} .` → `docker push` (model on `../brf.im/.github/workflows/deploy.yml`; fandom uses a `Containerfile`, so pass `-f Containerfile`). Pass build args/env the Containerfile needs: `GOPRIVATE=github.com/InsideGallery,github.com/FrogoAI` and any token for private `go get` (a `GIT_TOKEN`-based `GOFLAGS`/`.netrc` or `git config insteadOf`, mirroring how backend-ig handles private modules). **No `latest` tag** — one image per semver tag. Keep `ci.yml` as the PR/main gate (unchanged). Document the required repo secrets in the workflow header.
- WHERE:
  Layer `deploy`: `fandom/.github/workflows/deploy.yml` (new).
  Layer `handler`/`domain`/`repository`: n/a.
  Tests: workflow is YAML-validated by being well-formed; (optional) `act`/lint not required. A README note that pushing `vX.Y.Z` ships a release.
  Swagger/docs: `fandom/docs/runbook-deploy.md` (new) — release-by-tag procedure + required secrets; `fandom/README.md` deployment section.
- WHY: Without an image-build workflow there is nothing to deploy; matching the siblings' tag-based GHCR build keeps releases reproducible and version-pinned (no floating `latest`, consistent with ACK-052).
- References: `../brf.im/.github/workflows/deploy.yml` (docker build/push template), `../backend-ig/.github/workflows/deploy.yml` + `../backend-ig/Makefile` (release-* targets, private-module handling), `fandom/Containerfile`, `fandom/.github/workflows/ci.yml`, `docs/aic.md` (H11).
- Backward compatibility: Yes (additive workflow; CI gate unchanged).
- Status: DONE.

### TODO ACK-131 (NEW): GitHub Actions — autodeploy job that bumps the central k8s repo

- WHAT: Add a second job `deploy` to `fandom/.github/workflows/deploy.yml`, `needs: [push-image]`, that performs the GitOps tag-bump exactly like the siblings: `git clone https://x-access-token:${DEPLOY_K8S_REPO_TOKEN}@github.com/InsideGallery/k8s.git` (fallback `GIT_TOKEN`), then `cd k8s && ./update_version.sh --no-commit ${RELEASE_VERSION} wiki` (the service key from ACK-132), then `git add services/Fandom/wiki/values.yaml`, `git commit -m "Update fandom wiki to ${RELEASE_VERSION}"`, `git push`. ArgoCD does the cluster apply — no `kubectl` here. Configure git author identity for the bot commit. Guard so the job only runs on tag builds. Document the `DEPLOY_K8S_REPO_TOKEN` secret (write access to `InsideGallery/k8s`).
- WHERE:
  Layer `deploy`: `fandom/.github/workflows/deploy.yml` (add `deploy` job).
  Tests: n/a (CI-only); a runbook note describing the end-to-end tag → bump → ArgoCD sync flow.
  Swagger/docs: `fandom/docs/runbook-deploy.md` (the autodeploy flow + secret).
- WHY: This is the "autodeploy" half — a merged-then-tagged release automatically reaches the cluster via ArgoCD, with zero manual `kubectl`, identical to `backend-ig`/`brf.im`.
- References: `../backend-ig/.github/workflows/deploy.yml` (the `deploy` job), `../brf.im/.github/workflows/deploy.yml`, `../k8s/update_version.sh`, `../k8s/argocd/services-applicationset.yaml`, ACK-132.
- Backward compatibility: Yes (additive job).
- Status: DONE.

### TODO ACK-132 (NEW): Central k8s service chart for fandom (in the `InsideGallery/k8s` repo)

- WHAT: In the **separate `../k8s` repo**, add `services/Fandom/wiki/Chart.yaml` + `values.yaml` as a **thin wrapper on the shared `charts/service`** chart (mirror `../k8s/services/BrfIM/brfim/`): `Chart.yaml` declares a dependency `name: service, version: 0.1.0, repository: "file://../../../charts/service"`; `values.yaml` populates the `service:` key — `image.repository: ghcr.io/insidegallery/fandom-wiki`, `image.tag: <vX.Y.Z>` (bumped by `update_version.sh`), `replicas: 2`, ports `http:8080` + `monitor:8011`, probes on the `monitor` port at fandom's paths (`/startupz` `/livez` `/readyz`), `ingress.host: fandom.weavers.team` (the **real, DNS-configured** production host — already owned and pointed by the maintainer; do NOT use an `example.com` placeholder, cf. ACK-052) with `className: nginx` + `cert-manager.io/cluster-issuer: letsencrypt-prod` and TLS secret `fandom-weavers-team-tls` (the house `<host with "." → "-">-tls` derivation), `secrets: [wiki-secrets]` (envFrom a pre-created Secret), and a `configmap:` with `APP_ADDR=:8080`, `APP_MONITOR_ADDR=:8011`, `WIKI_PUBLIC_BASE_URL=https://fandom.weavers.team`, `WIKI_CORS_ORIGINS=https://fandom.weavers.team` (cf. ACK-053), `OTEL_SERVICE_NAME: wiki`, `OTEL_SERVICE_VERSION` (auto-bumped), the shared Alloy OTEL endpoint, `DEPLOYMENT_ENVIRONMENT: production`, and the non-secret `MONGO_*`/`S3_*` keys (incl. `S3_PUBLIC_BASE_URL` on the same host if media is served same-origin). Wire ArgoCD: add a `Fandom → fandom` namespace case to `../k8s/argocd/services-applicationset.yaml` and the `fandom` namespace to `../k8s/argocd/project.yaml` destinations (OR place the service under the existing `InsideGallery/` org folder to reuse its namespace mapping — pick one and note it). **Also commit a reference copy** of `Chart.yaml`/`values.yaml` under `fandom/deploy/k8s-service/` so the intended manifest is reviewable from this repo. Validate with `helm dependency build` + `helm template` on the wrapper.
- WHERE:
  Layer `deploy`: `../k8s/services/Fandom/wiki/{Chart.yaml,values.yaml}` (new, separate repo), `../k8s/argocd/services-applicationset.yaml` (namespace case), `../k8s/argocd/project.yaml` (namespace), `fandom/deploy/k8s-service/{Chart.yaml,values.yaml}` (reference copy in this repo).
  Tests: `helm dependency build && helm template` on the wrapper renders Deployment/Service/Ingress/ConfigMap; assert image repo + probe paths + ingress host.
  Swagger/docs: `fandom/docs/runbook-deploy.md` (which repo holds what; how to add the service folder).
- WHY: ArgoCD's ApplicationSet auto-discovers `services/*/*`, so a native thin-wrapper folder is all that's needed to make fandom a managed app — looking exactly like the siblings and reusing the shared chart's Deployment/Service/Ingress.
- References: `../k8s/services/BrfIM/brfim/{Chart.yaml,values.yaml}`, `../k8s/charts/service/` (templates + values), `../k8s/argocd/{services-applicationset.yaml,project.yaml}`, `fandom/Containerfile` (ports/healthcheck), `fandom/deploy/helm/values.yaml` (existing values to translate).
- Backward compatibility: Yes (additive new service in the GitOps repo; no existing service touched).
- Status: DONE.

### TODO ACK-133 (NEW): Cluster prerequisites — migrations, secrets, backups for the thin chart

- WHAT: The shared `charts/service` chart has **no migrate-job or backup-cronjob** (fandom's standalone `deploy/helm` does). Close that gap for the GitOps deployment: (1) **Migrations** — run the image's `migrate` binary as an **ArgoCD PreSync hook Job** (or an initContainer on the Deployment via `charts/service` values if it supports one) using `SERVICE=migrate` against the same env/secrets; define it as an extra manifest in `../k8s/services/Fandom/wiki/` (or as a Helm hook). (2) **Namespace prerequisites** — document and template the out-of-band Secrets that must pre-exist: `wiki-secrets` (keys `WIKI_JWT_SECRET`, `MONGO_USER`, `MONGO_PASS`, `S3_ACCESS_KEY`, `S3_SECRET_KEY`, `WIKI_BOOTSTRAP_ADMIN_*`) and the `ghcr-login-secret` image-pull secret. (3) **Backups** — port the existing `deploy/helm/templates/backup-cronjob.yaml` (Mongo + MinIO backup) into a small CronJob manifest alongside the service, or explicitly decide backups run elsewhere — do NOT silently drop the backup capability that `deploy/helm` already provides (cf. ACK-025 / `docs/runbook-backup-restore.md`). Write the whole cluster bring-up (secrets creation → first sync → migrations → verify) into the deploy runbook.
- WHERE:
  Layer `deploy`: `../k8s/services/Fandom/wiki/migrate-job.yaml` (or hook), `../k8s/services/Fandom/wiki/backup-cronjob.yaml` (ported), `fandom/deploy/k8s-service/` (reference copies), `fandom/docs/runbook-deploy.md` (bring-up procedure + required secrets).
  Layer `handler`/`domain`/`repository`: n/a (reuses the `migrate` binary already in the image).
  Tests: `helm template`/`kubectl --dry-run=client` renders the migrate Job + cronjob; runbook steps are explicit.
  Swagger/docs: `fandom/docs/runbook-deploy.md`, cross-ref `fandom/docs/runbook-backup-restore.md` and `fandom/docs/runbook-secrets.md`.
- WHY: A deploy that applies the Deployment but never runs migrations, or that drops the existing automated backups, is a regression hidden by "it deployed". Making migrations a PreSync hook and keeping backups preserves the operational guarantees `deploy/helm` already had while still using the native thin chart.
- References: `fandom/deploy/helm/templates/{migrate-job.yaml,backup-cronjob.yaml,secret.yaml}`, `../k8s/charts/service/templates/`, `fandom/Containerfile` (`SERVICE=migrate`), `fandom/docs/runbook-backup-restore.md`, ACK-025, ACK-052.
- Backward compatibility: Yes (additive cluster manifests; preserves existing migrate/backup behavior).
- Status: DONE.

---

## Phase 20 — Reader UX: create-on-missing, real DB search, bounded sidebar

> Three owner-requested reader/editor improvements. Frontend-only unless a task says otherwise; run the full build/lint/
> test + Playwright gates after each. Much of the "missing → propose" flow already exists (inline missing wikilinks and
> missing *translations* route to propose via `onProposeMissing`/`MissingPageState` in `ReaderArticle.tsx`); these tasks
> close the remaining gaps: a **direct URL to a non-existent page**, an explicit **create-page button**, **content** (not
> just title) search via MongoDB, and a **sidebar that no longer lists every page**.

### TODO ACK-140 (NEW): Direct-URL 404 → "propose this page" state (not a generic error)

- WHAT: When a reader opens a URL for a page that does not exist (e.g. `/{lang}/pages/belaur`), show a **"create this page" call-to-action**, not the generic "Не удалось загрузить страницу." error. In `frontend/src/app/AppShell.tsx`, the page-fetch `catch` currently funnels every failure into `readerError`; distinguish a **404** (`WikiApiError.status === 404`, the typed error the client already carries) from other errors and set a dedicated `pageMissing` state with the requested slug. Render a missing-page panel (reuse/extend `MissingPageState` + `missingDefaults` from `ReaderArticle.tsx`) reading e.g. "Страницы «belaur» пока нет — создать" with a button → `navigateToRoute({ kind: 'newProposal', slug, title: <humanized slug> })`. **Login-aware:** if the user is not authenticated, the button routes to `login` (then on to `newProposal`), mirroring the existing propose-gating. Keep real errors (network/500) showing the error message. Add a Vitest test (404 slug renders the CTA, not the error; click → newProposal with defaults; anonymous → login) and a Playwright `create-missing-page.spec.ts` (open a nonexistent slug → CTA visible).
- WHERE:
  Layer `frontend`: `frontend/src/app/AppShell.tsx` (404 detection + `pageMissing` state + render), `frontend/src/features/reader/ReaderArticle.tsx` (generalize `MissingPageState` to a "create page" variant, not only "create translation"), `frontend/src/api/client.ts` (ensure `WikiApiError.status` is surfaced for `getPage`).
  Tests: `frontend/src/app/AppShell.test.tsx` (404 → CTA), `frontend/e2e/create-missing-page.spec.ts` (new).
  Swagger/docs: `README.md` (note: opening a nonexistent page invites creating it).
- WHY: The owner's example (`/pages/belaur`) must invite creation, the core wiki affordance, instead of looking broken. The backend already 404s correctly and the propose flow already exists — this is the missing front-door.
- References: `frontend/src/app/AppShell.tsx` (page fetch `catch`, `readerError`), `frontend/src/features/reader/ReaderArticle.tsx` (`MissingPageState`, `missingDefaults`, `is_stub`), `frontend/src/api/client.ts` (`WikiApiError.status`), ACK-065 (401/status handling), `CONTEXT.md` (Stub/missing).
- Backward compatibility: Yes (additive UX state; existing pages unaffected).
- Status: DONE.

### TODO ACK-141 (NEW): Explicit "Create page" button for logged-in users + confirm red-link propose

- WHAT: (1) Add a clearly-labeled **"Создать страницу"** action visible **only to authenticated users**, in the global top bar personal-tools area (`TopBar`) and/or the left wiki-nav, → `navigateToRoute({ kind: 'newProposal' })` in new-page mode (empty title/body). Today only a generic "Предложить правку" (`onPropose`) exists; make new-page creation a first-class, discoverable button gated on `auth` state. (2) **Confirm** the inline red-link flow for the owner's `[[Браур]]` example: clicking a `.missing-link` already calls `onProposeMissing` → `newProposal` with the target slug + title prefilled (`ReaderArticle.tsx`); verify it resolves the undefined page (e.g. `braur`) and opens the proposal prefilled, and lock it with a Playwright assertion. Use i18n keys (ACK-081) for the new button label.
- WHERE:
  Layer `frontend`: `frontend/src/features/chrome/TopBar.tsx` (create-page button, auth-gated) and/or the wiki-nav rail, `frontend/src/app/AppShell.tsx` (wire the handler), `frontend/src/i18n/*` (label key).
  Tests: `frontend/src/features/chrome/TopBar.test.tsx` (button shown only when logged in → newProposal), `frontend/e2e/propose-flow.spec.ts` (extend: click a missing `[[link]]` → prefilled proposal).
  Swagger/docs: `README.md` (creating pages).
- WHY: The owner asked for an explicit create-page button when logged in, and for red links to invite creation; the data flow exists but the affordance must be discoverable and verified end-to-end.
- References: `frontend/src/app/AppShell.tsx` (`onPropose`, `newProposal`), `frontend/src/features/reader/ReaderArticle.tsx` (`missing-link`, `onProposeMissing`, `missingDefaults`), ACK-081 (i18n), ACK-140.
- Backward compatibility: Yes (additive button; existing propose unchanged).
- Status: DONE.

### TODO ACK-142 (NEW): MongoDB content search (index page body, not just title/slug)

- WHAT: Make search query page **content**, not only `title`+`slug`. Today the Mongo `$text` index (`pages_text_search`, `internal/repository/pages.go` `pagesTextIndexModel`) covers only `title` and `slug`. Add a **derived `search_text` field** on the `pages` document — title + headings + the **plain-text** of the body (strip markdown/HTML; reuse what `markdown.Render` already extracts: headings, and a plain-text pass over the rendered HTML) — produced in the publish path (`internal/domain/page/service.go` `PublishRevision`, §5.9 derived-fields-through-publish) and stored on the page. Extend `pagesTextIndexModel` to include `search_text` (keep `title` higher weight via `SetWeights`), add the index to `EnsureIndexes` **and** a migration JSON; the existing `pageSearchQuery` `$text` + score sort keeps working. Note in the deferred backlog that **Elasticsearch** is the planned future upgrade (this is the "MongoDB for now" step). Tests: a word appearing only in the body finds the page; title matches still rank first; existing search tests stay green.
- WHERE:
  Layer `domain`: `internal/domain/page/{entity.go,service.go}` (add `SearchText` field; populate in `PublishRevision`), `internal/domain/page/service_test.go`.
  Layer `repository`: `internal/repository/pages.go` (`pagesTextIndexModel` + weights; `pageSearchQuery` unchanged), `internal/repository/pages_test.go`, `migrations/mongodb/2026*_index_pages_search_text.json` (new).
  Layer `markdown`: `pkg/markdown` (a small plain-text extractor helper if not already present), `pkg/markdown/*_test.go`.
  Tests: as above (body-only term found; ranking).
  Swagger/docs: update `SearchPages` godoc; note Elasticsearch as the future path.
- WHY: Real search must find pages by their content, not just their titles — essential once there are hundreds of pages. A denormalized `search_text` + the existing `$text` index is the KISS MongoDB answer; Elasticsearch is deferred until scale demands it.
- References: `internal/repository/pages.go` (`pagesTextIndexModel`, `pageSearchQuery`, `$text`/`score`), `internal/domain/page/service.go` (`PublishRevision`), `pkg/markdown/render.go` (headings/HTML), AGENTS.md §5.9, deferred backlog (Elasticsearch).
- Backward compatibility: Yes (additive field + index; old pages get `search_text` on next publish, a one-off backfill can re-render — note it).
- Status: DONE.

### TODO ACK-143 (NEW): Bounded sidebar — stop loading and listing every page

- WHAT: The sidebar must not list all pages (there may be hundreds). Today `AppShell.tsx` bulk-loads `listPages(lang, {limit: 100})` and the sidebar renders the whole `sortedPages` list when not searching. Change it to a **bounded** sidebar: show a small set — **recent changes (top N)** (reuse ACK-103) plus a **"Все страницы"** link to the AllPages view (ACK-106) — instead of the full list; the header **search** (already server-side via `/search`) drives result listings. Remove the bulk all-pages fetch used only to populate the sidebar. Repoint the two things that currently depend on the full in-memory list: **`homeSlug`** → take it from `/site` `main_page_slug` (already fetched) instead of `sortedPages[0]`; **Random page** → call the `/random` endpoint (ACK-106) instead of picking from `sortedPages`. Keep search results rendering in the list area. Tests: sidebar renders ≤ N recent items + an All-pages link and does NOT fetch the full list; search still populates results; home + random no longer depend on a full page list.
- WHERE:
  Layer `frontend`: `frontend/src/app/AppShell.tsx` (drop bulk `listPages`; recent-N + All-pages link; `homeSlug` from `/site`; random via `/random`), `frontend/src/features/search/PageListSidebar.tsx` (bounded render + All-pages link), `frontend/src/api/client.ts` (use recent-changes/random endpoints).
  Tests: `frontend/src/app/AppShell.test.tsx` + `frontend/src/features/search/PageListSidebar.test.tsx` (bounded list, no full fetch), e2e sanity.
  Swagger/docs: none.
- WHY: Loading and listing every page does not scale to hundreds and makes the sidebar a wall of links; a bounded recent list + search + AllPages is the standard wiki navigation model and removes a full-collection fetch on every load. Depends on ACK-103 (recent changes) and ACK-106 (AllPages + `/random`).
- References: `frontend/src/app/AppShell.tsx` (`pageLimit`, `sortedPages`, `sidebarPages`, `homeSlug`, random), `frontend/src/features/search/PageListSidebar.tsx`, ACK-103, ACK-106, ACK-037/site endpoint.
- Backward compatibility: Yes (navigation reshaped; all pages still reachable via search + AllPages).
- Status: DONE.

### TODO ACK-144 (NEW): Header search must show server query results — drop the client-side re-filter

- WHAT: The header search already calls the backend (`wikiApiClient.searchPages(lang, {q, limit})` → `/{lang}/search`, the MongoDB `$text` search that ACK-142 — currently `TAKEN` — extends to page **content**). But `frontend/src/features/search/PageListSidebar.tsx` then applies a **second, client-side filter** `filterPages(sortPagesByTitle(pages), query)` (line ~33) that keeps only pages whose **title or slug** contains the query substring. That silently **drops any server result that matched on body/content** but not on title/slug — defeating the DB content search. Fix: when a query is active, the sidebar must render the **server result set as-is** (it is already passed in via `sidebarPages = query ? searchResults : …` in `AppShell.tsx`) and must **not** re-filter or re-rank it — preserve the server's order (relevance/`$text` score), do not re-sort by title. Remove the `filterPages` call from the render path; delete the `filterPages` helper and its test if nothing else uses it (it's a leftover client-side search). Keep the empty/`isSearching`/`searchError` states driven by the server query ("Ничего не найдено" when results are empty, not a filtered-to-zero local list). Do NOT touch ACK-142 (it is `TAKEN`) — this is the frontend half that makes the backend content search actually visible. Update the sidebar tests: a result whose body matched but whose title/slug does NOT contain the query is still shown; an empty server result renders the no-results state; non-query state shows the (bounded) list unchanged.
- WHERE:
  Layer `frontend`: `frontend/src/features/search/PageListSidebar.tsx` (remove `filterPages` from render; delete the helper if unused; preserve server order when `query` is set), `frontend/src/app/AppShell.tsx` (confirm `searchResults` are passed unmodified and server order is preserved — avoid `sortPagesByTitle` over query results), `frontend/src/features/search/PageListSidebar.test.tsx` (content-match shown; no-results state; non-query list).
  Tests: as above.
  Swagger/docs: none.
- WHY: Search must reflect the database query, not a local substring filter. Once ACK-142 indexes page content, the client-side `filterPages` actively hides correct results (a page found by its body text disappears because its title doesn't contain the term) — making the new content search look broken. Removing the re-filter is the frontend complement to the TAKEN backend task.
- References: `frontend/src/features/search/PageListSidebar.tsx` (`filterPages` ~L86-98, used ~L33), `frontend/src/app/AppShell.tsx` (`searchPages` effect, `sidebarPages`, `searchResults`), ACK-142 (TAKEN; backend content search), ACK-143 (bounded sidebar).
- Backward compatibility: Yes (frontend-only; search now shows all server matches instead of a narrowed subset).
- Status: DONE.

---

## Phase 21 — CRITICAL: language / routing / slug redesign (owner-found 2026-06-28)

> Owner manual testing surfaced blocking issues; root causes confirmed by code + migration inspection during the
> 2026-06-28 examination. The owner approved a **Wikipedia-style** model: native-title routes, the page **title is the
> single source of truth** (slug = its URL rendering, no transliteration), and a **typed, validated translation key**
> (`translation_group`) links a page's translations across languages (the Wikidata-sitelink analog — translated titles
> differ, so the link is an explicit shared key, not a slug match).
>
> **Applied this session** (verified: backend `go build`/`go test`/`golangci-lint` + frontend `build`/`lint`/`test` all green):
> - `pkg/markdown.NativeSlug` (preserves native script, identity on ASCII); `internal/domain/page.NormalizeSlug` now
>   derives the slug from the **title** (unified title/slug). `markdown.Slug` (transliteration) kept only as a wikilink
>   match key. Typed translation key validated via `page.ValidateTranslationKey` / normalized in `NormalizeForCreate`.
> - Migration `202606300001_native_title_slugs_language_backfill.json`: backfills `language:"ru"` on pre-language pages
>   + revisions (**root cause of "no page opens in any language"**) and converts the 7 seeded articles to native-title
>   slugs + ASCII translation keys.
> - Frontend `defaultLang='en'` (unprefixed `/` → `/en/`); `GET /wiki/site` returns `main_pages` (per-language main
>   slug from the main-page translation group, config `WIKI_MAIN_PAGE_TRANSLATION_KEY`); SPA resolves the home page per
>   content language.
> - Language switcher changes **UI + content** language and navigates to the current page's translation (existing → open;
>   missing → create-translation proposal carrying the shared key; else that language's home); restyled from a bare
>   `<select>` to a styled pill control.

### TODO ACK-160 (REVIEW): Tests for per-language home + switcher language navigation

- WHAT: Cover the Phase-21 behavior with tests. (1) `internal/handlers/site_test.go`: assert `GET /wiki/site` returns `main_pages` per language (inject a fake `pageService` whose `GetTranslations(mainPageTransKey)` returns ru+en main pages). (2) `frontend/src/features/chrome/TopBar.test.tsx`: assert selecting a locale calls `onSelectLanguage` (not just `setLocale`). (3) `frontend/src/app/AppShell.test.tsx`: switching language on a reader page with an existing translation navigates to that translation's slug; with no translation but a `translation_group` opens `newProposal` carrying `language`+`translationGroup`+`title`; otherwise lands on that language's home. (4) A Playwright `e2e/language-switch.spec.ts` opening `/` asserts the English main page renders and switching to RU navigates.
- WHERE:
  Layer `handler`: `internal/handlers/site_test.go`.
  Layer `frontend`: `frontend/src/features/chrome/TopBar.test.tsx`, `frontend/src/app/AppShell.test.tsx`, `frontend/e2e/language-switch.spec.ts` (new).
  Tests: as above.
  Swagger/docs: none.
- WHY: The switcher-navigation + per-language home are new owner-critical behavior shipped without dedicated tests; lock them so they cannot regress.
- References: `internal/handlers/site.go` (`GetSiteInfo`, `main_pages`), `frontend/src/app/AppShell.tsx` (`selectLanguage`, `homeSlug`), `frontend/src/features/chrome/TopBar.tsx`, ADR-0003.
- Backward compatibility: Yes (tests only).
- Status: DONE.

### TODO ACK-161 (REVIEW): Nativize seeded revision slugs + verify red-link target uses native title

- WHAT: (1) The backfill migration `202606300001` nativized the **page** slugs but seeded `page_revisions` keep their old ASCII `slug` (only `language` was backfilled). Add a forward migration that `$set`s each seeded revision's `slug` to the native title (match by `page_id`), so the История/revision view and any revision-derived link is consistent with the page slug. (2) Verify the unresolved-wikilink (red-link) path: `pkg/markdown` resolves an unresolved target's `Slug` via `markdown.Slug` (transliteration), so a red link to `[[Браур]]` currently points at `braur`, not the native `Браур`; align the unresolved-link slug with `NativeSlug` so creating a missing page lands at its native title (the owner's `[[Браур]]` example). Add a markdown test.
- WHERE:
  Layer `deploy`: `migrations/mongodb/2026*_revision_native_slugs.json` (new).
  Layer `domain` (markdown): `pkg/markdown/wikilink.go` (unresolved-link slug via `NativeSlug`), `pkg/markdown/*_test.go`.
  Tests: markdown red-link slug test; a migrate smoke note.
  Swagger/docs: none.
- WHY: Consistency of the native-title model across revisions and red links; the owner specifically wants red links to invite creating the page at its native title.
- References: `migrations/mongodb/202606300001_native_title_slugs_language_backfill.json`, `pkg/markdown/wikilink.go` (`resolver`, `Slug`), `internal/domain/page/entity.go` (`NormalizeSlug`/`NativeSlug`).
- Backward compatibility: Yes (additive migration; slug field already exists).
- Status: DONE.

### TODO ACK-162 (REVIEW): Update ADR-0003 + CONTEXT.md for the native-title model

- WHAT: ADR-0003 and CONTEXT.md describe transliterated slugs; the model is now **native-title routes + title-as-source-of-truth + typed translation key**. Revise ADR-0003 (and `CONTEXT.md` Slug/Translation-group entries, and CLAUDE.md §5.7/§5.13 where slugs are described) to record: URLs are `/{lang}/pages/{native-title}`; `markdown.Slug` (transliteration) is only a wikilink match key; `translation_group` is a typed, validated cross-language key (Wikidata-sitelink analog). Note `WIKI_MAIN_PAGE_TRANSLATION_KEY` and per-language home resolution.
- WHERE:
  Swagger/docs: `docs/adr/0003-language-url-scheme-and-english-base.md`, `CONTEXT.md`, `CLAUDE.md`/`AGENTS.md` §5.
- WHY: Docs now contradict the code (CLAUDE.md §9: doc/code conflicts must be resolved). Future agents will otherwise re-introduce transliteration.
- References: `docs/adr/0003-language-url-scheme-and-english-base.md`, `pkg/markdown/slug.go`, `internal/domain/page/entity.go`.
- Backward compatibility: Yes (docs only).
- Status: DONE.

---

## Phase 22 — Examination remediation (independent review of all DONE tasks, 2026-06-28)

> An independent review re-verified every Phase 0–20 `DONE` block against its spec. **Gates were green** (backend
> `go build`/`go test`/`golangci-lint`, frontend `build`/`lint`/`test` — 204 FE tests). **Caveat (STRUCT):** repository
> tests here are query-shape unit tests + in-memory `MemRepo` fakes — **no integration test exercises a real MongoDB**
> (collation, `$text`, `$sample`, `$unwind`, partial/multikey/unique indexes, unique-constraint idempotency). Many
> Phase 11/18/20 behaviors are therefore validated only by query *shape*, not real DB behavior — consider a
> testcontainers-based smoke suite. The actionable findings are below; LOW nits follow as notes.

### TODO ACK-150 (REVIEW, HIGH): ACK-060 was not actually done — seed the inert system-author account + add `Name`

- WHAT: ACK-060 is marked DONE but its deliverables are **absent**: there is **no** `2026*_seed_system_author_account.json` migration, and no `Name` field on `account.Account`. So `published_by:"system-author"` in `202606210001_seed_ackordion_articles.json`, `202606270001_seed_main_page.json`, and `202606280001_seed_main_page_en.json` are **dangling references**. Add the forward migration that upserts `_id:"system-author"`, `password:null` (login-disabled), `role_id:"reader"`, `name:"Система"`; add the additive `Name string` field (`bson:"name,omitempty"`) to `internal/domain/account/entity.go`; add a migrate smoke test asserting the account exists, is inert, and has `reader` role.
- WHERE:
  Layer `domain`: `internal/domain/account/entity.go` (`Name`).
  Layer `deploy`: `migrations/mongodb/2026*_seed_system_author_account.json` (new).
  Tests: `cmd/migrate/main_test.go` (account exists + inert + reader).
  Swagger/docs: `docs/runbook-secrets.md` note.
- WHY: The exact dangling-`published_by` bug Phase 9.6 was created to prevent; author resolution (ACK-063) and revision history show an unresolvable author.
- References: ACK-060, `internal/domain/account/entity.go`, `internal/repository/accounts.go`, the three seed migrations.
- Backward compatibility: Yes (additive seed + field).
- Status: DONE.

### TODO ACK-151 (REVIEW, MED): Delete the inherited gallery role set (ACK-054 clause 4 missed)

- WHAT: ACK-054 required deleting the gallery role set in `pkg/storage/models/role.go`, but `PredefinedRoles()` (roles `passport-manager`/`art-moderator`/`platform-admin` with `/v1/art/...` scopes) plus consts `RoleIDPassportManager`/`RoleIDArtModerator`/`RoleIDPlatformAdmin` remain — dead, unreferenced (the wiki uses `internal/domain/account/roles.go`). `grep` to confirm unreferenced, then delete the func + the three consts (keep `RoleIDSuperadmin` + the `Role` struct). Run build+test+lint.
- WHERE: `pkg/storage/models/role.go`; `pkg/PROVENANCE.md` note.
- WHY: Dead inherited authz surface (KISS / attack surface).
- References: ACK-054, `pkg/storage/models/role.go:35-86`, `internal/domain/account/roles.go`.
- Backward compatibility: Yes (removing unreachable code).
- Status: DONE.

### TODO ACK-152 (REVIEW, MED): Mirror the `redirect_target_1` partial index as a migration (+ runner support)

- WHAT: ACK-044 added the partial index `redirect_target_1` (`partialFilterExpression`) to `pages.EnsureIndexes` but **no migration mirrors it** (convention: indexes in both places), because `pkg/mongomigrate` `operationSpec`/`create_index` has no `partialFilterExpression` field. Extend the runner's `create_index` op (and its validation/drift compare) to support `partialFilterExpression`, then add the migration JSON. Add a runner test for the new field.
- WHERE: `pkg/mongomigrate/runner.go` (+ `drift.go`, `*_test.go`); `migrations/mongodb/2026*_pages_redirect_target_index.json` (new).
- WHY: Fresh installs build the partial index only via `EnsureIndexes`; the migration history is incomplete and the runner can't express partial indexes.
- References: ACK-044, `internal/repository/pages.go` (`redirect_target_1`), `pkg/mongomigrate/runner.go`.
- Backward compatibility: Yes (additive).
- Status: DONE.

### TODO ACK-153 (REVIEW, MED): Extract the remaining hardcoded UI strings into i18n (ACK-081 gaps)

- WHAT: ACK-081 missed several user-facing chrome strings (still hardcoded Russian, breaking the English-default base): `features/diff/UnifiedDiffView.tsx` ("Нет отличий от базовой ревизии."); `features/auth/AuthContext.tsx` thrown `Error('Требуется вход.')` surfaced verbatim; `features/map/useWikiGraph.ts` ("Не удалось загрузить граф." — an `error_load_graph` key already exists); `features/propose/pendingProposals.ts` ("Новая страница"/"Правка страницы"); thrown `'Требуется вход(модератора).'` in `features/{watch,propose,moderation}/api.ts`. Route each through `useT()`/i18n keys (use error codes mapped to keys at the render site for thrown errors).
- WHERE: the files above + `frontend/src/i18n/{en,uk,ru}.ts`.
- WHY: English-base UI is impossible while these literals are hardcoded; they render to the user.
- References: ACK-081, ADR-0003.
- Backward compatibility: Yes (text relocated).
- Status: DONE.

### TODO ACK-154 (REVIEW, MED): Fix Playwright e2e locale assertions (English default)

- WHAT: `frontend/e2e/map-loads.spec.ts` (and any e2e asserting Russian chrome) assert Russian strings ("Карта мира", "Ссылки на страницы карты мира") while the UI now defaults to **English** and `playwright.config.ts` sets no `locale`/storage — so these will fail at runtime. Either set `use: { locale: 'ru' }` / seed `localStorage[ackordion_ui_locale]='ru'`, or assert the English source strings (consistent with the Vitest suite). Audit all `e2e/*.spec.ts` for hardcoded-language assertions.
- WHERE: `frontend/e2e/*.spec.ts`, `frontend/playwright.config.ts`.
- WHY: The e2e suite was written against the old Russian default; it will fail under the English default the unit suite uses.
- References: ACK-075, ADR-0003, `frontend/src/i18n/index.ts` (`detectLocale`).
- Backward compatibility: Yes (tests only).
- Status: DONE.

### TODO ACK-155 (REVIEW, MED): Add the missing repository/handler tests flagged by the review

- WHAT: Close specific test gaps: (1) ACK-103 — repository order+cursor test for `revisions.ListRecent` (currently only error-guards + a fake-repo handler test). (2) ACK-110 — assert `watchIndexModels()` contains the `{account_id,page_id}` unique model (the real idempotency mechanism is untested; only a hand-written mem-repo is). (3) ACK-111 — add `internal/repository/notifications_test.go` (index model + unread-first sort) and a **handler** test that an email-send failure (mock `SetEmailSender` erroring) does **not** fail proposal approval and still writes the author notification, plus a publish-watched-page → watcher-notified handler test. (4) ACK-063 — a real `$in` batch test for `accounts.NamesByIDs`.
- WHERE: `internal/repository/{revisions,watches,notifications,accounts}_test.go`, `internal/handlers/{notifications,moderation}_test.go`.
- WHY: These behaviors (idempotent follow, best-effort email not failing moderation, batch author resolution) are the load-bearing guarantees and are currently shape/in-memory-only.
- References: ACK-103, ACK-110, ACK-111, ACK-063.
- Backward compatibility: Yes (tests only).
- Status: DONE.

### TODO ACK-156 (REVIEW, LOW): Replace hardcoded hex in the map with token-derived colours; fix `.env.example` JWT placeholder

- WHAT: (1) `frontend/src/features/map/SiteMapCanvas.tsx` + `MapPreview.tsx` hardcode hex fallbacks (`#17221f`/`#66736f`/`#9b2432`) and `config.ts` `MAP_PALETTE` is 10 literal hex — the spec wanted token-derived hues; move to a `config.ts` `MAP.fallbackColors` block or derive from token hue rotation. (2) `.env.example` ships `WIKI_JWT_SECRET=change-me-use-a-long-random-secret`, which the ACK-050 boot check **rejects**, so a copied `.env` fails to boot — change to a non-`change-me` placeholder or a generate-it comment.
- WHERE: `frontend/src/features/map/{SiteMapCanvas,MapPreview}.tsx`, `frontend/src/config.ts`, `.env.example`.
- WHY: No-hardcoded-hex rule; copied `.env` should boot.
- References: ACK-072, ACK-074, ACK-050.
- Backward compatibility: Yes.
- Status: DONE.

### Review notes (LOW / not yet TODO — promote if they bite)

- **Uncommitted infra fixes must be committed:** `pkg/mongomigrate/runner.go` adds `drop_index` support **required** by committed migration `202606290002_index_pages_search_text.json` (ACK-142) — the committed tree's `migrate` would fail without it; and `frontend/src/App.tsx` wires `<LocaleProvider>` required by ACK-080/081. Both are in the working tree but not in any commit. Commit them.
- **Audit migration filename** `2026062900001_index_audit_log.json` (ACK-109) uses a 13-digit prefix/id; convention is 12-digit `YYYYMMDDNNNN`. Ordering currently OK; rename for consistency.
- ACK-037: `homeSlug` lacked a `sortedPages[0]` fallback — **resolved** by the Phase-21 per-language `main_pages` resolution.
- ACK-107: `RevisionCount = len(result.Revisions)` is capped at `MaxListLimit` (100) — undercounts pages with >100 revisions; use a dedicated count query.
- ACK-047 / ACK-105: title tie-break uses `strings.ToLower`, not `pageRussianCollation` (in-memory sort; minor ordering).
- ACK-062: `graph.PageLinks.Links` still embeds `[]markdown.Link` (a pkg transport type) in the domain port; no bson round-trip test.
- ACK-070: `routes.ts` `buildPath` special-cases `reader` before the table loop (partly defeats the single-table intent; cosmetic).
- ACK-075: `MapPreview.tsx` hardcodes `href="/map"` instead of `buildPath({kind:'map'})`.
- ACK-130/131/132/133 (deploy): netrc mounted only on `go mod download` (ACK-130); `update_version.sh ... wiki` may need a trailing path arg + a no-op-diff guard before commit (ACK-131); `charts/service` `envFrom` gated on `configmap` only (ACK-132); runbook verify curls `/healthz` not `/livez` (ACK-133). Confirm against the `InsideGallery/k8s` repo (not present here).
- ACK-142: ranking tests don't pin title > search_text or title-match > body-match (fake `Search` doesn't model textScore).
- `sortPagesByUpdatedDesc` dead title pre-sort (Borderline finding) — still present.

---

## Phase 23 — Admin user-management UI (superadmin)

### TODO ACK-170 (NEW): Superadmin user list + role filter + promote/demote moderator button

- WHAT: Add a simple **user-management screen for superadmins**: a paginated list of every account, a single role filter (Moderators / All users), and a per-row button to promote a user to `moderator` or remove that role (demote back to `contributor`). Most of the backend exists — `GET /api/v1/wiki/admin/users` already paginates (page/limit → `dto.AccountListResponse` with `Pagination`) and `PATCH /api/v1/wiki/admin/users/:id/role` (`dto.UpdateRoleRequest{role_id}`) already changes a role and writes an audit entry (ACK-109). Two small backend additions plus the frontend view: (1) **Role filter** — add an optional `Role` to `account.ListAccountsInput` + `repository/accounts.go` `ListAccounts` (a `{role_id: <role>}` match when set) and read `?role=` in `AdminListUsers`; keep page/limit. (2) **Superadmin-only gate** — the user-management endpoints must be **superadmin-only**, not just admin-scoped: guard `GET /admin/users`, `PATCH /admin/users/:id/role`, `PATCH /admin/users/:id/scopes` so only an account whose `role_id == superadmin` passes; return 403 otherwise (honor the error-handler gotcha — write status + `return nil`). (3) **Frontend** — a new `/admin/users` route (route table, ACK-070) rendering a `UserAdmin` view: a table (email, name, role, created) with page prev/next using the existing pagination, a single segmented filter **Moderators / All** (drives `?role=moderator` vs none), and a per-row action — show «Сделать модератором» for a `contributor`, «Снять модератора» (→ `contributor`) for a `moderator`; don't render the toggle for `admin`/`superadmin` rows. Wire `listUsers(page,limit,role?)` and `setUserRole(id, role)` in a small `frontend/src/features/admin/api.ts`; show the nav entry + route **only when the logged-in account is `superadmin`** (extend `features/moderation/permissions.ts` with `hasSuperadminRole`). All user-facing strings via i18n keys (ACK-081); role ids from `config.ts` `ROLES` (no scattered literals).
- WHERE:
  Layer `domain`: `internal/domain/account/service.go` (`ListAccountsInput.Role`), `internal/repository/accounts.go` (`ListAccounts` role match).
  Layer `handler`: `internal/handlers/admin_users.go` (`AdminListUsers` reads `?role=`; superadmin-only guard on the three `/admin/users*` routes), `internal/handlers/routes.go` (guard wiring), `internal/handlers/middleware.go` (a `requireSuperadmin` helper if cleaner than inline).
  Layer `frontend`: `frontend/src/app/routes.ts` (`adminUsers` kind), `frontend/src/app/AppShell.tsx` (render `UserAdmin`, superadmin-gated nav entry), `frontend/src/features/admin/UserAdmin.tsx` + `api.ts` (new), `frontend/src/features/moderation/permissions.ts` (`hasSuperadminRole`), `frontend/src/i18n/{en,uk,ru}.ts` (labels), `frontend/src/config.ts` (`ROLES`).
  Tests: `internal/repository/accounts_test.go` (role-filtered list query shape), `internal/handlers/admin_users_test.go` (role filter; non-superadmin admin → 403; superadmin promotes/demotes), `frontend/src/features/admin/UserAdmin.test.tsx` (list renders, filter toggles, promote/demote calls `setUserRole`, view hidden for non-superadmin).
  Swagger/docs: update `AdminListUsers`/`AdminUpdateUserRole` godoc (role filter + superadmin-only); a line in `README.md` (managing moderators in the UI); cross-ref the env-bootstrap superadmin (ACK-050).
- WHY: Promoting a moderator currently requires hand-crafted `curl` against the admin API (there is no admin screen). A superadmin-only users view with a Moderators/All filter and a promote/demote button makes the owner's "invite people, appoint moderators" workflow usable without the CLI, and superadmin-only gating keeps role assignment off the regular admin surface.
- References: `internal/handlers/admin_users.go` (`AdminListUsers`, `AdminUpdateUserRole`, routes `routes.go:324-326`), `internal/domain/account/roles.go` (`RoleIDModerator`/`RoleIDSuperadmin`), `internal/domain/account/service.go` (`ListAccounts`, `UpdateRole`), `internal/dto` (`AccountListResponse`, `UpdateRoleRequest`), ACK-024 (admin API), ACK-109 (audit), ACK-050 (bootstrap superadmin), `docs/aic.md` (Editorial roles).
- Backward compatibility: Yes (additive role filter + UI; the superadmin-only guard tightens the admin-user routes — acceptable, role management is a superadmin concern).
- Status: TAKEN.

---

## Deferred backlog (documented, not queued)

Lower-value periwiki features, recorded for later. They are **not** `### TODO` blocks (so `agent.sh` skips them);
promote one to a numbered TODO when a concrete need appears.

- **sitemap.xml + SEO meta** — periwiki:docs/plans/sitemap-registry.md. Low value for a private/family wiki; a root
  `GET /sitemap.xml` must register before `RegisterSPA` (SPA catch-all) or be excepted in `spa.go` `isAPIPath`.
- **Stale-content detection / render-template hash** — periwiki:docs/plans/2026-02-03-stale-content-detection-design.md.
  Only relevant once rendered HTML is cached and templates change; our HTML is stored immutably per revision, so this is
  largely moot today.
- **Talk / discussion pages** — periwiki:docs/plans/2026-02-04-talk-pages-exploration.md. periwiki itself deferred this;
  edit summaries on proposals suffice for a small editor base. If built, talk pages are just namespaced articles.
- **User namespace + Special:Contributions** — periwiki:docs/plans/2026-03-01-user-namespace-design.md. Niche for a few
  editors; reuses the article model (`User:Имя` is a normal page), so cheap to add later. `Special:Contributions/Имя`
  maps to `revisions.find({published_by: id}).sort({published_at:-1})`.
- **Category hierarchy (sub-categories)** — periwiki:docs/plans/2026-02-02-taxonomy-system-design.md. ACK-040 ships flat
  categories; hierarchy via Mongo `$graphLookup` over a small `{child,parent}` collection can follow if depth is wanted.
- **Elasticsearch search backend** — the planned upgrade beyond ACK-142's MongoDB `$text` content search. Promote when
  the corpus or query quality outgrows Mongo text search (fuzzy/typo tolerance, relevance tuning, faceting). Keep the
  search behind the existing `page.Service.Search` port so swapping Mongo→ES is a repository change, not an API change.

### Borderline review findings (2026-06-27) — not yet worth a TODO

These are KISS/clarity smells the architecture review noted that do **not** currently cause bugs; promote to a numbered
TODO only if they start to bite.

- **Hand-rolled SPA router approaching its limit.** `frontend/src/app/AppShell.tsx` is ~729 lines with 11 route kinds and
  two hand-maintained parallel maps (`readRouteFromLocation` ↔ `routePath`) that must be kept in sync by hand. Phase 11/12
  add more (history+revisionID, categories, `category/:name`, language prefixes), raising drift risk. If it grows further,
  extract a single ordered route table (pattern → kind parser → path builder) — **without** adding a router library (YAGNI,
  H7 keeps routing dependency-free).
- **Variadic-as-optional-injection inconsistency.** `handlers.New(..., pageService ...*Service)` and
  `proposal.NewService(..., pagePublisher ...PagePublisher)` use a variadic to fake an optional dependency, then guard
  every method with `if s.x == nil`. The `account` service already uses a clean `...Option` pattern. Standardize on the
  Option pattern (or make the dependency required) to remove scattered runtime nil-guards. Behavior-preserving cleanup.
- **Media repo capability hidden behind runtime type assertions.** `page/service.go` does
  `s.pages.(MediaPageRepository)` / `s.revisions.(MediaRevisionRepository)` inside the media methods instead of declaring
  those deps in the constructor, so a required capability surfaces only as a runtime `ErrInvalidInput`. Make the media
  dependency explicit at construction if these methods stay.
- **GraphPanel renders backlinks twice** when the "Связи" widget is open (its own "Обратные ссылки" block + the inline
  article backlinks from ACK-035). ACK-047 already plans to consolidate to a single ranked "Relevant links" table — fold
  the redundancy fix into that task; no separate work needed.
- **`sortPagesByUpdatedDesc` (AppShell.tsx) wastes its title pre-sort** — it sorts by title then re-sorts by `updated_at`
  with a `return 0` tie-breaker that discards the title order, so the first sort is dead work. Trivial cleanup; can ride
  along with ACK-055 (frontend config) or any "Свежие правки" touch.
