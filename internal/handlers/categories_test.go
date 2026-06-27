package handlers

import (
	"context"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/InsideGallery/fandom/internal/domain/account"
	domainpage "github.com/InsideGallery/fandom/internal/domain/page"
	"github.com/gofiber/fiber/v3"

	webserver "github.com/InsideGallery/core/server/webserver"
)

// categoryPageRepo extends pageHandlerPageRepository with CategoryPageRepository methods.
type categoryPageRepo struct {
	pageHandlerPageRepository
	byCategory map[string][]*domainpage.Page
	counts     []domainpage.CategoryCount
}

func (r *categoryPageRepo) ListByCategory(
	_ context.Context,
	name string,
	cursor domainpage.Cursor,
) ([]*domainpage.Page, error) {
	return limitedPageResults(r.byCategory[name], cursor.Limit), nil
}

func (r *categoryPageRepo) ListCategories(_ context.Context, _ string) ([]domainpage.CategoryCount, error) {
	return r.counts, nil
}

type categoryHandlerFixture struct {
	app  *fiber.App
	repo *categoryPageRepo
}

type categoryListEnvelope struct {
	Data  CategoryListResponse     `json:"data"`
	Error *webserver.ErrorResponse `json:"error,omitempty"`
	Ok    bool                     `json:"ok"`
}

func newCategoryHandlerFixture(t *testing.T) *categoryHandlerFixture {
	t.Helper()

	app := fiber.New()
	repo := &categoryPageRepo{
		pageHandlerPageRepository: pageHandlerPageRepository{
			bySlug: make(map[string]*domainpage.Page),
		},
		byCategory: make(map[string][]*domainpage.Page),
	}
	revisions := &pageHandlerRevisionRepository{
		byID: make(map[string]*domainpage.PageRevision),
	}
	accountService := account.NewAccountService(
		newAuthTestAccountRepository(),
		account.WithRoleRepository(newAuthTestRoleRepository()),
	)
	pageService := domainpage.NewService(repo, revisions)
	handler := New(app, accountService, authTestJWTSecret, pageService)
	handler.SetPublicBaseURL("http://localhost:8080")

	if err := handler.InitRoutes(); err != nil {
		t.Fatalf("InitRoutes() error = %v", err)
	}

	return &categoryHandlerFixture{app: app, repo: repo}
}

func TestListCategoriesReturnsAllCounts(t *testing.T) {
	t.Parallel()

	fixture := newCategoryHandlerFixture(t)
	fixture.repo.counts = []domainpage.CategoryCount{
		{Name: "Война", Count: 3},
		{Name: "Лор", Count: 7},
	}

	resp, body := pageRequest(t, fixture.app, "/api/v1/wiki/ru/categories")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusOK, body)
	}

	var got categoryListEnvelope
	decodeJSON(t, body, &got)

	if !got.Ok {
		t.Fatalf("ok = false, error = %#v", got.Error)
	}

	if len(got.Data.Categories) != 2 {
		t.Fatalf("categories count = %d, want 2", len(got.Data.Categories))
	}

	if got.Data.Categories[0].Name != "Война" || got.Data.Categories[0].Count != 3 {
		t.Fatalf("category[0] = %#v, want {Война 3}", got.Data.Categories[0])
	}

	if got.Data.Categories[1].Name != "Лор" || got.Data.Categories[1].Count != 7 {
		t.Fatalf("category[1] = %#v, want {Лор 7}", got.Data.Categories[1])
	}
}

func TestListCategoriesReturnsEmptyListWhenNoneExist(t *testing.T) {
	t.Parallel()

	fixture := newCategoryHandlerFixture(t)

	resp, body := pageRequest(t, fixture.app, "/api/v1/wiki/ru/categories")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusOK, body)
	}

	var got categoryListEnvelope
	decodeJSON(t, body, &got)

	if !got.Ok {
		t.Fatalf("ok = false")
	}

	if got.Data.Categories == nil || len(got.Data.Categories) != 0 {
		t.Fatalf("categories = %#v, want empty slice", got.Data.Categories)
	}
}

func TestListPagesByCategoryReturnsPaginatedResults(t *testing.T) {
	t.Parallel()

	fixture := newCategoryHandlerFixture(t)
	pages := []*domainpage.Page{
		categoryTestPage("page-1", "bitva-pri-virene", "Битва при Вирене", []string{"Война"}),
		categoryTestPage("page-2", "vojna-za-ackordion", "Война за Аккардион", []string{"Война"}),
	}
	fixture.repo.byCategory["Война"] = pages

	resp, body := pageRequest(t, fixture.app, "/api/v1/wiki/ru/categories/"+url.PathEscape("Война")+"?limit=1")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusOK, body)
	}

	var got pageListTestEnvelope
	decodeJSON(t, body, &got)

	if !got.Ok {
		t.Fatalf("ok = false, error = %#v", got.Error)
	}

	if len(got.Data.Pages) != 1 {
		t.Fatalf("pages count = %d, want 1", len(got.Data.Pages))
	}

	if got.Data.Pages[0].Title != "Битва при Вирене" {
		t.Fatalf("page title = %q, want Битва при Вирене", got.Data.Pages[0].Title)
	}

	if got.Data.NextCursor != "page-1" {
		t.Fatalf("next_cursor = %q, want page-1", got.Data.NextCursor)
	}
}

func TestListPagesByCategoryCategoriesFieldPopulated(t *testing.T) {
	t.Parallel()

	fixture := newCategoryHandlerFixture(t)
	page := categoryTestPage("page-1", "bitva", "Битва", []string{"Война", "Лор"})
	fixture.repo.byCategory["Война"] = []*domainpage.Page{page}

	resp, body := pageRequest(t, fixture.app, "/api/v1/wiki/ru/categories/"+url.PathEscape("Война"))
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusOK, body)
	}

	var got pageListTestEnvelope
	decodeJSON(t, body, &got)

	if len(got.Data.Pages) != 1 {
		t.Fatalf("pages count = %d, want 1", len(got.Data.Pages))
	}

	cats := got.Data.Pages[0].Categories
	if len(cats) != 2 || cats[0] != "Война" || cats[1] != "Лор" {
		t.Fatalf("categories = %#v, want [Война Лор]", cats)
	}
}

func categoryTestPage(id, slug, title string, categories []string) *domainpage.Page {
	return &domainpage.Page{
		ID:         id,
		Slug:       slug,
		Title:      title,
		Categories: categories,
		CreatedAt:  time.Date(2026, 6, 27, 10, 0, 0, 0, time.UTC),
		UpdatedAt:  time.Date(2026, 6, 27, 11, 0, 0, 0, time.UTC),
	}
}
