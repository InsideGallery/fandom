package page

import (
	"context"
	"errors"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/InsideGallery/fandom/pkg/markdown"
)

type fakePageRepository struct {
	pages map[string]*Page
}

func newFakePageRepository() *fakePageRepository {
	return &fakePageRepository{
		pages: make(map[string]*Page),
	}
}

func (r *fakePageRepository) Create(_ context.Context, page *Page) error {
	if _, ok := r.pages[page.Slug]; ok {
		return ErrPageAlreadyExists
	}

	r.pages[page.Slug] = page

	return nil
}

func (r *fakePageRepository) GetByID(_ context.Context, id string) (*Page, error) {
	for _, page := range r.pages {
		if page.ID == id {
			return page, nil
		}
	}

	return nil, ErrPageNotFound
}

func (r *fakePageRepository) GetBySlug(_ context.Context, slug string) (*Page, error) {
	page, ok := r.pages[slug]
	if !ok {
		return nil, ErrPageNotFound
	}

	return page, nil
}

func (r *fakePageRepository) GetBySlugOrAlias(_ context.Context, slug string) (*Page, error) {
	if page, ok := r.pages[slug]; ok {
		return page, nil
	}

	for _, page := range r.pages {
		for _, alias := range page.Aliases {
			if alias == slug {
				return page, nil
			}
		}
	}

	return nil, ErrPageNotFound
}

func (r *fakePageRepository) List(_ context.Context, cursor Cursor) ([]*Page, error) {
	pages := make([]*Page, 0, len(r.pages))
	for _, page := range r.pages {
		if cursor.LastID == "" || page.ID > cursor.LastID {
			pages = append(pages, page)
		}
	}

	if len(pages) > cursor.Limit {
		return pages[:cursor.Limit], nil
	}

	return pages, nil
}

func (r *fakePageRepository) Search(_ context.Context, query string, cursor Cursor) ([]*Page, error) {
	pages := make([]*Page, 0, len(r.pages))
	query = strings.ToLower(query)

	for _, page := range r.pages {
		if cursor.LastID != "" && page.ID <= cursor.LastID {
			continue
		}

		titleOrSlug := strings.Contains(strings.ToLower(page.Title), query) || strings.Contains(strings.ToLower(page.Slug), query)
		inBody := strings.Contains(strings.ToLower(page.SearchText), query)
		if titleOrSlug || inBody {
			pages = append(pages, page)
		}
	}

	if len(pages) > cursor.Limit {
		return pages[:cursor.Limit], nil
	}

	return pages, nil
}

func (r *fakePageRepository) GetByLangSlug(_ context.Context, lang, slug string) (*Page, error) {
	for _, page := range r.pages {
		if page.Slug == slug && (page.Language == lang || page.Language == "") {
			return page, nil
		}
	}

	return nil, ErrPageNotFound
}

func (r *fakePageRepository) GetByLangSlugOrAlias(_ context.Context, lang, slug string) (*Page, error) {
	for _, page := range r.pages {
		langMatch := page.Language == lang || page.Language == ""
		if !langMatch {
			continue
		}

		if page.Slug == slug {
			return page, nil
		}

		for _, alias := range page.Aliases {
			if alias == slug {
				return page, nil
			}
		}
	}

	return nil, ErrPageNotFound
}

func (r *fakePageRepository) ListByTranslationGroup(_ context.Context, translationGroup string) ([]*Page, error) {
	var pages []*Page
	for _, page := range r.pages {
		if page.TranslationGroup == translationGroup {
			pages = append(pages, page)
		}
	}

	return pages, nil
}

type fakeRevisionRepository struct {
	revisions       map[string]*PageRevision
	published       *PageRevision
	expectedCurrent string
	publishErr      error
}

func newFakeRevisionRepository() *fakeRevisionRepository {
	return &fakeRevisionRepository{
		revisions: make(map[string]*PageRevision),
	}
}

func (r *fakeRevisionRepository) GetByID(_ context.Context, id string) (*PageRevision, error) {
	revision, ok := r.revisions[id]
	if !ok {
		return nil, ErrRevisionNotFound
	}

	return revision, nil
}

func (r *fakeRevisionRepository) ListByPage(_ context.Context, pageID string, cursor Cursor) ([]*PageRevision, error) {
	revisions := make([]*PageRevision, 0, len(r.revisions))
	for _, revision := range r.revisions {
		if revision.PageID != pageID {
			continue
		}

		if cursor.LastID == "" || revision.ID > cursor.LastID {
			revisions = append(revisions, revision)
		}
	}

	if len(revisions) > cursor.Limit {
		return revisions[:cursor.Limit], nil
	}

	return revisions, nil
}

func (r *fakeRevisionRepository) PublishRevision(_ context.Context, revision *PageRevision, expectedCurrentRevision string) error {
	if r.publishErr != nil {
		return r.publishErr
	}

	r.published = revision
	r.expectedCurrent = expectedCurrentRevision
	r.revisions[revision.ID] = revision

	return nil
}

func (r *fakeRevisionRepository) ListRecent(_ context.Context, cursor RecentCursor) ([]*PageRevision, error) {
	result := make([]*PageRevision, 0, len(r.revisions))

	for _, rev := range r.revisions {
		if !cursor.Before.IsZero() && !rev.PublishedAt.Before(cursor.Before) {
			continue
		}

		result = append(result, rev)
	}

	if cursor.Limit > 0 && len(result) > cursor.Limit {
		return result[:cursor.Limit], nil
	}

	return result, nil
}

func TestPublishRevisionRendersSanitizedHTMLAndStoresMarkdown(t *testing.T) {
	t.Parallel()

	revisions := newFakeRevisionRepository()
	service := NewService(newFakePageRepository(), revisions)

	published, err := service.PublishRevision(context.Background(), PublishRevisionInput{
		PageID:       "page-1",
		BaseRevision: "revision-1",
		Slug:         " Аккардион.md ",
		Title:        " Аккардион ",
		Markdown:     "# Аккардион\n\n<script>alert(1)</script>\n\n[[Виренор]]",
		PublishedBy:  "moderator-1",
		KnownPages: []markdown.Page{
			{Slug: "Виренор", Title: "Виренор"},
		},
	})
	if err != nil {
		t.Fatalf("PublishRevision() error = %v", err)
	}

	if published.ID == "" {
		t.Fatal("expected generated revision id")
	}

	if revisions.published != published {
		t.Fatal("expected revision repository to receive returned revision")
	}

	if revisions.expectedCurrent != "revision-1" {
		t.Fatalf("expected current revision = %q, want revision-1", revisions.expectedCurrent)
	}

	if published.Slug != "Аккардион" {
		t.Fatalf("Slug = %q, want native-title slug", published.Slug)
	}

	if published.Title != "Аккардион" {
		t.Fatalf("Title = %q, want trimmed title", published.Title)
	}

	if published.Markdown != "# Аккардион\n\n<script>alert(1)</script>\n\n[[Виренор]]" {
		t.Fatal("expected raw markdown to be stored unchanged")
	}

	if strings.Contains(published.RenderedHTML, "<script>") {
		t.Fatalf("RenderedHTML contains unsanitized script: %s", published.RenderedHTML)
	}

	if !strings.Contains(published.RenderedHTML, `class="wiki-link"`) {
		t.Fatalf("RenderedHTML = %s, missing resolved wiki-link class", published.RenderedHTML)
	}

	if len(published.Links) != 1 || !published.Links[0].Resolved {
		t.Fatalf("Links = %#v, want one resolved link", published.Links)
	}

	if len(published.Headings) != 1 || published.Headings[0].Text != "Аккардион" {
		t.Fatalf("Headings = %#v, want rendered heading metadata", published.Headings)
	}

	if published.PublishedAt.IsZero() {
		t.Fatal("expected published timestamp")
	}
}

func TestPublishRevisionAllowsStubBaseRevision(t *testing.T) {
	t.Parallel()

	revisions := newFakeRevisionRepository()
	service := NewService(newFakePageRepository(), revisions)

	_, err := service.PublishRevision(context.Background(), PublishRevisionInput{
		PageID:      "page-1",
		Slug:        "Виренор",
		Title:       "Виренор",
		Markdown:    "stub content",
		PublishedBy: "moderator-1",
	})
	if err != nil {
		t.Fatalf("PublishRevision() error = %v", err)
	}

	if revisions.expectedCurrent != "" {
		t.Fatalf("expected current revision = %q, want empty stub base", revisions.expectedCurrent)
	}
}

func TestCreateStubNormalizesPageForFirstRevisionTarget(t *testing.T) {
	t.Parallel()

	pages := newFakePageRepository()
	service := NewService(pages, newFakeRevisionRepository())

	created, err := service.CreateStub(context.Background(), CreateStubInput{
		Slug:  " Аккардион.md ",
		Title: " Аккардион ",
	})
	if err != nil {
		t.Fatalf("CreateStub() error = %v", err)
	}

	if created.ID == "" {
		t.Fatal("expected generated page id")
	}

	if created.Slug != "Аккардион" || created.Title != "Аккардион" {
		t.Fatalf("created slug/title = %q/%q, want native-title page", created.Slug, created.Title)
	}

	if !created.IsStub() {
		t.Fatalf("CurrentRevision = %q, want stub", created.CurrentRevision)
	}

	if pages.pages["Аккардион"] != created {
		t.Fatal("expected repository to store created stub")
	}
}

func TestEnsureStubBySlugRejectsPublishedPage(t *testing.T) {
	t.Parallel()

	pages := newFakePageRepository()
	pages.pages["Аккардион"] = &Page{
		ID:              "page-1",
		Slug:            "Аккардион",
		Title:           "Аккардион",
		CurrentRevision: "revision-1",
	}
	service := NewService(pages, newFakeRevisionRepository())

	_, err := service.EnsureStubBySlug(context.Background(), CreateStubInput{
		Slug:  "Аккардион",
		Title: "Аккардион",
	})
	if !errors.Is(err, ErrRevisionConflict) {
		t.Fatalf("EnsureStubBySlug() error = %v, want %v", err, ErrRevisionConflict)
	}
}

func TestPublishRevisionPropagatesConflict(t *testing.T) {
	t.Parallel()

	revisions := newFakeRevisionRepository()
	revisions.publishErr = ErrRevisionConflict
	service := NewService(newFakePageRepository(), revisions)

	_, err := service.PublishRevision(context.Background(), PublishRevisionInput{
		PageID:       "page-1",
		BaseRevision: "revision-1",
		Slug:         "Аккардион",
		Title:        "Аккардион",
		Markdown:     "updated content",
		PublishedBy:  "moderator-1",
	})
	if !errors.Is(err, ErrRevisionConflict) {
		t.Fatalf("PublishRevision() error = %v, want %v", err, ErrRevisionConflict)
	}
}

func TestPublishRevisionRejectsInvalidInput(t *testing.T) {
	t.Parallel()

	service := NewService(newFakePageRepository(), newFakeRevisionRepository())

	_, err := service.PublishRevision(context.Background(), PublishRevisionInput{
		PageID:      "",
		Slug:        "Аккардион",
		Title:       "Аккардион",
		Markdown:    "content",
		PublishedBy: "moderator-1",
	})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("PublishRevision() error = %v, want %v", err, ErrInvalidInput)
	}
}

func TestGetBySlugReturnsStoredCurrentRevision(t *testing.T) {
	t.Parallel()

	pages := newFakePageRepository()
	pages.pages["akkardion"] = &Page{
		ID:              "page-1",
		Slug:            "akkardion",
		Title:           "Аккардион",
		CurrentRevision: "revision-1",
	}

	revisions := newFakeRevisionRepository()
	revisions.revisions["revision-1"] = &PageRevision{
		ID:           "revision-1",
		PageID:       "page-1",
		Slug:         "akkardion",
		Title:        "Аккардион",
		Markdown:     "content",
		RenderedHTML: "<p>stored</p>",
		PublishedBy:  "moderator-1",
	}

	service := NewService(pages, revisions)

	result, err := service.GetBySlug(context.Background(), "akkardion")
	if err != nil {
		t.Fatalf("GetBySlug() error = %v", err)
	}

	if result.Page.ID != "page-1" {
		t.Fatalf("Page.ID = %q, want page-1", result.Page.ID)
	}

	if result.Revision == nil || result.Revision.RenderedHTML != "<p>stored</p>" {
		t.Fatalf("Revision = %#v, want stored revision HTML", result.Revision)
	}
}

func TestGetBySlugReturnsStubWithoutRevisionLookup(t *testing.T) {
	t.Parallel()

	pages := newFakePageRepository()
	pages.pages["virenor"] = &Page{
		ID:    "page-1",
		Slug:  "virenor",
		Title: "Виренор",
	}

	service := NewService(pages, newFakeRevisionRepository())

	result, err := service.GetBySlug(context.Background(), "virenor")
	if err != nil {
		t.Fatalf("GetBySlug() error = %v", err)
	}

	if result.Page == nil || !result.Page.IsStub() {
		t.Fatalf("Page = %#v, want stub", result.Page)
	}

	if result.Revision != nil {
		t.Fatalf("Revision = %#v, want nil for stub", result.Revision)
	}
}

func TestGetBySlugFollowsOneHopRedirect(t *testing.T) {
	t.Parallel()

	pages := newFakePageRepository()
	pages.pages["akkardion"] = &Page{
		ID:             "page-1",
		Slug:           "akkardion",
		Title:          "Аккардион",
		RedirectTarget: "virenor",
	}
	pages.pages["virenor"] = &Page{
		ID:              "page-2",
		Slug:            "virenor",
		Title:           "Виренор",
		CurrentRevision: "revision-1",
	}

	revisions := newFakeRevisionRepository()
	revisions.revisions["revision-1"] = &PageRevision{
		ID:           "revision-1",
		PageID:       "page-2",
		Slug:         "virenor",
		Title:        "Виренор",
		RenderedHTML: "<p>Виренор</p>",
		PublishedBy:  "moderator-1",
	}

	service := NewService(pages, revisions)

	result, err := service.GetBySlug(context.Background(), "akkardion")
	if err != nil {
		t.Fatalf("GetBySlug() error = %v", err)
	}

	if result.Page.ID != "page-2" {
		t.Fatalf("Page.ID = %q, want page-2 (target)", result.Page.ID)
	}

	if result.RedirectedFrom != "akkardion" {
		t.Fatalf("RedirectedFrom = %q, want akkardion", result.RedirectedFrom)
	}

	if result.RedirectLoop {
		t.Fatal("RedirectLoop = true, want false for clean one-hop redirect")
	}
}

func TestGetBySlugDetectsRedirectLoop(t *testing.T) {
	t.Parallel()

	pages := newFakePageRepository()
	pages.pages["akkardion"] = &Page{
		ID:             "page-1",
		Slug:           "akkardion",
		Title:          "Аккардион",
		RedirectTarget: "virenor",
	}
	pages.pages["virenor"] = &Page{
		ID:             "page-2",
		Slug:           "virenor",
		Title:          "Виренор",
		RedirectTarget: "akkardion",
	}

	service := NewService(pages, newFakeRevisionRepository())

	result, err := service.GetBySlug(context.Background(), "akkardion")
	if err != nil {
		t.Fatalf("GetBySlug() error = %v", err)
	}

	if !result.RedirectLoop {
		t.Fatal("RedirectLoop = false, want true for loop")
	}

	if result.Page.ID != "page-1" {
		t.Fatalf("Page.ID = %q, want page-1 (source)", result.Page.ID)
	}
}

func TestGetBySlugResolvesAlias(t *testing.T) {
	t.Parallel()

	pages := newFakePageRepository()
	pages.pages["virenor"] = &Page{
		ID:              "page-1",
		Slug:            "virenor",
		Title:           "Виренор",
		Aliases:         []string{"viren", "virenor-gorod"},
		CurrentRevision: "revision-1",
	}

	revisions := newFakeRevisionRepository()
	revisions.revisions["revision-1"] = &PageRevision{
		ID:           "revision-1",
		PageID:       "page-1",
		Slug:         "virenor",
		Title:        "Виренор",
		RenderedHTML: "<p>город</p>",
		PublishedBy:  "moderator-1",
	}

	service := NewService(pages, revisions)

	result, err := service.GetBySlug(context.Background(), "viren")
	if err != nil {
		t.Fatalf("GetBySlug() error = %v", err)
	}

	if result.Page.ID != "page-1" {
		t.Fatalf("Page.ID = %q, want page-1", result.Page.ID)
	}

	if result.Revision == nil || result.Revision.RenderedHTML != "<p>город</p>" {
		t.Fatalf("Revision = %#v, want stored revision", result.Revision)
	}
}

func TestGetBySlugDirectSkipsRedirect(t *testing.T) {
	t.Parallel()

	pages := newFakePageRepository()
	pages.pages["akkardion"] = &Page{
		ID:             "page-1",
		Slug:           "akkardion",
		Title:          "Аккардион",
		RedirectTarget: "virenor",
	}
	pages.pages["virenor"] = &Page{
		ID:    "page-2",
		Slug:  "virenor",
		Title: "Виренор",
	}

	service := NewService(pages, newFakeRevisionRepository())

	result, err := service.GetBySlugDirect(context.Background(), "akkardion")
	if err != nil {
		t.Fatalf("GetBySlugDirect() error = %v", err)
	}

	if result.Page.ID != "page-1" {
		t.Fatalf("Page.ID = %q, want page-1 (source, no follow)", result.Page.ID)
	}

	if result.RedirectedFrom != "" || result.RedirectLoop {
		t.Fatalf("unexpected redirect fields: RedirectedFrom=%q RedirectLoop=%v", result.RedirectedFrom, result.RedirectLoop)
	}
}

func TestGetByLangSlugNoFallback(t *testing.T) {
	t.Parallel()

	pages := newFakePageRepository()
	pages.pages["akkardion"] = &Page{
		ID:              "page-ru",
		Slug:            "akkardion",
		Language:        "ru",
		CurrentRevision: "rev-1",
		Title:           "Аккардион",
	}

	revisions := newFakeRevisionRepository()
	revisions.revisions["rev-1"] = &PageRevision{
		ID:          "rev-1",
		PageID:      "page-ru",
		Language:    "ru",
		Slug:        "akkardion",
		Title:       "Аккардион",
		Markdown:    "content",
		PublishedBy: "mod-1",
	}

	service := NewService(pages, revisions)

	// ru/akkardion exists → should be returned
	result, err := service.GetByLangSlug(context.Background(), "ru", "akkardion")
	if err != nil {
		t.Fatalf("GetByLangSlug(ru) error = %v", err)
	}

	if result.Page.ID != "page-ru" {
		t.Fatalf("Page.ID = %q, want page-ru", result.Page.ID)
	}

	// uk/akkardion does not exist → must return ErrPageNotFound, not ru page
	_, err = service.GetByLangSlug(context.Background(), "uk", "akkardion")
	if !errors.Is(err, ErrPageNotFound) {
		t.Fatalf("GetByLangSlug(uk) error = %v, want ErrPageNotFound (no cross-language fallback)", err)
	}
}

func TestGetTranslationsReturnsPublishedPagesInGroup(t *testing.T) {
	t.Parallel()

	pages := newFakePageRepository()
	pages.pages["akkardion"] = &Page{
		ID:               "page-ru",
		Slug:             "akkardion",
		Language:         "ru",
		TranslationGroup: "group-1",
		CurrentRevision:  "rev-1",
		Title:            "Аккардион",
	}
	// uk stub — should be excluded (no current revision)
	pages.pages["akordion"] = &Page{
		ID:               "page-uk",
		Slug:             "akordion",
		Language:         "uk",
		TranslationGroup: "group-1",
		Title:            "Акордіон",
	}

	revisions := newFakeRevisionRepository()
	revisions.revisions["rev-1"] = &PageRevision{
		ID:          "rev-1",
		PageID:      "page-ru",
		Language:    "ru",
		Slug:        "akkardion",
		Title:       "Аккардион",
		Markdown:    "content",
		PublishedBy: "mod-1",
	}

	service := NewService(pages, revisions)

	links, err := service.GetTranslations(context.Background(), "group-1")
	if err != nil {
		t.Fatalf("GetTranslations() error = %v", err)
	}

	// Only the ru page with a published revision should appear
	if len(links) != 1 || links[0].Language != "ru" || links[0].PageID != "page-ru" {
		t.Fatalf("Translations = %#v, want one ru link (uk stub excluded)", links)
	}
}

func TestGetTranslationsEmptyGroupReturnsEmpty(t *testing.T) {
	t.Parallel()

	service := NewService(newFakePageRepository(), newFakeRevisionRepository())

	links, err := service.GetTranslations(context.Background(), "")
	if err != nil {
		t.Fatalf("GetTranslations(\"\") error = %v", err)
	}

	if len(links) != 0 {
		t.Fatalf("links = %#v, want empty for empty group", links)
	}
}

func TestCreateStubDefaultsToRussian(t *testing.T) {
	t.Parallel()

	pages := newFakePageRepository()
	service := NewService(pages, newFakeRevisionRepository())

	created, err := service.CreateStub(context.Background(), CreateStubInput{
		Slug:  "virenor",
		Title: "Виренор",
	})
	if err != nil {
		t.Fatalf("CreateStub() error = %v", err)
	}

	if created.Language != DefaultLanguage {
		t.Fatalf("Language = %q, want %q (default)", created.Language, DefaultLanguage)
	}
}

func TestValidateLanguageRejectsUnknown(t *testing.T) {
	t.Parallel()

	err := ValidateLanguage("fr")
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("ValidateLanguage(\"fr\") error = %v, want ErrInvalidInput", err)
	}
}

func TestValidateLanguageAcceptsSupported(t *testing.T) {
	t.Parallel()

	cases := []string{"en", "uk", "ru"}
	for _, lang := range cases {
		if err := ValidateLanguage(lang); err != nil {
			t.Errorf("ValidateLanguage(%q) error = %v, want nil", lang, err)
		}
	}
}

func TestPublishRevisionExpandsTemplatesBeforeRender(t *testing.T) {
	t.Parallel()

	// Build a minimal in-memory template registry with one template.
	testFS := fstest.MapFS{
		"templates/hero.tmpl": &fstest.MapFile{
			Data: []byte("## {{ index . \"name\" | default \"Unknown\" }}\n\n"),
		},
	}

	registry, err := markdown.NewRegistry(testFS)
	if err != nil {
		t.Fatalf("markdown.NewRegistry() error = %v", err)
	}

	revisions := newFakeRevisionRepository()
	service := NewService(newFakePageRepository(), revisions).WithRegistry(registry)

	const rawMarkdown = "---\ninfobox: hero\nname: Виренор\n---\n\n# Тело статьи"

	published, err := service.PublishRevision(context.Background(), PublishRevisionInput{
		PageID:      "page-1",
		Slug:        "виренор",
		Title:       "Виренор",
		Markdown:    rawMarkdown,
		PublishedBy: "moderator-1",
	})
	if err != nil {
		t.Fatalf("PublishRevision() error = %v", err)
	}

	// Template output ("Виренор" heading) must appear in the rendered HTML.
	if !strings.Contains(published.RenderedHTML, "Виренор") {
		t.Fatalf("RenderedHTML = %q; want template expansion output", published.RenderedHTML)
	}

	// Raw markdown must be stored unchanged (expansion is render-time only).
	if published.Markdown != rawMarkdown {
		t.Fatalf("Markdown = %q; want raw source unchanged", published.Markdown)
	}
}

func TestPublishRevisionWithoutTemplateFrontmatterIsUnchanged(t *testing.T) {
	t.Parallel()

	// A registry that has no matching template for the page.
	testFS := fstest.MapFS{
		"templates/other.tmpl": &fstest.MapFile{Data: []byte("## Other\n")},
	}

	registry, err := markdown.NewRegistry(testFS)
	if err != nil {
		t.Fatalf("markdown.NewRegistry() error = %v", err)
	}

	revisions := newFakeRevisionRepository()
	service := NewService(newFakePageRepository(), revisions).WithRegistry(registry)

	const rawMarkdown = "# Plain page\n\nNo frontmatter template keys here."

	published, err := service.PublishRevision(context.Background(), PublishRevisionInput{
		PageID:      "page-2",
		Slug:        "plain",
		Title:       "Plain",
		Markdown:    rawMarkdown,
		PublishedBy: "moderator-1",
	})
	if err != nil {
		t.Fatalf("PublishRevision() error = %v", err)
	}

	if published.Markdown != rawMarkdown {
		t.Fatalf("Markdown = %q; want raw source unchanged", published.Markdown)
	}
}

func TestRecentRevisionsReturnsCappedResult(t *testing.T) {
	t.Parallel()

	revisions := newFakeRevisionRepository()
	service := NewService(newFakePageRepository(), revisions)

	base := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	for i := range MaxListLimit + 10 {
		id := "rev-cap-" + string(rune('A'+i%26))
		revisions.revisions[id] = &PageRevision{
			ID:          id,
			PageID:      "page-1",
			Slug:        "akkardion",
			Title:       "Аккардион",
			Language:    DefaultLanguage,
			PublishedBy: "mod-1",
			PublishedAt: base.Add(time.Duration(i) * time.Minute),
		}
	}

	result, err := service.RecentRevisions(context.Background(), RecentCursor{Limit: MaxListLimit + 10})
	if err != nil {
		t.Fatalf("RecentRevisions() error = %v", err)
	}

	if len(result.Revisions) > MaxListLimit {
		t.Fatalf("len(Revisions) = %d, must be ≤ MaxListLimit (%d)", len(result.Revisions), MaxListLimit)
	}
}

func TestRecentRevisionsCursorBeforePagination(t *testing.T) {
	t.Parallel()

	revisions := newFakeRevisionRepository()
	service := NewService(newFakePageRepository(), revisions)

	base := time.Date(2026, 6, 20, 12, 0, 0, 0, time.UTC)
	revisions.revisions["rev-new"] = &PageRevision{
		ID: "rev-new", PageID: "p1", Slug: "s", Title: "T", Language: DefaultLanguage,
		PublishedBy: "m", PublishedAt: base.Add(time.Hour),
	}
	revisions.revisions["rev-old"] = &PageRevision{
		ID: "rev-old", PageID: "p1", Slug: "s", Title: "T", Language: DefaultLanguage,
		PublishedBy: "m", PublishedAt: base,
	}

	result, err := service.RecentRevisions(context.Background(), RecentCursor{
		Before: base.Add(time.Hour),
		Limit:  10,
	})
	if err != nil {
		t.Fatalf("RecentRevisions() error = %v", err)
	}

	if len(result.Revisions) != 1 {
		t.Fatalf("len(Revisions) = %d, want 1 (only entries before cursor)", len(result.Revisions))
	}

	if result.Revisions[0].ID != "rev-old" {
		t.Fatalf("Revisions[0].ID = %q, want rev-old", result.Revisions[0].ID)
	}
}

func TestRecentRevisionsNextBeforeSetWhenPageFull(t *testing.T) {
	t.Parallel()

	revisions := newFakeRevisionRepository()
	service := NewService(newFakePageRepository(), revisions)

	base := time.Date(2026, 6, 20, 12, 0, 0, 0, time.UTC)
	for i := range 3 {
		id := "rev-nb-" + string(rune('a'+i))
		revisions.revisions[id] = &PageRevision{
			ID: id, PageID: "p1", Slug: "s", Title: "T", Language: DefaultLanguage,
			PublishedBy: "m", PublishedAt: base.Add(time.Duration(i) * time.Minute),
		}
	}

	result, err := service.RecentRevisions(context.Background(), RecentCursor{Limit: 2})
	if err != nil {
		t.Fatalf("RecentRevisions() error = %v", err)
	}

	if len(result.Revisions) != 2 {
		t.Fatalf("len(Revisions) = %d, want 2 with limit=2", len(result.Revisions))
	}

	if result.NextBefore == "" {
		t.Fatal("NextBefore must be non-empty when the page is full")
	}
}

func TestPublishRevisionPopulatesSearchText(t *testing.T) {
	t.Parallel()

	revisions := newFakeRevisionRepository()
	service := NewService(newFakePageRepository(), revisions)

	published, err := service.PublishRevision(context.Background(), PublishRevisionInput{
		PageID:      "page-1",
		Slug:        "virenor",
		Title:       "Виренор",
		Markdown:    "## История\n\nВиренор был основан в 1908 году.",
		PublishedBy: "moderator-1",
	})
	if err != nil {
		t.Fatalf("PublishRevision() error = %v", err)
	}

	if published.SearchText == "" {
		t.Fatal("SearchText must be non-empty after publish")
	}

	if !strings.Contains(published.SearchText, "Виренор") {
		t.Fatalf("SearchText %q does not contain title", published.SearchText)
	}

	if !strings.Contains(published.SearchText, "основан") {
		t.Fatalf("SearchText %q does not contain body word 'основан'", published.SearchText)
	}
}

func TestSearchFindsPageByBodyTerm(t *testing.T) {
	t.Parallel()

	pages := newFakePageRepository()
	// Page whose title gives no hint but whose body contains a unique term.
	pages.pages["virenor"] = &Page{
		ID:         "page-1",
		Slug:       "virenor",
		Title:      "Виренор",
		SearchText: "Виренор История основан 1908 укреплённый форпост",
	}
	pages.pages["akkardion"] = &Page{
		ID:         "page-2",
		Slug:       "akkardion",
		Title:      "Аккордион",
		SearchText: "Аккордион мир тёмного фэнтези",
	}

	service := NewService(pages, newFakeRevisionRepository())

	result, err := service.Search(context.Background(), "форпост", Cursor{Limit: 10})
	if err != nil {
		t.Fatalf("Search() error = %v", err)
	}

	if len(result.Pages) != 1 || result.Pages[0].ID != "page-1" {
		t.Fatalf("Search(\"форпост\") = %v, want page-1 (body-only match)", result.Pages)
	}
}

func TestBuildPageSearchTextComposesCorrectly(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		title    string
		headings []markdown.Heading
		html     string
		wantAll  []string
	}{
		{
			name:    "title and body",
			title:   "Виренор",
			html:    "<p>основан в 1908</p>",
			wantAll: []string{"Виренор", "основан"},
		},
		{
			name:  "headings included",
			title: "Страница",
			headings: []markdown.Heading{
				{Level: 2, Text: "Раздел один"},
			},
			html:    "<p>текст</p>",
			wantAll: []string{"Страница", "Раздел один", "текст"},
		},
		{
			name:     "empty heading skipped",
			title:    "Т",
			headings: []markdown.Heading{{Level: 2, Text: ""}},
			html:     "<p>body</p>",
			wantAll:  []string{"Т", "body"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := buildPageSearchText(tc.title, tc.headings, tc.html)
			for _, want := range tc.wantAll {
				if !strings.Contains(got, want) {
					t.Errorf("buildPageSearchText() = %q, want to contain %q", got, want)
				}
			}
		})
	}
}
