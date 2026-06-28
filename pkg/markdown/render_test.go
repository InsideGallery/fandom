package markdown

import (
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestRenderFixtureExtractsInfoboxLinksAndHeadings(t *testing.T) {
	source, err := os.ReadFile("../../Костя/Аккардион.md")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}

	html, links, headings, infobox := Render(string(source), WithKnownPages(
		Page{Slug: "Аккардион", Title: "Аккардион"},
		Page{Slug: "Арктур Кассий", Title: "Арктур Кассий"},
		Page{Slug: "Великая война", Title: "Великая война"},
		Page{Slug: "Виренор", Title: "Виренор"},
		Page{Slug: "Девятимостье", Title: "Девятимостье"},
	))

	if len(infobox.Items) != 6 {
		t.Fatalf("infobox item count = %d, want 6: %#v", len(infobox.Items), infobox.Items)
	}
	if infobox.Items[0] != (InfoboxItem{Key: "Полное название", Value: "Аккардионская Империя"}) {
		t.Fatalf("first infobox item = %#v", infobox.Items[0])
	}
	if infobox.Items[1] != (InfoboxItem{Key: "Столица", Value: "[[Виренор]]"}) {
		t.Fatalf("second infobox item = %#v", infobox.Items[1])
	}

	gotTargets := make([]string, 0, len(links))
	resolved := make(map[string]bool, len(links))
	for _, link := range links {
		gotTargets = append(gotTargets, link.Target)
		resolved[link.Target] = link.Resolved
	}
	wantTargets := []string{
		"Арктур Кассий",
		"Великая война",
		"Виренор",
		"Девятимостье",
		"Пранская Конфедерация",
		"Роккара",
	}
	if !reflect.DeepEqual(gotTargets, wantTargets) {
		t.Fatalf("links = %#v, want %#v", gotTargets, wantTargets)
	}
	if !resolved["Виренор"] || !resolved["Арктур Кассий"] || !resolved["Великая война"] {
		t.Fatalf("known links not resolved: %#v", links)
	}
	if resolved["Роккара"] || resolved["Пранская Конфедерация"] {
		t.Fatalf("unknown links resolved unexpectedly: %#v", links)
	}

	gotHeadings := make([]string, 0, len(headings))
	for _, heading := range headings {
		gotHeadings = append(gotHeadings, heading.Text)
	}
	wantHeadings := []string{
		"Краткое описание",
		"География",
		"Столица",
		"Государственное устройство",
		"Экономика",
		"Общество  и социальная структура",
		"Национальные меньшинства",
		"Янары",
		"Азарийские народы",
		"Имперские пранцы",
		"Марены",
		"Национальный состав Аккардиона",
		"Религии",
		"Имперский культ",
		"Найрия",
		"Азарийская традиция",
		"Пранская традиционная религия",
		"Янарские верования",
	}
	if !reflect.DeepEqual(gotHeadings, wantHeadings) {
		t.Fatalf("headings = %#v, want %#v", gotHeadings, wantHeadings)
	}

	if strings.Contains(html, "Полное название") {
		t.Fatalf("rendered html should not duplicate fact-grid lines: %s", html)
	}
	if !strings.Contains(html, `class="wiki-link"`) {
		t.Fatalf("rendered html missing resolved wiki links: %s", html)
	}
	if !strings.Contains(html, `class="missing-link"`) {
		t.Fatalf("rendered html missing unresolved wiki links: %s", html)
	}
}

func TestRenderFrontmatterInfobox(t *testing.T) {
	source := `---
infobox:
  Полное название: Аккардионская Империя
  Столица: Виренор
cover:
  title: BLACK HORIZON 1908
  kicker: 5 страниц
  image: assets/story-cover.png
---

## Обзор
Текст.
`

	html, _, _, infobox := Render(source)

	if strings.Contains(html, "infobox:") || strings.Contains(html, "story-cover.png") {
		t.Fatalf("frontmatter leaked into html: %s", html)
	}
	if len(infobox.Items) != 2 {
		t.Fatalf("infobox item count = %d, want 2: %#v", len(infobox.Items), infobox.Items)
	}
	if infobox.Items[0] != (InfoboxItem{Key: "Полное название", Value: "Аккардионская Империя"}) {
		t.Fatalf("frontmatter item = %#v", infobox.Items[0])
	}
	if infobox.Cover != (CoverHero{Title: "BLACK HORIZON 1908", Kicker: "5 страниц", Image: "assets/story-cover.png"}) {
		t.Fatalf("cover = %#v", infobox.Cover)
	}
}

func TestRenderSanitizesHTMLAndKeepsTables(t *testing.T) {
	source := `| Name | Link |
| --- | --- |
| <script>alert(1)</script> | [[Known]] |

<img src="javascript:alert(1)" onerror="alert(2)">
`

	html, links, _, _ := Render(source, WithKnownPages(Page{Slug: "known", Title: "Known"}))

	if strings.Contains(html, "<script") || strings.Contains(html, "javascript:") || strings.Contains(html, "onerror") {
		t.Fatalf("unsafe html was not sanitized: %s", html)
	}
	if !strings.Contains(html, "<table>") {
		t.Fatalf("table extension did not render table: %s", html)
	}
	if !strings.Contains(html, `class="wiki-link"`) {
		t.Fatalf("resolved wikilink class missing: %s", html)
	}
	if len(links) != 1 || links[0].Target != "Known" || !links[0].Resolved {
		t.Fatalf("links = %#v", links)
	}
}

func TestUnresolvedWikilinkSlugUsesNativeTitle(t *testing.T) {
	cases := []struct {
		name       string
		source     string
		wantTarget string
		wantSlug   string
	}{
		{
			name:       "cyrillic red link",
			source:     "See [[Браур]] for details.",
			wantTarget: "Браур",
			wantSlug:   "Браур",
		},
		{
			name:       "cyrillic red link with spaces",
			source:     "See [[Арктур Кассий]] for details.",
			wantTarget: "Арктур Кассий",
			wantSlug:   "Арктур_Кассий",
		},
		{
			name:       "ascii red link unchanged",
			source:     "See [[braur]] for details.",
			wantTarget: "braur",
			wantSlug:   "braur",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, links, _, _ := Render(tc.source)
			if len(links) != 1 {
				t.Fatalf("want 1 link, got %d: %#v", len(links), links)
			}
			link := links[0]
			if link.Resolved {
				t.Fatalf("expected unresolved link, got resolved: %#v", link)
			}
			if link.Target != tc.wantTarget {
				t.Fatalf("Target = %q, want %q", link.Target, tc.wantTarget)
			}
			if link.Slug != tc.wantSlug {
				t.Fatalf("Slug = %q, want %q (must use NativeSlug, not transliteration)", link.Slug, tc.wantSlug)
			}
		})
	}
}

func TestSlugUsesGosimpleTransliteration(t *testing.T) {
	cases := map[string]string{
		" Аккардионская Империя ": "akkardionskaia-imperiia",
		"Йошкар-Ола":              "ioshkar-ola",
		"Арктур Кассий.md":        "arktur-kassii-md",
	}

	for input, want := range cases {
		if got := Slug(input); got != want {
			t.Fatalf("Slug(%q) = %q, want %q", input, got, want)
		}
	}
}
