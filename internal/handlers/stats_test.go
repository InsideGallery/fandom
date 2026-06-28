package handlers

import (
	"context"
	"net/http"
	"testing"

	"github.com/InsideGallery/fandom/internal/domain/account"
	domainpage "github.com/InsideGallery/fandom/internal/domain/page"
	"github.com/gofiber/fiber/v3"

	webserver "github.com/InsideGallery/core/server/webserver"
)

// statsPageRepository implements all interfaces needed to exercise the stats path.
type statsPageRepository struct {
	pages          []*domainpage.Page
	categories     []domainpage.CategoryCount
	publishedCount int64
	stubCount      int64
	imageCount     int64
}

func (r *statsPageRepository) Create(_ context.Context, p *domainpage.Page) error {
	r.pages = append(r.pages, p)
	return nil
}

func (r *statsPageRepository) GetByID(_ context.Context, id string) (*domainpage.Page, error) {
	for _, p := range r.pages {
		if p.ID == id {
			return p, nil
		}
	}
	return nil, domainpage.ErrPageNotFound
}

func (r *statsPageRepository) GetBySlug(_ context.Context, slug string) (*domainpage.Page, error) {
	for _, p := range r.pages {
		if p.Slug == slug {
			return p, nil
		}
	}
	return nil, domainpage.ErrPageNotFound
}

func (r *statsPageRepository) GetBySlugOrAlias(_ context.Context, slug string) (*domainpage.Page, error) {
	return r.GetBySlug(context.Background(), slug)
}

func (r *statsPageRepository) GetByLangSlug(_ context.Context, _, slug string) (*domainpage.Page, error) {
	return r.GetBySlug(context.Background(), slug)
}

func (r *statsPageRepository) GetByLangSlugOrAlias(_ context.Context, _, slug string) (*domainpage.Page, error) {
	return r.GetBySlug(context.Background(), slug)
}

func (r *statsPageRepository) ListByTranslationGroup(_ context.Context, _ string) ([]*domainpage.Page, error) {
	return nil, nil
}

func (r *statsPageRepository) List(_ context.Context, _ domainpage.Cursor) ([]*domainpage.Page, error) {
	return r.pages, nil
}

func (r *statsPageRepository) Search(_ context.Context, _ string, _ domainpage.Cursor) ([]*domainpage.Page, error) {
	return nil, nil
}

func (r *statsPageRepository) ListByCategory(_ context.Context, _ string, _ domainpage.Cursor) ([]*domainpage.Page, error) {
	return nil, nil
}

func (r *statsPageRepository) ListCategories(_ context.Context, _ string) ([]domainpage.CategoryCount, error) {
	return r.categories, nil
}

func (r *statsPageRepository) CountPublished(_ context.Context) (int64, error) {
	return r.publishedCount, nil
}

func (r *statsPageRepository) CountStubs(_ context.Context) (int64, error) {
	return r.stubCount, nil
}

func (r *statsPageRepository) CountImages(_ context.Context) (int64, error) {
	return r.imageCount, nil
}

// statsRevisionRepository implements RevisionRepository + StatsRevisionRepository.
type statsRevisionRepository struct {
	revisionCount int64
}

func (r *statsRevisionRepository) GetByID(_ context.Context, _ string) (*domainpage.PageRevision, error) {
	return nil, domainpage.ErrRevisionNotFound
}

func (r *statsRevisionRepository) ListByPage(_ context.Context, _ string, _ domainpage.Cursor) ([]*domainpage.PageRevision, error) {
	return nil, nil
}

func (r *statsRevisionRepository) PublishRevision(_ context.Context, _ *domainpage.PageRevision, _ string) error {
	return nil
}

func (r *statsRevisionRepository) CountRevisions(_ context.Context) (int64, error) {
	return r.revisionCount, nil
}

// statsAccountRepository adds CountByRole on top of the standard test repo.
type statsAccountRepository struct {
	*authTestAccountRepository
	byRole map[string]int64
}

func (r *statsAccountRepository) CountByRole(_ context.Context) (map[string]int64, error) {
	if r.byRole == nil {
		return map[string]int64{}, nil
	}

	return r.byRole, nil
}

type statsEnvelope struct {
	Data  SiteStatsResponse        `json:"data"`
	Error *webserver.ErrorResponse `json:"error,omitempty"`
	Ok    bool                     `json:"ok"`
}

func newStatsHandlerFixture(t *testing.T) (*fiber.App, *statsPageRepository, *statsRevisionRepository, *statsAccountRepository) {
	t.Helper()

	pages := &statsPageRepository{
		categories: []domainpage.CategoryCount{
			{Name: "characters", Count: 3},
			{Name: "locations", Count: 5},
		},
		publishedCount: 10,
		stubCount:      2,
		imageCount:     7,
	}

	revisions := &statsRevisionRepository{revisionCount: 25}

	baseAccounts := newAuthTestAccountRepository()
	accRepo := &statsAccountRepository{
		authTestAccountRepository: baseAccounts,
		byRole: map[string]int64{
			"contributor": 8,
			"moderator":   1,
		},
	}

	accountService := account.NewAccountService(
		accRepo,
		account.WithRoleRepository(newAuthTestRoleRepository()),
	)

	pageService := domainpage.NewService(pages, revisions)

	app := fiber.New()
	handler := New(app, accountService, authTestJWTSecret, pageService)
	handler.SetPublicBaseURL("http://localhost:8080")

	if err := handler.InitRoutes(); err != nil {
		t.Fatalf("InitRoutes() error = %v", err)
	}

	return app, pages, revisions, accRepo
}

func TestGetStatsReturnsCountShape(t *testing.T) {
	t.Parallel()

	app, _, _, _ := newStatsHandlerFixture(t)

	resp, body := pageRequest(t, app, "/api/v1/wiki/stats")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusOK, body)
	}

	var got statsEnvelope
	decodeJSON(t, body, &got)

	if !got.Ok {
		t.Fatalf("ok = false, error = %#v", got.Error)
	}

	if got.Data.PublishedPages != 10 {
		t.Fatalf("published_pages = %d, want 10", got.Data.PublishedPages)
	}

	if got.Data.StubPages != 2 {
		t.Fatalf("stub_pages = %d, want 2", got.Data.StubPages)
	}

	if got.Data.TotalRevisions != 25 {
		t.Fatalf("total_revisions = %d, want 25", got.Data.TotalRevisions)
	}

	if got.Data.Images != 7 {
		t.Fatalf("images = %d, want 7", got.Data.Images)
	}

	if got.Data.Categories != 2 {
		t.Fatalf("categories = %d, want 2 (from fixture)", got.Data.Categories)
	}

	if got.Data.AccountsByRole["contributor"] != 8 {
		t.Fatalf("accounts_by_role[contributor] = %d, want 8", got.Data.AccountsByRole["contributor"])
	}

	if got.Data.AccountsByRole["moderator"] != 1 {
		t.Fatalf("accounts_by_role[moderator] = %d, want 1", got.Data.AccountsByRole["moderator"])
	}
}

func TestGetStatsReturnsOKWithZerosWhenNoData(t *testing.T) {
	t.Parallel()

	pages := &statsPageRepository{}
	revisions := &statsRevisionRepository{}
	accRepo := &statsAccountRepository{authTestAccountRepository: newAuthTestAccountRepository()}
	accountService := account.NewAccountService(
		accRepo,
		account.WithRoleRepository(newAuthTestRoleRepository()),
	)
	pageService := domainpage.NewService(pages, revisions)

	app := fiber.New()
	handler := New(app, accountService, authTestJWTSecret, pageService)
	handler.SetPublicBaseURL("http://localhost:8080")

	if err := handler.InitRoutes(); err != nil {
		t.Fatalf("InitRoutes() error = %v", err)
	}

	resp, body := pageRequest(t, app, "/api/v1/wiki/stats")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusOK, body)
	}

	var got statsEnvelope
	decodeJSON(t, body, &got)

	if !got.Ok {
		t.Fatalf("ok = false")
	}

	if got.Data.AccountsByRole == nil {
		t.Fatal("accounts_by_role must not be nil even when empty")
	}
}
