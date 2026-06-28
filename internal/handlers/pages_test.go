package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/InsideGallery/fandom/internal/domain/account"
	domainpage "github.com/InsideGallery/fandom/internal/domain/page"
	"github.com/gofiber/fiber/v3"

	webserver "github.com/InsideGallery/core/server/webserver"
)

type pageHandlerFixture struct {
	app       *fiber.App
	pages     *pageHandlerPageRepository
	revisions *pageHandlerRevisionRepository
}

type pageHandlerPageRepository struct {
	bySlug             map[string]*domainpage.Page
	listPages          []*domainpage.Page
	searchPages        []*domainpage.Page
	randomPage         *domainpage.Page
	byTranslationGroup map[string][]*domainpage.Page
	query              string
	cursor             domainpage.Cursor
}

func (r *pageHandlerPageRepository) GetBySlug(_ context.Context, slug string) (*domainpage.Page, error) {
	page, ok := r.bySlug[slug]
	if !ok {
		return nil, domainpage.ErrPageNotFound
	}

	return page, nil
}

func (r *pageHandlerPageRepository) GetBySlugOrAlias(_ context.Context, slug string) (*domainpage.Page, error) {
	if page, ok := r.bySlug[slug]; ok {
		return page, nil
	}

	for _, page := range r.bySlug {
		for _, alias := range page.Aliases {
			if alias == slug {
				return page, nil
			}
		}
	}

	return nil, domainpage.ErrPageNotFound
}

func (r *pageHandlerPageRepository) List(_ context.Context, cursor domainpage.Cursor) ([]*domainpage.Page, error) {
	r.cursor = cursor

	return limitedPageResults(r.listPages, cursor.Limit), nil
}

func (r *pageHandlerPageRepository) Search(
	_ context.Context,
	query string,
	cursor domainpage.Cursor,
) ([]*domainpage.Page, error) {
	r.query = query
	r.cursor = cursor

	return limitedPageResults(r.searchPages, cursor.Limit), nil
}

func (r *pageHandlerPageRepository) GetByLangSlug(_ context.Context, _, slug string) (*domainpage.Page, error) {
	page, ok := r.bySlug[slug]
	if !ok {
		return nil, domainpage.ErrPageNotFound
	}

	return page, nil
}

func (r *pageHandlerPageRepository) GetByLangSlugOrAlias(_ context.Context, _, slug string) (*domainpage.Page, error) {
	if page, ok := r.bySlug[slug]; ok {
		return page, nil
	}

	for _, page := range r.bySlug {
		for _, alias := range page.Aliases {
			if alias == slug {
				return page, nil
			}
		}
	}

	return nil, domainpage.ErrPageNotFound
}

func (r *pageHandlerPageRepository) ListByTranslationGroup(_ context.Context, group string) ([]*domainpage.Page, error) {
	if r.byTranslationGroup != nil {
		return r.byTranslationGroup[group], nil
	}

	return nil, nil
}

func (r *pageHandlerPageRepository) RandomPage(_ context.Context, _, _ string) (*domainpage.Page, error) {
	if r.randomPage != nil {
		return r.randomPage, nil
	}

	return nil, domainpage.ErrPageNotFound
}

type pageHandlerRevisionRepository struct {
	byID   map[string]*domainpage.PageRevision
	byPage map[string][]*domainpage.PageRevision
}

func (r *pageHandlerPageRepository) Create(_ context.Context, page *domainpage.Page) error {
	if r.bySlug == nil {
		r.bySlug = make(map[string]*domainpage.Page)
	}

	if _, ok := r.bySlug[page.Slug]; ok {
		return domainpage.ErrPageAlreadyExists
	}

	r.bySlug[page.Slug] = page

	return nil
}

func (r *pageHandlerPageRepository) GetByID(_ context.Context, id string) (*domainpage.Page, error) {
	for _, page := range r.bySlug {
		if page.ID == id {
			return page, nil
		}
	}

	return nil, domainpage.ErrPageNotFound
}

func (r *pageHandlerRevisionRepository) GetByID(_ context.Context, id string) (*domainpage.PageRevision, error) {
	revision, ok := r.byID[id]
	if !ok {
		return nil, domainpage.ErrRevisionNotFound
	}

	return revision, nil
}

func (r *pageHandlerRevisionRepository) ListByPage(
	_ context.Context,
	pageID string,
	cursor domainpage.Cursor,
) ([]*domainpage.PageRevision, error) {
	revs := r.byPage[pageID]
	if cursor.Limit > 0 && len(revs) > cursor.Limit {
		return revs[:cursor.Limit], nil
	}

	return revs, nil
}

func (r *pageHandlerRevisionRepository) PublishRevision(
	context.Context,
	*domainpage.PageRevision,
	string,
) error {
	return nil
}

type pageListTestEnvelope struct {
	Data       PageListResponse         `json:"data"`
	Error      *webserver.ErrorResponse `json:"error,omitempty"`
	Pagination *webserver.Pagination    `json:"pagination,omitempty"`
	Ok         bool                     `json:"ok"`
}

type pageReadEnvelope struct {
	Data  PageReadResponse         `json:"data"`
	Error *webserver.ErrorResponse `json:"error,omitempty"`
	Ok    bool                     `json:"ok"`
}

func newPageHandlerFixture(t *testing.T) *pageHandlerFixture {
	t.Helper()

	app := fiber.New()
	pages := &pageHandlerPageRepository{
		bySlug: make(map[string]*domainpage.Page),
	}
	revisions := &pageHandlerRevisionRepository{
		byID: make(map[string]*domainpage.PageRevision),
	}
	accountService := account.NewAccountService(
		newAuthTestAccountRepository(),
		account.WithRoleRepository(newAuthTestRoleRepository()),
	)
	pageService := domainpage.NewService(pages, revisions)
	handler := New(app, accountService, authTestJWTSecret, pageService)
	handler.SetPublicBaseURL("http://localhost:8080")

	if err := handler.InitRoutes(); err != nil {
		t.Fatalf("InitRoutes() error = %v", err)
	}

	return &pageHandlerFixture{
		app:       app,
		pages:     pages,
		revisions: revisions,
	}
}

func TestListPagesPublicEndpointUsesCoreEnvelopeAndPagination(t *testing.T) {
	t.Parallel()

	fixture := newPageHandlerFixture(t)
	page := publicTestPage("page-1", "Аккардион", "Аккардион")
	fixture.pages.listPages = []*domainpage.Page{
		page,
		publicTestPage("page-2", "Виренор", "Виренор"),
	}

	resp, body := pageRequest(t, fixture.app, "/api/v1/wiki/ru/pages?limit=1")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusOK, body)
	}

	var got pageListTestEnvelope
	decodeJSON(t, body, &got)

	if !got.Ok {
		t.Fatalf("ok = false, error = %#v", got.Error)
	}

	if got.Pagination == nil || got.Pagination.PerPage != 1 {
		t.Fatalf("pagination = %#v, want per_page 1", got.Pagination)
	}

	if len(got.Data.Pages) != 1 || got.Data.Pages[0].Slug != "Аккардион" {
		t.Fatalf("pages = %#v, want one Аккардион page", got.Data.Pages)
	}

	if got.Data.NextCursor != "page-1" {
		t.Fatalf("next_cursor = %q, want page-1", got.Data.NextCursor)
	}
}

func TestGetPagePublicEndpointReturnsPublishedContent(t *testing.T) {
	t.Parallel()

	fixture := newPageHandlerFixture(t)
	page := publicTestPage("page-1", "akkardion", "Аккардион")
	page.CurrentRevision = "revision-1"
	fixture.pages.bySlug[page.Slug] = page
	publishedAt := time.Date(2026, 6, 20, 12, 0, 0, 0, time.UTC)
	fixture.revisions.byID["revision-1"] = &domainpage.PageRevision{
		ID:           "revision-1",
		PageID:       "page-1",
		Slug:         "akkardion",
		Title:        "Аккардион",
		Markdown:     "# Аккардион\n\n[[Виренор]]",
		RenderedHTML: "<h1>Аккардион</h1><p>stored</p>",
		Links: []domainpage.RevisionLink{
			{Target: "Виренор", Slug: "virenor", Title: "Виренор", Resolved: true},
		},
		Headings: []domainpage.RevisionHeading{{Level: 1, Text: "Аккардион", ID: "Аккардион"}},
		Infobox: domainpage.RevisionInfobox{
			Items: []domainpage.RevisionInfoboxItem{{Key: "Столица", Value: "Виренор"}},
		},
		PublishedBy: "moderator-1",
		PublishedAt: publishedAt,
	}

	resp, body := pageRequest(t, fixture.app, "/api/v1/wiki/ru/pages/akkardion")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusOK, body)
	}

	var got pageReadEnvelope
	decodeJSON(t, body, &got)

	if got.Data.HTML != "<h1>Аккардион</h1><p>stored</p>" {
		t.Fatalf("html = %q, want stored sanitized HTML", got.Data.HTML)
	}

	if got.Data.Markdown != "# Аккардион\n\n[[Виренор]]" {
		t.Fatalf("markdown = %q, want raw markdown", got.Data.Markdown)
	}

	if len(got.Data.Infobox.Items) != 1 || got.Data.Infobox.Items[0].Key != "Столица" {
		t.Fatalf("infobox = %#v, want stored infobox", got.Data.Infobox)
	}

	if len(got.Data.Links) != 1 || !got.Data.Links[0].Resolved {
		t.Fatalf("links = %#v, want resolved link metadata", got.Data.Links)
	}
}

func TestSearchPagesPublicEndpointRequiresQueryAndReturnsMatches(t *testing.T) {
	t.Parallel()

	fixture := newPageHandlerFixture(t)
	fixture.pages.searchPages = []*domainpage.Page{
		publicTestPage("page-1", "Аккардион", "Аккардион"),
	}

	resp, body := pageRequest(t, fixture.app, "/api/v1/wiki/ru/search")
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("missing query status = %d, want %d; body = %s", resp.StatusCode, http.StatusBadRequest, body)
	}

	resp, body = pageRequest(t, fixture.app, "/api/v1/wiki/ru/search?q=акк&limit=2")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusOK, body)
	}

	var got pageListTestEnvelope
	decodeJSON(t, body, &got)

	if fixture.pages.query != "акк" {
		t.Fatalf("query = %q, want акк", fixture.pages.query)
	}

	if fixture.pages.cursor.Limit != 2 {
		t.Fatalf("cursor limit = %d, want 2", fixture.pages.cursor.Limit)
	}

	if len(got.Data.Pages) != 1 || got.Data.Pages[0].Title != "Аккардион" {
		t.Fatalf("pages = %#v, want search match", got.Data.Pages)
	}
}

func TestGetPageRedirectNoServesSourcePage(t *testing.T) {
	t.Parallel()

	fixture := newPageHandlerFixture(t)
	redirectPage := publicTestPage("page-1", "akkardion", "Аккардион")
	redirectPage.RedirectTarget = "virenor"
	fixture.pages.bySlug["akkardion"] = redirectPage

	targetPage := publicTestPage("page-2", "virenor", "Виренор")
	targetPage.CurrentRevision = "revision-1"
	fixture.pages.bySlug["virenor"] = targetPage
	fixture.revisions.byID["revision-1"] = &domainpage.PageRevision{
		ID:           "revision-1",
		PageID:       "page-2",
		Slug:         "virenor",
		Title:        "Виренор",
		RenderedHTML: "<p>Виренор</p>",
		PublishedBy:  "moderator-1",
	}

	resp, body := pageRequest(t, fixture.app, "/api/v1/wiki/ru/pages/akkardion?redirect=no")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusOK, body)
	}

	var got pageReadEnvelope
	decodeJSON(t, body, &got)

	if got.Data.ID != "page-1" {
		t.Fatalf("id = %q, want page-1 (source page served directly)", got.Data.ID)
	}

	if got.Data.RedirectedFrom != "" {
		t.Fatalf("redirected_from = %q, want empty for redirect=no", got.Data.RedirectedFrom)
	}
}

func TestGetPageFollowsRedirectAndSetsRedirectedFrom(t *testing.T) {
	t.Parallel()

	fixture := newPageHandlerFixture(t)
	redirectPage := publicTestPage("page-1", "akkardion", "Аккардион")
	redirectPage.RedirectTarget = "virenor"
	fixture.pages.bySlug["akkardion"] = redirectPage

	targetPage := publicTestPage("page-2", "virenor", "Виренор")
	targetPage.CurrentRevision = "revision-1"
	fixture.pages.bySlug["virenor"] = targetPage
	fixture.revisions.byID["revision-1"] = &domainpage.PageRevision{
		ID:           "revision-1",
		PageID:       "page-2",
		Slug:         "virenor",
		Title:        "Виренор",
		RenderedHTML: "<p>Виренор</p>",
		PublishedBy:  "moderator-1",
	}

	resp, body := pageRequest(t, fixture.app, "/api/v1/wiki/ru/pages/akkardion")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusOK, body)
	}

	var got pageReadEnvelope
	decodeJSON(t, body, &got)

	if got.Data.ID != "page-2" {
		t.Fatalf("id = %q, want page-2 (redirect target)", got.Data.ID)
	}

	if got.Data.RedirectedFrom != "akkardion" {
		t.Fatalf("redirected_from = %q, want akkardion", got.Data.RedirectedFrom)
	}
}

func publicTestPage(id, slug, title string) *domainpage.Page {
	return &domainpage.Page{
		ID:        id,
		Slug:      slug,
		Title:     title,
		CreatedAt: time.Date(2026, 6, 20, 10, 0, 0, 0, time.UTC),
		UpdatedAt: time.Date(2026, 6, 20, 11, 0, 0, 0, time.UTC),
	}
}

func limitedPageResults(pages []*domainpage.Page, limit int) []*domainpage.Page {
	if limit > 0 && len(pages) > limit {
		return pages[:limit]
	}

	return pages
}

func pageRequest(t *testing.T, app *fiber.App, path string) (*http.Response, []byte) {
	t.Helper()

	req := httptest.NewRequest(http.MethodGet, path, nil)
	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test() error = %v", err)
	}

	return resp, readBody(t, resp)
}

func pageRequestWithHeaders(t *testing.T, app *fiber.App, path string, headers map[string]string) (*http.Response, []byte) {
	t.Helper()

	req := httptest.NewRequest(http.MethodGet, path, nil)
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test() error = %v", err)
	}

	return resp, readBody(t, resp)
}

func TestGetPageETagReturns200WithETagOnFirstRequest(t *testing.T) {
	t.Parallel()

	fixture := newPageHandlerFixture(t)
	page := publicTestPage("page-1", "akkardion", "Аккардион")
	page.CurrentRevision = "revision-1"
	fixture.pages.bySlug[page.Slug] = page
	publishedAt := time.Date(2026, 6, 20, 12, 0, 0, 0, time.UTC)
	fixture.revisions.byID["revision-1"] = &domainpage.PageRevision{
		ID:           "revision-1",
		PageID:       "page-1",
		Slug:         "akkardion",
		Title:        "Аккардион",
		RenderedHTML: "<p>content</p>",
		PublishedBy:  "moderator-1",
		PublishedAt:  publishedAt,
	}

	resp, body := pageRequest(t, fixture.app, "/api/v1/wiki/ru/pages/akkardion")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusOK, body)
	}

	etag := resp.Header.Get("ETag")
	if etag != `W/"revision-1"` {
		t.Fatalf("ETag = %q, want W/\"revision-1\"", etag)
	}

	cc := resp.Header.Get("Cache-Control")
	if cc != "public, no-cache" {
		t.Fatalf("Cache-Control = %q, want \"public, no-cache\"", cc)
	}

	lm := resp.Header.Get("Last-Modified")
	if lm == "" {
		t.Fatalf("Last-Modified header missing")
	}
}

func TestGetPageETagReturns304OnMatchingIfNoneMatch(t *testing.T) {
	t.Parallel()

	fixture := newPageHandlerFixture(t)
	page := publicTestPage("page-1", "akkardion", "Аккардион")
	page.CurrentRevision = "revision-1"
	fixture.pages.bySlug[page.Slug] = page
	fixture.revisions.byID["revision-1"] = &domainpage.PageRevision{
		ID:          "revision-1",
		PageID:      "page-1",
		Slug:        "akkardion",
		Title:       "Аккардион",
		PublishedBy: "moderator-1",
		PublishedAt: time.Date(2026, 6, 20, 12, 0, 0, 0, time.UTC),
	}

	resp, body := pageRequestWithHeaders(t, fixture.app, "/api/v1/wiki/ru/pages/akkardion", map[string]string{
		"If-None-Match": `W/"revision-1"`,
	})
	if resp.StatusCode != http.StatusNotModified {
		t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusNotModified, body)
	}

	etag := resp.Header.Get("ETag")
	if etag != `W/"revision-1"` {
		t.Fatalf("304 response missing ETag, got %q", etag)
	}
}

func TestGetPageETagReturns304OnMatchingIfModifiedSince(t *testing.T) {
	t.Parallel()

	fixture := newPageHandlerFixture(t)
	page := publicTestPage("page-1", "akkardion", "Аккардион")
	page.CurrentRevision = "revision-1"
	fixture.pages.bySlug[page.Slug] = page
	publishedAt := time.Date(2026, 6, 20, 12, 0, 0, 0, time.UTC)
	fixture.revisions.byID["revision-1"] = &domainpage.PageRevision{
		ID:          "revision-1",
		PageID:      "page-1",
		Slug:        "akkardion",
		Title:       "Аккардион",
		PublishedBy: "moderator-1",
		PublishedAt: publishedAt,
	}

	// If-Modified-Since after publishedAt → not modified
	resp, body := pageRequestWithHeaders(t, fixture.app, "/api/v1/wiki/ru/pages/akkardion", map[string]string{
		"If-Modified-Since": publishedAt.Add(time.Hour).UTC().Format(http.TimeFormat),
	})
	if resp.StatusCode != http.StatusNotModified {
		t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusNotModified, body)
	}
}

func TestListPagesWithPrefixPassesPrefixToCursor(t *testing.T) {
	t.Parallel()

	fixture := newPageHandlerFixture(t)
	fixture.pages.listPages = []*domainpage.Page{
		publicTestPage("page-1", "akkardion", "Аккардион"),
	}

	resp, body := pageRequest(t, fixture.app, "/api/v1/wiki/ru/pages?prefix=%D0%90&limit=10")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusOK, body)
	}

	if fixture.pages.cursor.Prefix != "А" {
		t.Fatalf("cursor.Prefix = %q, want А", fixture.pages.cursor.Prefix)
	}
}

func TestRandomPageHandlerReturnsPublishedPage(t *testing.T) {
	t.Parallel()

	fixture := newPageHandlerFixture(t)
	page := publicTestPage("page-1", "akkardion", "Аккардион")
	page.CurrentRevision = "revision-1"
	fixture.pages.randomPage = page

	resp, body := pageRequest(t, fixture.app, "/api/v1/wiki/ru/random")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusOK, body)
	}

	var got struct {
		Data PageSummaryResponse `json:"data"`
		Ok   bool                `json:"ok"`
	}
	decodeJSON(t, body, &got)

	if !got.Ok {
		t.Fatalf("ok = false")
	}

	if got.Data.Slug != "akkardion" {
		t.Fatalf("slug = %q, want akkardion", got.Data.Slug)
	}

	if got.Data.CurrentRevision != "revision-1" {
		t.Fatalf("current_revision = %q, want revision-1", got.Data.CurrentRevision)
	}
}

func TestRandomPageHandlerReturns404WhenNoPublishedPages(t *testing.T) {
	t.Parallel()

	fixture := newPageHandlerFixture(t)
	// no randomPage set

	resp, body := pageRequest(t, fixture.app, "/api/v1/wiki/ru/random")
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusNotFound, body)
	}
}

func TestRandomPageHandlerRejectsBadLanguage(t *testing.T) {
	t.Parallel()

	fixture := newPageHandlerFixture(t)

	resp, body := pageRequest(t, fixture.app, "/api/v1/wiki/xx/random")
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusBadRequest, body)
	}
}

func TestGetPageStubHasNoCacheHeaders(t *testing.T) {
	t.Parallel()

	fixture := newPageHandlerFixture(t)
	// Stub page: no CurrentRevision
	page := publicTestPage("page-1", "stub-page", "Заглушка")
	fixture.pages.bySlug[page.Slug] = page

	resp, body := pageRequest(t, fixture.app, "/api/v1/wiki/ru/pages/stub-page")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusOK, body)
	}

	if etag := resp.Header.Get("ETag"); etag != "" {
		t.Fatalf("stub page must not set ETag, got %q", etag)
	}
}

type pageInfoEnvelope struct {
	Data  PageInfoResponse         `json:"data"`
	Error *webserver.ErrorResponse `json:"error,omitempty"`
	Ok    bool                     `json:"ok"`
}

func TestGetPageInfoEndpointReturnsMetadata(t *testing.T) {
	t.Parallel()

	fixture := newPageHandlerFixture(t)
	page := publicTestPage("page-1", "akkardion", "Аккардион")
	page.CurrentRevision = "revision-2"
	page.Categories = []string{"Города", "Лор"}
	fixture.pages.bySlug[page.Slug] = page

	fixture.revisions.byPage = map[string][]*domainpage.PageRevision{
		"page-1": {
			{
				ID:          "revision-1",
				PageID:      "page-1",
				Slug:        "akkardion",
				Title:       "Аккардион",
				PublishedBy: "author-1",
				PublishedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
			},
			{
				ID:          "revision-2",
				PageID:      "page-1",
				Slug:        "akkardion",
				Title:       "Аккардион v2",
				PublishedBy: "author-2",
				PublishedAt: time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC),
			},
		},
	}

	resp, body := pageRequest(t, fixture.app, "/api/v1/wiki/ru/pages/akkardion/info")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusOK, body)
	}

	var got pageInfoEnvelope
	decodeJSON(t, body, &got)

	if !got.Ok {
		t.Fatalf("ok = false, error = %#v", got.Error)
	}

	if got.Data.ID != "page-1" {
		t.Fatalf("id = %q, want page-1", got.Data.ID)
	}

	if got.Data.Slug != "akkardion" {
		t.Fatalf("slug = %q, want akkardion", got.Data.Slug)
	}

	if got.Data.RevisionCount != 2 {
		t.Fatalf("revision_count = %d, want 2", got.Data.RevisionCount)
	}

	if len(got.Data.Contributors) != 2 {
		t.Fatalf("contributors len = %d, want 2", len(got.Data.Contributors))
	}

	if got.Data.CurrentRevision != "revision-2" {
		t.Fatalf("current_revision = %q, want revision-2", got.Data.CurrentRevision)
	}

	if len(got.Data.Categories) != 2 {
		t.Fatalf("categories len = %d, want 2", len(got.Data.Categories))
	}

	if got.Data.Translations == nil {
		t.Fatalf("translations must not be nil")
	}
}

func TestGetPageInfoEndpointReturns404ForMissingPage(t *testing.T) {
	t.Parallel()

	fixture := newPageHandlerFixture(t)

	resp, _ := pageRequest(t, fixture.app, "/api/v1/wiki/ru/pages/nonexistent/info")
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusNotFound)
	}
}
