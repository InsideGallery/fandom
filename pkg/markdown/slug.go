package markdown

import (
	"net/url"
	"strings"

	gosimpleslug "github.com/gosimple/slug"
	"golang.org/x/text/unicode/norm"
	"golang.org/x/text/width"

	corestrings "github.com/InsideGallery/core/stdx/strings"
)

// Slug normalizes a title into a stable ASCII URL slug.
func Slug(value string) string {
	return gosimpleslug.Make(strings.TrimSpace(value))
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
