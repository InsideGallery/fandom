# Infoboxes and reusable layout via repo-embedded Go `text/template`, executed trusted-only — not MediaWiki transclusion

**Status:** accepted (extends ADR-0001; supersedes the "templates / transclusion" line of `docs/mediawiki-gap.md`)

Reusable presentation — infobox layouts keyed off a page's category, and notice/banner snippets — is provided by a small
set of **repo-embedded Go `text/template` files**, executed at publish time with the page's **frontmatter as plain-map
data**, producing markdown that flows through the existing goldmark + bluemonday pipeline. We do **not** adopt
MediaWiki-style `{{template|k=v}}` wikitext transclusion, and we do **not** execute contributor page bodies as templates.
This stays consistent with ADR-0001: templates are **presentation, not schema** — missing frontmatter fields simply don't
render; nothing is validated or required; page bodies remain plain, Obsidian-portable markdown.

## Why this shape (the trust boundary is the whole point)

A prototype confirmed both halves of the idea:
- **Trusted template + untrusted data = safe and tiny** (~15 lines of glue): `if`/`range`/custom funcs all work, output is
  just markdown.
- **Executing untrusted template *source* is dangerous**, and the danger is intrinsic to `text/template`:
  - **No output/step limit** — an author-controlled `range`/generator allocates unbounded memory (measured: 100k iters →
    4.4 MB in 25 ms; the count is author-controlled).
  - **No cancellation** — a context timeout cannot stop `Execute`; it only abandons a goroutine that keeps burning CPU/RAM.
  - **Method-abuse / info-disclosure** — a template can call exported methods on the data context (the prototype printed a
    secret via `{{ .Reveal }}`), and `{{ . }}` dumps the whole context.
  - It is *not* arbitrary RCE — only the `FuncMap` and the data's fields/methods are reachable.

So all the severe risks come from **untrusted template source**. By restricting template *source* to moderator/repo-
authored files and treating contributor input strictly as **data**, those risks vanish.

## Mitigations (defense in depth, even for trusted templates)

- Data context is **plain maps/strings/slices only** — never a domain struct (kills method-abuse and accidental leakage).
- A **small vetted `FuncMap`**: pure, bounded helpers only — no generators (`seq`/`until`), no file/network/time access.
- Execution writes through a **size-capped writer** (a write error halts `Execute` — the effective DoS guard, since
  timeouts cannot).
- Templates are repo files: trust = code review + deploy.

## Considered options

- **Repo-embedded trusted Go templates (chosen).** Minimal (stdlib), flexible (`if`/`range`/funcs), bodies stay plain
  markdown, replaces gaps #1 and #2 with one mechanism.
- **MediaWiki `{{template|k=v}}` transclusion over `Template:` pages.** Rejected: reintroduces a wikitext engine + a
  namespace, and an edited template can't refresh already-published immutable revisions without a job queue we don't run.
- **Execute page bodies as templates.** Rejected outright on the security evidence above (untrusted source).
- **Validated per-type schemas.** Rejected by ADR-0001.

## Consequences

A page opts into an infobox/notice by frontmatter (e.g. `infobox: character`); the named template is resolved from the
embedded registry. Tweaking a layout requires a deploy, not an in-UI edit — accepted for a solo-maintainer wiki; a future
ADR could add moderator-editable Template pages if needed. Rendering stays at publish, so output remains cached on the
immutable revision (no read-time cost, no ETag/304 conflict).
