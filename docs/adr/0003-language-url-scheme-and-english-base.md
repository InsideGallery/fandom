# English is the base UI locale; all content URLs are `/{lang}/pages/{native-title}` with no legacy-URL compatibility

**Status:** accepted (revises plan tasks ACK-027 / ACK-028; amended ACK-161 for native-title model)

The **base/source UI locale is English** (`en` is the source-of-truth dictionary; `uk` and `ru` are translations of it),
the dictionary system is built so a 4th+ UI locale is trivial to add, and **all content URLs carry an explicit language
prefix `/{lang}/pages/{native-title}`** for `lang ∈ {en, uk, ru}`. UI language and content language remain independent
(Wikipedia-style): picking a UI locale never substitutes content. Existing Russian content keeps its text (tagged
`language=ru`); we do **not** preserve the old unprefixed `/pages/{slug}` URLs (the wiki is pre-launch, so breaking them
is acceptable).

## Why this revises ACK-027/028

As originally written, ACK-027 defaulted to **Russian as the base** (page `language` default `ru`, "preserve existing
Russian routes as the default-language alias") and ACK-028 assumed a Russian default UI. The owner has since set English
as the base language and accepted dropping legacy-URL compatibility. So: ACK-027 drops the unprefixed-alias/backward-compat
clause in favour of always-prefixed URLs, and ACK-028's default UI locale becomes English with today's hardcoded Russian
strings extracted into a `ru` dictionary plus a new `uk` one.

## Considered options

- **Explicit `/{lang}/` for all, no legacy redirects (chosen).** Clear, cacheable, shareable per language; symmetric across
  locales; matches "each translation is its own page."
- **Keep unprefixed = `ru`, prefix only others.** Rejected: privileges Russian in URLs while English is the base UI —
  asymmetric and confusing.
- **One URL per slug, language by user setting.** Rejected: not shareable/cacheable per language; fights independent pages.

## Consequences

No silent cross-language fallback: opening `/uk/pages/foo` when only the Russian page exists shows the normal
missing/proposal state for Ukrainian. Content default language is unchanged at the data level (seeded pages stay `ru`);
"base = English" governs the UI locale and URL symmetry, not a forced content language.

## Amendment: native-title URL model (ACK-161)

**The `{native-title}` in the URL is the page title rendered through `markdown.NativeSlug`, not a transliterated ASCII
slug.** This means a Russian article about "Аккардион" lives at `/ru/pages/Аккардион` — the native script is preserved
in the URL, Wikipedia-style. The `Page.Slug` field stores this `NativeSlug` value; it is the canonical page identifier
and the URL segment.

### Slug vs NativeSlug

`pkg/markdown` exposes two normalization functions with distinct roles that must not be confused:

| Function | Output | Role |
|---|---|---|
| `NativeSlug(title)` | Native-script URL segment (Cyrillic, Latin, …) | **Stored slug / URL identifier.** The title is the single source of truth; the slug is just its URL rendering. |
| `Slug(title)` | Transliterated ASCII (via `gosimpleslug`) | **Wikilink match key only.** Used internally to normalize `[[wikilink]]` target lookups; never stored as the page identifier and never appears in routes. |

`domain/page.NormalizeSlug` derives the stored slug via `NativeSlug(title)` (title always wins). The `Slug` function is
only a normalization shim for resolving `[[Internal Link]]` targets to their canonical pages.

### Translation group as a typed key

`Page.TranslationGroup` is a **typed, validated lowercase ASCII slug** (pattern `[a-z0-9]+(?:[-_][a-z0-9]+)*`), not an
arbitrary string. It is the cross-language link analogous to a Wikidata sitelink — it identifies *which concept* the page
documents, independent of the title in any language. Validation is enforced in `domain/page.ValidateTranslationKey`.

### Main-page per-language home resolution

The wiki's home page is an **ordinary, editable Page** (one per content language) identified by a shared
`WIKI_MAIN_PAGE_TRANSLATION_KEY` (env config, default `"main-page"`). On `GET /{lang}/`, the server looks up the page
in `{lang}` whose `translation_group` matches `WIKI_MAIN_PAGE_TRANSLATION_KEY`. If no published page exists for that
language, the normal missing/stub state is returned — no fallback to another language. The legacy `WIKI_MAIN_PAGE_SLUG`
config (`"glavnaya"`) is kept for backward compatibility but superseded by the translation-key lookup.
