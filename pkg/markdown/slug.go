package markdown

import (
	"net/url"
	"regexp"
	"strings"

	gosimpleslug "github.com/gosimple/slug"
	"golang.org/x/text/unicode/norm"
	"golang.org/x/text/width"

	corestrings "github.com/InsideGallery/core/stdx/strings"
)

// Slug normalizes a title into a stable ASCII URL slug (transliterates non-Latin
// scripts). It is used as a normalization KEY for matching wikilink targets to
// pages, not as the stored page identifier — see NativeSlug for the latter.
func Slug(value string) string {
	return gosimpleslug.Make(strings.TrimSpace(value))
}

var (
	nativeSlugWhitespace = regexp.MustCompile(`\s+`)
	nativeSlugUnsafe     = regexp.MustCompile(`[^\p{L}\p{N}\p{M}_-]+`)
	nativeSlugUnderscore = regexp.MustCompile(`_+`)
)

// NativeSlug normalizes a title into a URL path segment that PRESERVES the
// original script (no transliteration) — so a Russian page lives at its Russian
// title (e.g. "Аккардион"), Wikipedia-style. Whitespace becomes underscores and
// characters unsafe in a path segment are dropped. It is the identity on a plain
// ASCII word, so pre-existing ASCII slugs are unchanged.
func NativeSlug(value string) string {
	s := norm.NFC.String(strings.TrimSpace(value))
	s = nativeSlugWhitespace.ReplaceAllString(s, "_")
	s = nativeSlugUnsafe.ReplaceAllString(s, "")
	s = nativeSlugUnderscore.ReplaceAllString(s, "_")

	return strings.Trim(s, "_-")
}

func NormalizeTarget(raw string) string {
	return normalizeTarget(raw)
}

func foldString(value string) string {
	return norm.NFC.String(width.Fold.String(corestrings.NFKDLowerString(value)))
}

func lookupKey(value string) string {
	return foldString(value)
}

func normalizeTarget(raw string) string {
	target := strings.TrimSpace(raw)
	if target == "" {
		return ""
	}

	if decoded, err := url.PathUnescape(target); err == nil {
		target = decoded
	}

	if before, _, ok := strings.Cut(target, "|"); ok {
		target = before
	}

	if before, _, ok := strings.Cut(target, "#"); ok {
		target = before
	}

	target = strings.TrimSpace(strings.ReplaceAll(target, "\\", "/"))
	if strings.HasSuffix(strings.ToLower(target), ".md") {
		target = strings.TrimSpace(target[:len(target)-len(".md")])
	}

	parts := strings.Split(target, "/")

	cleanParts := parts[:0]
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" && part != "." {
			cleanParts = append(cleanParts, part)
		}
	}

	return strings.Join(cleanParts, "/")
}

func displayTarget(raw string) string {
	target := normalizeTarget(raw)
	if target == "" {
		return ""
	}

	parts := strings.Split(target, "/")

	return parts[len(parts)-1]
}

func splitTarget(raw string) (target string, fragment string) {
	clean := strings.TrimSpace(raw)
	if before, _, ok := strings.Cut(clean, "|"); ok {
		clean = before
	}

	if before, after, ok := strings.Cut(clean, "#"); ok {
		clean = before
		fragment = strings.TrimSpace(after)
	}

	return normalizeTarget(clean), fragment
}
