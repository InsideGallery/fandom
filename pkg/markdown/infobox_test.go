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
