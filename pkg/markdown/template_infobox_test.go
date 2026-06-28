package markdown

import (
	"strings"
	"testing"
)

// TestResolveInfoboxTemplate verifies the category→template selection logic.
func TestResolveInfoboxTemplate(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		data map[string]any
		want string
	}{
		{
			name: "explicit infobox key wins over category",
			data: map[string]any{"infobox": "character", "categories": []any{"Страны"}},
			want: "character",
		},
		{
			name: "category Персонажи maps to infobox_character",
			data: map[string]any{"categories": []any{"Персонажи"}},
			want: "infobox_character",
		},
		{
			name: "category Страны maps to infobox_country",
			data: map[string]any{"categories": []any{"Страны"}},
			want: "infobox_country",
		},
		{
			name: "category Города maps to infobox_city",
			data: map[string]any{"categories": []any{"Города"}},
			want: "infobox_city",
		},
		{
			name: "primary category is used (first in list)",
			data: map[string]any{"categories": []any{"Персонажи", "Страны"}},
			want: "infobox_character",
		},
		{
			name: "unknown category returns empty string",
			data: map[string]any{"categories": []any{"История"}},
			want: "",
		},
		{
			name: "no infobox key and no categories returns empty string",
			data: map[string]any{"title": "Some Page"},
			want: "",
		},
		{
			name: "empty data returns empty string",
			data: map[string]any{},
			want: "",
		},
		{
			name: "nil data returns empty string",
			data: nil,
			want: "",
		},
		{
			name: "infobox key with only whitespace is ignored",
			data: map[string]any{"infobox": "  "},
			want: "",
		},
		{
			name: "infobox key non-string is ignored, falls back to category",
			data: map[string]any{"infobox": map[string]any{"key": "val"}, "categories": []any{"Персонажи"}},
			want: "infobox_character",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := resolveInfoboxTemplate(tc.data)
			if got != tc.want {
				t.Fatalf("resolveInfoboxTemplate() = %q, want %q", got, tc.want)
			}
		})
	}
}

// TestInfoboxCharacterTemplate verifies the embedded infobox_character template.
func TestInfoboxCharacterTemplate(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		source     string
		wantFields []string // fact-grid keys that must appear in output
		wantAbsent []string // fact-grid keys that must NOT appear
	}{
		{
			name: "all known character fields present",
			source: `---
infobox: infobox_character
name: Виренор
role: Воин
allegiance: Тёмный Орден
status: alive
home: Ackordion
era: Age of Shadows
species: Human
gender: male
---
# Body
`,
			wantFields: []string{"name", "role", "allegiance", "status", "home", "era", "species", "gender"},
		},
		{
			name: "partial fields — only present ones render",
			source: `---
infobox: infobox_character
role: Маг
allegiance: Совет
---
# Body
`,
			wantFields: []string{"role", "allegiance"},
			wantAbsent: []string{"name", "status", "home", "era", "species", "gender"},
		},
		{
			name: "no known fields — template generates nothing extra",
			source: `---
infobox: infobox_character
custom_field: some value
---
# Body
`,
			wantAbsent: []string{"name", "role", "allegiance", "status", "home", "era", "species", "gender"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := ExpandTemplates(tc.source, DefaultRegistry)
			if err != nil {
				t.Fatalf("ExpandTemplates() error = %v", err)
			}

			for _, field := range tc.wantFields {
				needle := "## - " + field + ":"
				if !strings.Contains(got, needle) {
					t.Errorf("want fact-grid line for %q, not found in:\n%s", field, got)
				}
			}

			for _, field := range tc.wantAbsent {
				needle := "## - " + field + ":"
				if strings.Contains(got, needle) {
					t.Errorf("fact-grid line for %q should be absent, found in:\n%s", field, got)
				}
			}
		})
	}
}

// TestInfoboxCountryTemplate verifies the embedded infobox_country template.
func TestInfoboxCountryTemplate(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		source     string
		wantFields []string
		wantAbsent []string
	}{
		{
			name: "all known country fields present",
			source: `---
infobox: infobox_country
ruler: Queen Elara
capital: Silvana
government: Monarchy
founded: 1208
population: 500000
allegiance: Northern Alliance
status: active
---
# Body
`,
			wantFields: []string{"ruler", "capital", "government", "founded", "population", "allegiance", "status"},
		},
		{
			name: "partial fields — only present ones render",
			source: `---
infobox: infobox_country
ruler: King Rex
capital: Portus
---
# Body
`,
			wantFields: []string{"ruler", "capital"},
			wantAbsent: []string{"government", "founded", "population", "allegiance", "status"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := ExpandTemplates(tc.source, DefaultRegistry)
			if err != nil {
				t.Fatalf("ExpandTemplates() error = %v", err)
			}

			for _, field := range tc.wantFields {
				needle := "## - " + field + ":"
				if !strings.Contains(got, needle) {
					t.Errorf("want fact-grid line for %q, not found in:\n%s", field, got)
				}
			}

			for _, field := range tc.wantAbsent {
				needle := "## - " + field + ":"
				if strings.Contains(got, needle) {
					t.Errorf("fact-grid line for %q should be absent, found in:\n%s", field, got)
				}
			}
		})
	}
}

// TestInfoboxCityTemplate verifies the embedded infobox_city template.
func TestInfoboxCityTemplate(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		source     string
		wantFields []string
		wantAbsent []string
	}{
		{
			name: "all known city fields present",
			source: `---
infobox: infobox_city
country: Elvara
ruler: Lord Damos
region: Northern Reach
founded: 890
population: 12000
status: active
---
# Body
`,
			wantFields: []string{"country", "ruler", "region", "founded", "population", "status"},
		},
		{
			name: "partial fields — only present ones render",
			source: `---
infobox: infobox_city
country: Elvara
population: 8000
---
# Body
`,
			wantFields: []string{"country", "population"},
			wantAbsent: []string{"ruler", "region", "founded", "status"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := ExpandTemplates(tc.source, DefaultRegistry)
			if err != nil {
				t.Fatalf("ExpandTemplates() error = %v", err)
			}

			for _, field := range tc.wantFields {
				needle := "## - " + field + ":"
				if !strings.Contains(got, needle) {
					t.Errorf("want fact-grid line for %q, not found in:\n%s", field, got)
				}
			}

			for _, field := range tc.wantAbsent {
				needle := "## - " + field + ":"
				if strings.Contains(got, needle) {
					t.Errorf("fact-grid line for %q should be absent, found in:\n%s", field, got)
				}
			}
		})
	}
}

// TestInfoboxDefaultTemplate verifies the embedded infobox_default template generates no output.
func TestInfoboxDefaultTemplate(t *testing.T) {
	t.Parallel()

	source := `---
infobox: infobox_default
title: Some Page
custom: value
---
# Body
`
	got, err := ExpandTemplates(source, DefaultRegistry)
	if err != nil {
		t.Fatalf("ExpandTemplates() error = %v", err)
	}

	// infobox_default is a no-op: it generates no fact-grid lines
	if strings.Contains(got, "## -") {
		t.Fatalf("infobox_default should not emit fact-grid lines, got:\n%s", got)
	}
}

// TestCategoryBasedTemplateSelection verifies that pages auto-select a template from category.
func TestCategoryBasedTemplateSelection(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		source     string
		wantFields []string // fact-grid keys that must appear
	}{
		{
			name: "category Персонажи auto-selects infobox_character",
			source: `---
categories: [Персонажи]
role: Рыцарь
allegiance: Орден Света
---
# Hero article
`,
			wantFields: []string{"role", "allegiance"},
		},
		{
			name: "category Страны auto-selects infobox_country",
			source: `---
categories: [Страны]
ruler: King Aldric
capital: Stormpeak
---
# Country article
`,
			wantFields: []string{"ruler", "capital"},
		},
		{
			name: "category Города auto-selects infobox_city",
			source: `---
categories: [Города]
country: Valdoria
population: 25000
---
# City article
`,
			wantFields: []string{"country", "population"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := ExpandTemplates(tc.source, DefaultRegistry)
			if err != nil {
				t.Fatalf("ExpandTemplates() error = %v", err)
			}

			for _, field := range tc.wantFields {
				needle := "## - " + field + ":"
				if !strings.Contains(got, needle) {
					t.Errorf("want fact-grid line for %q (category-derived template), not found in:\n%s", field, got)
				}
			}
		})
	}
}

// TestUnknownCategoryNoTemplateRun verifies pages with non-mapped categories are unchanged.
func TestUnknownCategoryNoTemplateRun(t *testing.T) {
	t.Parallel()

	source := `---
categories: [История]
event: Battle of Ackordion
year: 1908
---
# Historical article
`
	got, err := ExpandTemplates(source, DefaultRegistry)
	if err != nil {
		t.Fatalf("ExpandTemplates() error = %v", err)
	}

	if got != source {
		t.Fatalf("page with unmapped category should be returned unchanged\ngot:\n%s\nwant:\n%s", got, source)
	}
}

// TestInfoboxBodyPreservedAfterTemplateExpansion verifies the page body is intact after expansion.
func TestInfoboxBodyPreservedAfterTemplateExpansion(t *testing.T) {
	t.Parallel()

	source := `---
categories: [Персонажи]
role: Ranger
---
# Unique Body Marker

Some content here.
`
	got, err := ExpandTemplates(source, DefaultRegistry)
	if err != nil {
		t.Fatalf("ExpandTemplates() error = %v", err)
	}

	if !strings.Contains(got, "Unique Body Marker") {
		t.Fatalf("body content lost after template expansion:\n%s", got)
	}

	if !strings.Contains(got, "## - role: Ranger") {
		t.Fatalf("expected fact-grid line not found:\n%s", got)
	}
}
