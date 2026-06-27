package handlers

import (
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/InsideGallery/fandom/internal/domain/account"
	domainpage "github.com/InsideGallery/fandom/internal/domain/page"
	"github.com/gofiber/fiber/v3"

	webserver "github.com/InsideGallery/core/server/webserver"
)

type revisionHandlerFixture struct {
	app       *fiber.App
	pages     *handlerPageRepository
	revisions *handlerRevisionRepository
	accounts  *authTestAccountRepository
}

type revisionListEnvelopeTest struct {
	Data       RevisionListResponse     `json:"data"`
	Error      *webserver.ErrorResponse `json:"error,omitempty"`
	Pagination *webserver.Pagination    `json:"pagination,omitempty"`
	Ok         bool                     `json:"ok"`
}

type revisionReadEnvelopeTest struct {
	Data  RevisionReadResponse     `json:"data"`
	Error *webserver.ErrorResponse `json:"error,omitempty"`
	Ok    bool                     `json:"ok"`
}

func newRevisionHandlerFixture(t *testing.T) *revisionHandlerFixture {
	t.Helper()

	app := fiber.New()
	pages := newHandlerPageRepository()
	revisions := &handlerRevisionRepository{
		byID:  make(map[string]*domainpage.PageRevision),
		pages: pages,
	}
	accounts := newAuthTestAccountRepository()
	accountService := account.NewAccountService(
		accounts,
		account.WithRoleRepository(newAuthTestRoleRepository()),
	)
	pageService := domainpage.NewService(pages, revisions)
	handler := New(app, accountService, authTestJWTSecret, pageService)
	handler.SetPublicBaseURL("http://localhost:8080")

	if err := handler.InitRoutes(); err != nil {
		t.Fatalf("InitRoutes() error = %v", err)
	}

	return &revisionHandlerFixture{
		app:       app,
		pages:     pages,
		revisions: revisions,
		accounts:  accounts,
	}
}

func seedRevisionFixture(fixture *revisionHandlerFixture) (page *domainpage.Page, rev1, rev2 *domainpage.PageRevision) {
	page = publicTestPage("page-1", "akkardion", "Аккардион")
	page.CurrentRevision = "rev-2"
	fixture.pages.byID["page-1"] = page
	fixture.pages.bySlug["akkardion"] = page

	publishedAt := time.Date(2026, 6, 20, 12, 0, 0, 0, time.UTC)
	rev1 = &domainpage.PageRevision{
		ID:           "rev-1",
		PageID:       "page-1",
		Slug:         "akkardion",
		Title:        "Аккардион",
		Markdown:     "# Аккардион",
		RenderedHTML: "<h1>Аккардион</h1>",
		Links:        []domainpage.RevisionLink{{Target: "Виренор", Slug: "virenor", Title: "Виренор", Resolved: true}},
		Headings:     []domainpage.RevisionHeading{{Level: 1, Text: "Аккардион", ID: "Аккардион"}},
		Infobox:      domainpage.RevisionInfobox{Items: []domainpage.RevisionInfoboxItem{{Key: "Столица", Value: "Виренор"}}},
		PublishedBy:  "mod-1",
		PublishedAt:  publishedAt,
	}
	rev2 = &domainpage.PageRevision{
		ID:           "rev-2",
		PageID:       "page-1",
		BaseRevision: "rev-1",
		Slug:         "akkardion",
		Title:        "Аккардион v2",
		Markdown:     "# Аккардион v2",
		RenderedHTML: "<h1>Аккардион v2</h1>",
		PublishedBy:  "mod-2",
		PublishedAt:  publishedAt.Add(time.Hour),
	}
	fixture.revisions.byID["rev-1"] = rev1
	fixture.revisions.byID["rev-2"] = rev2

	return page, rev1, rev2
}

func TestListRevisionsBySlugReturnsSummariesWithoutMarkdown(t *testing.T) {
	t.Parallel()

	fixture := newRevisionHandlerFixture(t)
	seedRevisionFixture(fixture)

	resp, body := pageRequest(t, fixture.app, "/api/v1/wiki/ru/pages/akkardion/revisions")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusOK, body)
	}

	var got revisionListEnvelopeTest
	decodeJSON(t, body, &got)

	if !got.Ok {
		t.Fatalf("ok = false, error = %#v", got.Error)
	}

	if len(got.Data.Revisions) != 2 {
		t.Fatalf("revisions count = %d, want 2", len(got.Data.Revisions))
	}

	for _, r := range got.Data.Revisions {
		if r.ID == "" {
			t.Fatal("revision summary must have non-empty id")
		}

		if r.Slug != "akkardion" {
			t.Fatalf("slug = %q, want akkardion", r.Slug)
		}
	}
}

func TestListRevisionsBySlugNotFound(t *testing.T) {
	t.Parallel()

	fixture := newRevisionHandlerFixture(t)

	resp, body := pageRequest(t, fixture.app, "/api/v1/wiki/ru/pages/"+url.PathEscape("no-such-page")+"/revisions")
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusNotFound, body)
	}
}

func TestListRevisionsBySlugCursorPaging(t *testing.T) {
	t.Parallel()

	fixture := newRevisionHandlerFixture(t)
	seedRevisionFixture(fixture)

	resp, body := pageRequest(t, fixture.app, "/api/v1/wiki/ru/pages/akkardion/revisions?limit=1")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusOK, body)
	}

	var got revisionListEnvelopeTest
	decodeJSON(t, body, &got)

	if len(got.Data.Revisions) != 1 {
		t.Fatalf("revisions count = %d, want 1 with limit=1", len(got.Data.Revisions))
	}

	if got.Data.NextCursor == "" {
		t.Fatal("next_cursor must be non-empty when more revisions exist")
	}

	if got.Pagination == nil || got.Pagination.PerPage != 1 {
		t.Fatalf("pagination = %#v, want per_page 1", got.Pagination)
	}
}

func TestGetRevisionByIDReturnsFullContent(t *testing.T) {
	t.Parallel()

	fixture := newRevisionHandlerFixture(t)
	_, rev1, _ := seedRevisionFixture(fixture)

	resp, body := pageRequest(t, fixture.app, "/api/v1/wiki/revisions/rev-1")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusOK, body)
	}

	var got revisionReadEnvelopeTest
	decodeJSON(t, body, &got)

	if !got.Ok {
		t.Fatalf("ok = false, error = %#v", got.Error)
	}

	cases := []struct {
		name string
		got  string
		want string
	}{
		{"id", got.Data.ID, rev1.ID},
		{"page_id", got.Data.PageID, rev1.PageID},
		{"slug", got.Data.Slug, rev1.Slug},
		{"title", got.Data.Title, rev1.Title},
		{"markdown", got.Data.Markdown, rev1.Markdown},
		{"rendered_html", got.Data.RenderedHTML, rev1.RenderedHTML},
		{"published_by", got.Data.PublishedBy, rev1.PublishedBy},
	}
	for _, tc := range cases {
		if tc.got != tc.want {
			t.Errorf("%s = %q, want %q", tc.name, tc.got, tc.want)
		}
	}

	if len(got.Data.Links) != 1 || !got.Data.Links[0].Resolved {
		t.Errorf("links = %#v, want one resolved link", got.Data.Links)
	}

	if len(got.Data.Headings) != 1 || got.Data.Headings[0].Level != 1 {
		t.Errorf("headings = %#v, want one h1", got.Data.Headings)
	}

	if len(got.Data.Infobox.Items) != 1 || got.Data.Infobox.Items[0].Key != "Столица" {
		t.Errorf("infobox = %#v, want Столица item", got.Data.Infobox)
	}
}

func TestGetRevisionByIDNotFound(t *testing.T) {
	t.Parallel()

	fixture := newRevisionHandlerFixture(t)

	resp, body := pageRequest(t, fixture.app, "/api/v1/wiki/revisions/no-such-revision-id")
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusNotFound, body)
	}
}

func TestListRevisionsIncludesResolvedAuthor(t *testing.T) {
	t.Parallel()

	fixture := newRevisionHandlerFixture(t)
	seedRevisionFixture(fixture)

	fixture.accounts.accounts["mod-1"] = &account.Account{ID: "mod-1", Email: "mod1@example.com", RoleID: account.RoleIDModerator}

	resp, body := pageRequest(t, fixture.app, "/api/v1/wiki/ru/pages/akkardion/revisions")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusOK, body)
	}

	var got revisionListEnvelopeTest
	decodeJSON(t, body, &got)

	found := false
	for _, rev := range got.Data.Revisions {
		if rev.ID == "rev-1" {
			found = true
			if rev.Author == nil {
				t.Fatal("author should be set for rev-1 (mod-1 is in the repo)")
			}
			if rev.Author.Name != "mod1@example.com" {
				t.Errorf("author.name = %q, want %q", rev.Author.Name, "mod1@example.com")
			}
			if rev.Author.ID != "mod-1" {
				t.Errorf("author.id = %q, want %q", rev.Author.ID, "mod-1")
			}
		}
	}

	if !found {
		t.Fatal("rev-1 not found in response")
	}
}

func TestListRevisionsUnresolvedAuthorFallsBackToID(t *testing.T) {
	t.Parallel()

	fixture := newRevisionHandlerFixture(t)
	seedRevisionFixture(fixture)

	// mod-2 is not seeded, so it is unresolvable (deleted/legacy account).

	resp, body := pageRequest(t, fixture.app, "/api/v1/wiki/ru/pages/akkardion/revisions")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusOK, body)
	}

	var got revisionListEnvelopeTest
	decodeJSON(t, body, &got)

	for _, rev := range got.Data.Revisions {
		if rev.ID == "rev-2" {
			if rev.Author == nil {
				t.Fatal("author should be set even for an unresolvable published_by")
			}
			if rev.Author.ID != "mod-2" {
				t.Errorf("author.id = %q, want %q", rev.Author.ID, "mod-2")
			}
			if rev.Author.Name != "mod-2" {
				t.Errorf("author.name = %q, want fallback %q", rev.Author.Name, "mod-2")
			}
		}
	}
}

func TestGetRevisionByIDIncludesResolvedAuthor(t *testing.T) {
	t.Parallel()

	fixture := newRevisionHandlerFixture(t)
	_, rev1, _ := seedRevisionFixture(fixture)

	fixture.accounts.accounts["mod-1"] = &account.Account{ID: "mod-1", Email: "mod1@example.com", RoleID: account.RoleIDModerator}

	resp, body := pageRequest(t, fixture.app, "/api/v1/wiki/revisions/"+rev1.ID)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusOK, body)
	}

	var got revisionReadEnvelopeTest
	decodeJSON(t, body, &got)

	if got.Data.Author == nil {
		t.Fatal("author should be set when account is resolvable")
	}

	if got.Data.Author.Name != "mod1@example.com" {
		t.Errorf("author.name = %q, want %q", got.Data.Author.Name, "mod1@example.com")
	}
}
