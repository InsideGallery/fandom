# English is the base UI locale; all content URLs are `/{lang}/pages/{slug}` with no legacy-URL compatibility

**Status:** accepted (revises plan tasks ACK-027 / ACK-028)

The **base/source UI locale is English** (`en` is the source-of-truth dictionary; `uk` and `ru` are translations of it),
the dictionary system is built so a 4th+ UI locale is trivial to add, and **all content URLs carry an explicit language
prefix `/{lang}/pages/{slug}`** for `lang ∈ {en, uk, ru}`. UI language and content language remain independent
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
