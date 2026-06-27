package markdown

import (
	"reflect"
	"testing"
)

func TestExtractCategoriesFromSlice(t *testing.T) {
	t.Parallel()

	meta := map[string]any{
		"categories": []any{"Лор", "Война", "Персонажи"},
	}

	got := ExtractCategories(meta)
	want := []string{"Лор", "Война", "Персонажи"}

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ExtractCategories() = %#v, want %#v", got, want)
	}
}

func TestExtractCategoriesFromCommaSeparatedString(t *testing.T) {
	t.Parallel()

	meta := map[string]any{
		"categories": "Лор, Война , Персонажи",
	}

	got := ExtractCategories(meta)
	want := []string{"Лор", "Война", "Персонажи"}

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ExtractCategories() = %#v, want %#v", got, want)
	}
}

func TestExtractCategoriesFromSingleCategory(t *testing.T) {
	t.Parallel()

	meta := map[string]any{
		"category": "Локации",
	}

	got := ExtractCategories(meta)
	want := []string{"Локации"}

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ExtractCategories() = %#v, want %#v", got, want)
	}
}

func TestExtractCategoriesDedupesAcrossKeys(t *testing.T) {
	t.Parallel()

	meta := map[string]any{
		"categories": []any{"Лор", "Война"},
		"category":   "Лор",
	}

	got := ExtractCategories(meta)

	seen := make(map[string]int)
	for _, c := range got {
		seen[c]++
	}

	for k, count := range seen {
		if count > 1 {
			t.Fatalf("duplicate category %q in result %#v", k, got)
		}
	}
}

func TestExtractCategoriesReturnsNilForEmptyMeta(t *testing.T) {
	t.Parallel()

	cases := []map[string]any{
		nil,
		{},
		{"title": "some title"},
	}

	for _, meta := range cases {
		if got := ExtractCategories(meta); got != nil {
			t.Fatalf("ExtractCategories(%#v) = %#v, want nil", meta, got)
		}
	}
}

func TestExtractCategoriesTrimsWhitespace(t *testing.T) {
	t.Parallel()

	meta := map[string]any{
		"categories": []any{"  Война  ", " Лор"},
	}

	got := ExtractCategories(meta)

	for _, c := range got {
		if c != "Война" && c != "Лор" {
			t.Fatalf("unexpected category %q (want trimmed)", c)
		}
	}
}

func TestIsReservedMetadataKeyIncludesCategories(t *testing.T) {
	t.Parallel()

	cases := []struct {
		key      string
		reserved bool
	}{
		{"categories", true},
		{"category", true},
		{"Categories", true},
		{"CATEGORY", true},
		{"slug", true},
		{"tags", true},
		{"redirect", true},
		{"Redirect", true},
		{"REDIRECT", true},
		{"инфобокс", false},
		{"title", false},
	}

	for _, tt := range cases {
		got := isReservedMetadataKey(tt.key)
		if got != tt.reserved {
			t.Fatalf("isReservedMetadataKey(%q) = %v, want %v", tt.key, got, tt.reserved)
		}
	}
}

func TestExtractRoutingRedirectNormalizesToSlug(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		meta       map[string]any
		redirect   string
		aliasesLen int
		aliasesNil bool
	}{
		{
			name:       "redirect plain slug",
			meta:       map[string]any{"redirect": "Виренор"},
			redirect:   "virenor",
			aliasesNil: true,
		},
		{
			name:       "redirect with .md suffix stripped",
			meta:       map[string]any{"redirect": "Виренор.md"},
			redirect:   "virenor",
			aliasesNil: true,
		},
		{
			name:       "redirect empty string",
			meta:       map[string]any{"redirect": ""},
			redirect:   "",
			aliasesNil: true,
		},
		{
			name:       "aliases as slice two distinct",
			meta:       map[string]any{"aliases": []any{"Аккардион", "Виренор"}},
			aliasesLen: 2,
		},
		{
			name:       "alias singular",
			meta:       map[string]any{"alias": "Аккардион"},
			aliasesLen: 1,
		},
		{
			name:       "redirect and aliases together",
			meta:       map[string]any{"redirect": "Виренор", "aliases": []any{"Аккардион"}},
			redirect:   "virenor",
			aliasesLen: 1,
		},
		{
			name:       "aliases deduplicated",
			meta:       map[string]any{"aliases": []any{"Аккардион", "Аккардион"}},
			aliasesLen: 1,
		},
		{
			name:       "nil meta",
			aliasesNil: true,
		},
		{
			name:       "empty meta",
			meta:       map[string]any{},
			aliasesNil: true,
		},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			gotRedirect, gotAliases := ExtractRouting(tt.meta)

			if gotRedirect != tt.redirect {
				t.Fatalf("redirect = %q, want %q", gotRedirect, tt.redirect)
			}

			if tt.aliasesNil && gotAliases != nil {
				t.Fatalf("aliases = %#v, want nil", gotAliases)
			}

			if !tt.aliasesNil && len(gotAliases) != tt.aliasesLen {
				t.Fatalf("aliases len = %d, want %d: %v", len(gotAliases), tt.aliasesLen, gotAliases)
			}
		})
	}
}

func TestRedirectNotAppearsAsInfoboxItem(t *testing.T) {
	t.Parallel()

	source := "---\nredirect: Виренор\ntitle: Тест\n---\n"
	_, _, _, infobox := Render(source)

	for _, item := range infobox.Items {
		if item.Key == "redirect" {
			t.Fatalf("unexpected infobox item %#v: redirect must not appear as a fact", item)
		}
	}
}

func TestCategoriesNotAppearsAsInfoboxItems(t *testing.T) {
	t.Parallel()

	source := "---\ncategories:\n  - Война\n  - Лор\ntitle: Тест\n---\n## - Факт: Значение\n"
	_, _, _, infobox := Render(source)

	for _, item := range infobox.Items {
		if item.Key == "categories" || item.Key == "category" {
			t.Fatalf("unexpected infobox item %#v: categories must not appear as facts", item)
		}
	}
}
