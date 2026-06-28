# Ackordion Wiki — Domain Glossary (Ubiquitous Language)

This file is the **glossary** for the Ackordion Wiki bounded contexts. It is intentionally free of
implementation detail — for architecture see [`docs/aic.md`](docs/aic.md), for decisions see
[`docs/adr/`](docs/adr/), for the executable backlog see [`plan.md`](plan.md).

When a term below conflicts with how code or a plan task uses a word, the conflict is a defect: fix one or
the other, don't let both stand.

## World & brand

- **Ackordion (Аккардион)** — the fictional world the wiki documents. The encyclopedic subject, not a software component.
- **BLACK HORIZON 1908** — the publishing brand / vault identity of the wiki itself. Visual identity only; not a world concept.

## Content

- **Page** — one encyclopedic article at a stable slug, in exactly one **content language**. A *Country*, *Character*,
  *City*, or *History* article is just a Page — there are **no typed entities and no namespaces** (see
  [ADR-0001](docs/adr/0001-categories-infobox-not-typed-entities.md)). What kind of thing a Page is about is expressed
  only by its **Categories** and **Infobox**.
- **Stub** — a Page that has no published current revision yet. A wikilink to a title with no published Page renders as a
  **missing** link inviting creation. "Missing" and "stub" are the same idea at two layers (no page vs page-without-revision).
- **Revision** — one immutable, append-only published version of a Page's content. History is the ordered list of a Page's
  revisions. Editing never mutates a revision; it appends a new one.
- **Category** — a free-text label on a Page (e.g. `Страны`, `Персонажи`, `Города`, `История`). The primary way readers
  browse and the graph groups/colours. Categories are created implicitly by being used — no separate "create category" act.
- **Infobox** — the structured fact panel of a Page, built from its markdown frontmatter (arbitrary key/value). The
  MediaWiki "infobox template" role, without rigid per-type schemas. Its *layout* (which fields, order, labels) is chosen
  by a **Template** keyed off the Page's category — presentation, not validation (see
  [ADR-0004](docs/adr/0004-infoboxes-and-templates-via-trusted-go-templates.md)).
- **Template** — a **trusted, repo-authored** Go `text/template` (infobox layout or notice/banner), executed at publish
  with a Page's frontmatter as plain data to produce markdown. Templates are *presentation*, authored by
  moderators/maintainers — **not** wikitext a contributor writes, and contributor page bodies are never executed as
  templates. This is the project's substitute for MediaWiki transclusion.
- **Wikilink** — an `[[Internal Link]]` between Pages. The edges of the graph. "Changing the links between pages" means
  editing a Page's markdown; there is no separate link-management surface.
- **Cover hero** — the optional banner image/title block at the top of a Page (frontmatter-driven).

## Language

Content language and UI language are **independent** (Wikipedia-style).

- **UI language / locale** — the language of the chrome (menus, buttons, system strings). **Base/source locale is English**;
  Ukrainian and Russian are translations of it. The dictionary system is open to more locales later. The UI locale a reader
  picks does **not** change which content language they are reading.
- **Content language** — the language a Page is written in (BCP-47, e.g. `en`, `uk`, `ru`). Each Page is in exactly one.
- **Translation group** — the shared key linking the per-language Pages that document the **same concept** (e.g. the
  English, Ukrainian, and Russian articles about Ackordion). Members are distinct Pages, not copies. The key is a
  **typed, validated lowercase ASCII slug** (e.g. `ackordion`, `main-page`) — a Wikidata-sitelink analog — stored in
  `Page.TranslationGroup` and validated by `domain/page.ValidateTranslationKey`. It is NOT used in the URL.
- **Missing translation** — a translation-group concept that has no published Page in the requested content language. It is
  **never** silently substituted with another language; the reader is shown which languages it exists in and invited to
  propose the translation. URL scheme is `/{lang}/pages/{native-title}` where `{native-title}` preserves the original
  script (no transliteration) — see [ADR-0003](docs/adr/0003-language-url-scheme-and-english-base.md).

## Editorial workflow

- **Reader** — anyone browsing; no account required.
- **Contributor** — a registered account that can **propose** but not publish. Open self-registration grants this role.
- **Moderator** — an account that reviews proposals and **publishes** (approves) or **rejects** them. The only role that
  changes public content.
- **Proposal** — an untrusted, submitted change (new Page or edit) awaiting moderator review. The **only** path to a
  published revision is *propose → moderator review → approve*.
- **Diff** — the git-style unified comparison a moderator reads when reviewing a Proposal.
- **system-author** — an inert, login-disabled account that owns seeded/imported content so `published_by` always resolves
  to a real author. Not a credential.

## Graph

- **Node** — a Page (or a missing/stub target) in the relationship graph.
- **Edge** — a wikilink from one Page to another.
- **Backlink** — the inbound direction of an edge: the Pages that link *to* a given Page.
- **Neighborhood** — one Page's one-hop graph (the small "Связи" widget on an article).
- **Site map / Карта мира** — the **whole-site** force-directed graph of every Page, on its own view, with a preview entry
  on the main page (see [ADR-0002](docs/adr/0002-full-site-map-graph-d3-force.md)). Distinct from the per-page neighborhood.

## Activity, discovery & notifications

- **Recent changes** — the reverse-chronological stream of *published* revisions (the approved write events). The
  maintainer's pulse on the wiki; also offered as an Atom feed.
- **Report** — a derived, read-only listing computed from existing data (no new authored content): **wanted** pages
  (linked-but-missing targets), **orphan** pages (no inbound links), **dead-end** pages (no outbound links), **AllPages**
  / prefix index, **random** page. Worldbuilding gap-finders.
- **Page info** — the per-Page metadata view (revision count, contributors, backlinks, categories, timestamps).
- **Watchlist** — a Contributor's set of followed Pages. Following a Page means its next published change notifies the watcher.
- **Notification** — an in-app message to an account (proposal approved/rejected, or a watched Page changed), written
  synchronously when the event happens; optionally also emailed when SMTP is configured (see
  [ADR-0005](docs/adr/0005-in-app-notifications-synchronous-email-no-job-queue.md)). No job queue.
- **Audit log** — the append-only record of moderator/admin actions (approve, reject, delete, rename, role change). The
  accountability trail; distinct from a Page's content revision history.

## Main page

- **Main page** — the site home. It is an **ordinary, editable, proposable Page** (one per content language, members of a
  translation group), not a hardcoded shell. It carries the project intro, a few important wikilinks, and the site-map preview.
