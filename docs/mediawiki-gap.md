# MediaWiki 1.45.3 → Ackordion Wiki — Functionality Gap Analysis

> Source of truth for "what MediaWiki (PHP) does that we don't (yet)." Grounded in a scan of
> `../references/mediawiki-1.45.3/` (notably `includes/specials/` as the feature index, `extensions/` for bundled
> features, `includes/parser/` for transclusion). Status reflects `plan.md` as of 2026-06-27.
> Legend — **missing**: not built, not queued · **planned**: a `### TODO` block exists · **deferred**: documented in the
> plan's "Deferred backlog", intentionally not queued.
>
> **Update (after grilling):** the eight recommended adoptions are now queued as **`plan.md` Phase 18 (ACK-100…111)**.
> Two decisions reshaped the top two: **infobox templates** are realized via **repo-embedded, trusted Go `text/template`**
> ([ADR-0004](adr/0004-infoboxes-and-templates-via-trusted-go-templates.md)), and MediaWiki-style **transclusion is
> dropped** (replaced by that same trusted-template mechanism — contributor page bodies are never executed). Notifications
> follow [ADR-0005](adr/0005-in-app-notifications-synchronous-email-no-job-queue.md) (synchronous, optional inline email,
> no job queue).

## How to read this against our goals

We are a **single-binary, KISS, fully-moderated family lore wiki** — not a public mega-wiki. So large swaths of MediaWiki
(anti-vandalism at scale, job queue, scripting runtime, WYSIWYG) are **deliberately out of scope** (see §Skip). The high-
value gaps are the ones that serve **worldbuilding over many interlinked countries/characters/cities**: reusable infoboxes,
gap-finding reports, recent-changes, and an audit log.

## Gap table

| Feature | MediaWiki mechanism (path) | Status here | Fits KISS? | Recommendation |
|---|---|---|---|---|
| **Infobox templates** (Character/Country/City fact schema) | `extensions/TemplateData/` | **queued ACK-100/101** | adapt | Repo-embedded **trusted Go templates** keyed off category; presentation, not schema (ADR-0004). Highest worldbuilding value. |
| **Template transclusion** `{{name\|k=v}}` | `includes/parser/PPTemplateFrame_Hash.php` | **dropped** | no | Replaced by the trusted Go-template mechanism (ADR-0004); no wikitext engine, page bodies never executed. |
| Parser functions `{{#if}}/{{#switch}}/{{#expr}}` | `extensions/ParserFunctions/` | missing | no | Skip — put logic in Go renderers. |
| Lua modules | `extensions/Scribunto/` | missing | no | Skip — scripting runtime, overkill. |
| **RecentChanges feed** | `includes/recentchanges/`, `SpecialRecentChanges.php` | missing | yes | **Adopt** — reverse-chron list of approved revisions; one indexed Mongo query. |
| **RSS/Atom feed** of changes | `includes/Feed/` | missing | yes | **Adopt** — pairs with RecentChanges. |
| **Watchlists + approval notifications** | `includes/watchlist/`, `extensions/Echo/` | missing | adapt | **Adopt (lite)** — follow a page; notify on approve/reject of your proposal. |
| **Wanted / orphan / dead-end pages** | `SpecialWantedPages.php`, `SpecialLonelyPages.php`, `SpecialDeadendPages.php` | missing | yes | **Adopt** — cheap aggregations over the link graph; surfaces lore gaps (redlinked countries, unlinked characters). |
| **Random page / random-in-category** | `SpecialRandomPage.php`, `SpecialRandomInCategory.php` | missing | yes | **Adopt** — Mongo `$sample`; discovery. |
| **AllPages / PrefixIndex** browse | `SpecialAllPages.php`, `SpecialPrefixIndex.php` | missing | yes | **Adopt** — alphabetical roster of named entities. |
| **Page-info panel** | `SpecialPageInfo.php` | missing | yes | **Adopt** — rev count, contributors, backlinks, categories per page. |
| **Site statistics** | `SpecialStatistics.php` | missing | yes | **Adopt (small)** — counts dashboard. |
| **Admin action / moderation audit log** | `includes/logging/` | missing | yes | **Adopt** — append-only log of approve/reject/delete/rename; fits our immutable model. |
| **Move / rename page** (keep history + redirect) | `SpecialMovePage.php` | missing | adapt | **Adopt** — combine with planned redirects; preserve revisions. |
| Revision deletion / suppression | `includes/revisiondelete/` | missing | adapt | Optional — moderator "hide revision" (soft, our revisions are append-only). |
| Page protection levels | `SpecialProtectPage.php` | missing | adapt | Low need — all edits already moderated; add a "locked from proposals" flag only if abused. |
| Patrolling / change tags | `includes/changetags/` | missing | adapt | Light — the moderation queue *is* patrolling; tags (e.g. "needs-citation") later. |
| Citations / footnotes | `extensions/Cite/` | missing | adapt | Optional — goldmark footnotes may cover this; verify before building. |
| Merge history | `includes/page/MergeHistory.php` | missing | no | Skip — rare at our size. |
| Talk / discussion pages | `extensions/DiscussionTools/` | **deferred** | adapt | Stay deferred; lightweight per-page comments later. |
| User contributions / User namespace | `SpecialContributions.php` | **deferred** | adapt | Stay deferred (small contributor base). |
| Category hierarchy (subcategories) | `extensions/CategoryTree/` | **deferred** | adapt | Stay deferred (flat categories planned, ACK-040). |
| Sitemap.xml / SEO meta | `maintenance/generateSitemap.php` | **deferred** | adapt | Stay deferred (private wiki). |
| Self-registration | `SpecialCreateAccount.php` | **done/planned** | yes | Done (`DefaultRegisteredRoleID`); documented by ACK-090. |
| Redirects / aliases | `SpecialListRedirects.php` etc. | **planned** | yes | ACK-044/045. |
| Full revision-history UI | `SpecialPageHistory.php` | **planned** | yes | ACK-042/043. |
| Multi-language pages | `SpecialPageLanguage.php`, `includes/language/` | **planned** | yes | ACK-027/028 (translation groups; ADR-0003). |
| HTTP caching (ETag/304) | `includes/Output/` | **planned** | yes | ACK-046. |
| WhatLinksHere / backlinks | `SpecialWhatLinksHere.php` | **done** | yes | Backlinks panel + graph. |
| Whole-site graph map | (link graph) | **planned** | yes | Phase 15 (ours; MediaWiki has no equivalent). |
| WYSIWYG / rich editor | `extensions/VisualEditor/` | missing | no | Skip — propose→review markdown is the editing model. |
| Action + REST API breadth | `includes/api/`, `includes/Rest/` | missing | no | Skip — a small read JSON API suffices. |
| AbuseFilter / SpamBlacklist / CAPTCHA / CheckUser | `extensions/AbuseFilter/` etc. | missing | no | Skip — every write is human-moderated. |
| Interwiki links | `includes/interwiki/` | missing | no | Skip — single lore wiki. |
| Job queue & dependent features | `includes/jobqueue/` | missing | no | Skip — no background worker; do work inline/on read (matches no-NATS decision). |

## Top adoptions, ranked (candidates for new plan blocks)

1. **Infobox templates (Character / Country / City).** Standardized fact-boxes are the backbone of worldbuilding. A small
   fixed library of server-rendered infobox layouts keyed off the page's category + frontmatter — no general engine.
2. **Simple template transclusion `{{name|k=v}}`.** One place to edit shared lore snippets / stub notices / faction
   banners reused across pages. A post-render pass resolving `{{...}}` against approved `Template:` pages — no `#if`/`#switch`.
3. **RecentChanges + Atom feed.** Reverse-chron of approved revisions; a maintainer pulse. One indexed query + serializer.
4. **Watchlists + approval notifications (Echo-lite).** Follow a page; get pinged on approve/reject. `watches` collection
   + existing moderation events.
5. **Wanted / orphan / dead-end reports.** Surface worldbuilding gaps directly from the link graph we already build.
6. **Moderation audit log.** Append-only approve/reject/delete/rename log — fits the immutable, fully-moderated model.
7. **Page-info + site-statistics panels.** High value-to-effort read-only metadata as the corpus grows.
8. **AllPages / PrefixIndex + Random page.** Roster + discovery for a wiki full of named entities (Mongo prefix + `$sample`).

## Explicitly out of scope (do not build)

Scribunto/Lua · ParserFunctions conditionals · VisualEditor/WikiEditor · AbuseFilter/SpamBlacklist/CAPTCHA/CheckUser ·
job-queue-dependent features · merge history · bot passwords / OAuth / 2FA grants · interwiki · LanguageConverter script
variants · full Action/REST API breadth. Each is either large-wiki anti-abuse, an engine our KISS/moderated model makes
redundant, or requires infrastructure (job queue) we deliberately don't run.
