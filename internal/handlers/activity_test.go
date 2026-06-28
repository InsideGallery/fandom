package handlers

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/InsideGallery/fandom/internal/domain/account"
	domainpage "github.com/InsideGallery/fandom/internal/domain/page"
	"github.com/gofiber/fiber/v3"

	webserver "github.com/InsideGallery/core/server/webserver"
)

// recentRevisionRepository implements both RevisionRepository and RecentRevisionRepository
// so it satisfies the service's type-assertion for the recent-changes feed.
type recentRevisionRepository struct {
	revisions []*domainpage.PageRevision
}

func (r *recentRevisionRepository) GetByID(_ context.Context, id string) (*domainpage.PageRevision, error) {
	for _, rev := range r.revisions {
		if rev.ID == id {
			return rev, nil
		}
	}

	return nil, domainpage.ErrRevisionNotFound
}

func (r *recentRevisionRepository) ListByPage(_ context.Context, _ string, _ domainpage.Cursor) ([]*domainpage.PageRevision, error) {
	return nil, nil
}

func (r *recentRevisionRepository) PublishRevision(_ context.Context, _ *domainpage.PageRevision, _ string) error {
	return nil
}

func (r *recentRevisionRepository) ListRecent(_ context.Context, cursor domainpage.RecentCursor) ([]*domainpage.PageRevision, error) {
	result := make([]*domainpage.PageRevision, 0, len(r.revisions))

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

type recentChangesEnvelopeTest struct {
	Data       RecentChangesResponse    `json:"data"`
	Error      *webserver.ErrorResponse `json:"error,omitempty"`
	Pagination *webserver.Pagination    `json:"pagination,omitempty"`
	Ok         bool                     `json:"ok"`
}

func newActivityHandlerFixture(t *testing.T) (*fiber.App, *recentRevisionRepository) {
	t.Helper()

	app := fiber.New()
	pages := newHandlerPageRepository()
	revisions := &recentRevisionRepository{}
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

	return app, revisions
}

func TestGetRecentChangesReturnsEnvelopeWithChanges(t *testing.T) {
	t.Parallel()

	app, revisions := newActivityHandlerFixture(t)

	base := time.Date(2026, 6, 20, 12, 0, 0, 0, time.UTC)
	revisions.revisions = []*domainpage.PageRevision{
		{ID: "rev-2", PageID: "page-1", Slug: "akkardion", Title: "Аккардион v2", Language: "ru", PublishedBy: "mod-1", PublishedAt: base.Add(time.Hour)},
		{ID: "rev-1", PageID: "page-1", Slug: "akkardion", Title: "Аккардион", Language: "ru", PublishedBy: "mod-1", PublishedAt: base},
	}

	resp, body := pageRequest(t, app, "/api/v1/wiki/recent-changes")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusOK, body)
	}

	var got recentChangesEnvelopeTest
	decodeJSON(t, body, &got)

	if !got.Ok {
		t.Fatalf("ok = false, error = %#v", got.Error)
	}

	if len(got.Data.Changes) != 2 {
		t.Fatalf("changes count = %d, want 2", len(got.Data.Changes))
	}

	first := got.Data.Changes[0]
	if first.RevisionID == "" {
		t.Fatal("revision_id must be non-empty")
	}

	if first.PageID == "" {
		t.Fatal("page_id must be non-empty")
	}

	if first.Slug != "akkardion" {
		t.Fatalf("slug = %q, want %q", first.Slug, "akkardion")
	}
}

func TestGetRecentChangesLimitCapAt50(t *testing.T) {
	t.Parallel()

	app, revisions := newActivityHandlerFixture(t)

	base := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)

	for i := range 60 {
		revisions.revisions = append(revisions.revisions, &domainpage.PageRevision{
			ID:          fmt.Sprintf("rev-%d", i),
			PageID:      "page-1",
			Slug:        "akkardion",
			Title:       "Аккардион",
			Language:    "ru",
			PublishedBy: "mod-1",
			PublishedAt: base.Add(time.Duration(i) * time.Hour),
		})
	}

	resp, body := pageRequest(t, app, "/api/v1/wiki/recent-changes?limit=200")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusOK, body)
	}

	var got recentChangesEnvelopeTest
	decodeJSON(t, body, &got)

	if len(got.Data.Changes) > recentChangesMaxItems {
		t.Fatalf("changes count = %d, must be ≤ %d (cap)", len(got.Data.Changes), recentChangesMaxItems)
	}
}

func TestGetRecentChangesBeforeCursorFilters(t *testing.T) {
	t.Parallel()

	app, revisions := newActivityHandlerFixture(t)

	base := time.Date(2026, 6, 20, 12, 0, 0, 0, time.UTC)
	revisions.revisions = []*domainpage.PageRevision{
		{ID: "rev-new", PageID: "page-1", Slug: "akkardion", Title: "Новая", Language: "ru", PublishedBy: "mod-1", PublishedAt: base.Add(time.Hour)},
		{ID: "rev-old", PageID: "page-1", Slug: "akkardion", Title: "Старая", Language: "ru", PublishedBy: "mod-1", PublishedAt: base},
	}

	// Use the "new" revision's published_at as the before cursor — only "old" should appear.
	before := base.Add(time.Hour).UTC().Format(time.RFC3339Nano)

	resp, body := pageRequest(t, app, "/api/v1/wiki/recent-changes?before="+before)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusOK, body)
	}

	var got recentChangesEnvelopeTest
	decodeJSON(t, body, &got)

	if len(got.Data.Changes) != 1 {
		t.Fatalf("changes count = %d, want 1 (only entries before cursor)", len(got.Data.Changes))
	}

	if got.Data.Changes[0].RevisionID != "rev-old" {
		t.Fatalf("revision_id = %q, want rev-old", got.Data.Changes[0].RevisionID)
	}
}

func TestGetRecentChangesBadBeforeCursorReturns400(t *testing.T) {
	t.Parallel()

	app, _ := newActivityHandlerFixture(t)

	resp, _ := pageRequest(t, app, "/api/v1/wiki/recent-changes?before=not-a-timestamp")
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusBadRequest)
	}
}

func TestGetRecentChangesNextBeforeCursorSetWhenMoreExist(t *testing.T) {
	t.Parallel()

	app, revisions := newActivityHandlerFixture(t)

	base := time.Date(2026, 6, 20, 12, 0, 0, 0, time.UTC)
	revisions.revisions = []*domainpage.PageRevision{
		{ID: "rev-3", PageID: "page-1", Slug: "s", Title: "T3", Language: "ru", PublishedBy: "m", PublishedAt: base.Add(2 * time.Hour)},
		{ID: "rev-2", PageID: "page-1", Slug: "s", Title: "T2", Language: "ru", PublishedBy: "m", PublishedAt: base.Add(time.Hour)},
		{ID: "rev-1", PageID: "page-1", Slug: "s", Title: "T1", Language: "ru", PublishedBy: "m", PublishedAt: base},
	}

	resp, body := pageRequest(t, app, "/api/v1/wiki/recent-changes?limit=2")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusOK, body)
	}

	var got recentChangesEnvelopeTest
	decodeJSON(t, body, &got)

	if len(got.Data.Changes) != 2 {
		t.Fatalf("changes count = %d, want 2 with limit=2", len(got.Data.Changes))
	}

	if got.Data.NextBefore == "" {
		t.Fatal("next_before must be non-empty when more revisions exist")
	}
}
