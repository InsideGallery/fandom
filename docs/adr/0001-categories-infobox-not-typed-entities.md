# Model worlds (countries, characters, cities, history) as ordinary Pages with Categories + Infobox — not typed entities or namespaces

**Status:** accepted

Countries, characters, cities, and their histories are modelled as ordinary wiki **Pages** distinguished only by
free-text **Categories** and frontmatter-driven **Infobox** fields — there are no per-type schemas, no server-side typed
entities, and no MediaWiki-style namespaces. This is the MediaWiki/KISS path: a "Country" is just a Page in category
`Страны` with infobox facts, so contributors stay free-form and the graph can colour/group by category.

## Considered options

- **Categories + infobox only (chosen).** Zero new model — the `Page` already carries `Categories []string` and an
  arbitrary-key `Infobox`. Most wiki-like, cheapest, doesn't constrain the people we want to invite.
- **Lightweight `type` field** (country/character/city/history/article). Rejected for now: a derived "is this page in the
  `Страны` category" check gives the same graph-colouring/filtering without adding a field that can drift from the categories.
- **Typed entities with validated schemas.** Rejected: rigid required-field validation fights the "anyone can propose
  freely" goal and is heavy to build/maintain.
- **MediaWiki namespaces** (`Страна:…`, `Персонаж:…`). Rejected: adds slug/routing complexity for no benefit over
  categories at this scale.

## Consequences

Type-specific presentation (e.g. a country-shaped infobox) is a frontend rendering choice keyed off category membership,
not a backend contract. If real per-type validation is ever needed, it can be added as a derived check without reshaping
stored data. Revisit only if categories prove insufficient for navigation or the graph.
