# Whole-site "Карта мира" graph on a dedicated view, rendered with d3-force on Canvas

**Status:** accepted

The Obsidian-style **full site-map graph** lives on its own dedicated `/{lang}/map` view (pan/zoom/drag, force-directed,
filterable by category), with a static preview thumbnail on the main page that links into it — the per-page neighborhood
stays the small "Связи" widget it is today. The view renders with **`d3-force`** (physics simulation only) drawing onto an
HTML **Canvas** we control; the existing full-graph API (`GET /api/v1/wiki/graph`) already supplies the data.

## Considered options

- **`d3-force` only, render on Canvas (chosen).** Obsidian-grade layout, baby-steppable, scales to a few thousand nodes.
  This is the project's **first frontend runtime dependency** (today the SPA depends on React alone, and deliberately has
  no router library) — accepted as a real need, not convenience.
- **Hand-rolled force simulation, zero deps.** Honors the no-dep ethos but physics tuning is fiddly, hard to baby-step for a
  weaker executor model, and easy to ship janky. Rejected.
- **Static SVG layout (reuse the radial widget for the whole site).** No dep, simplest, but reads as a chart, not a living
  map — fails the "like Obsidian" goal. Rejected.

## Consequences

`d3-force` is the lock-in being accepted; rendering, hit-testing, and navigation stay our code, so the dependency is
swappable. The dedicated view keeps the main page fast and readable. SVG was rejected for the full map because Canvas
hit-testing scales past a few hundred nodes; the small neighborhood widget keeps using SVG.
