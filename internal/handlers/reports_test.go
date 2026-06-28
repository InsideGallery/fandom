package handlers

import (
	"context"
	"net/http"
	"testing"

	"github.com/InsideGallery/fandom/internal/domain/account"
	domaingraph "github.com/InsideGallery/fandom/internal/domain/graph"
	"github.com/InsideGallery/fandom/pkg/markdown"
	"github.com/gofiber/fiber/v3"

	webserver "github.com/InsideGallery/core/server/webserver"
)

type reportEnvelope struct {
	Data  ReportResponse           `json:"data"`
	Error *webserver.ErrorResponse `json:"error,omitempty"`
	Ok    bool                     `json:"ok"`
}

type reportHandlerGraphRepository struct {
	pages []domaingraph.PageLinks
	err   error
}

func (r *reportHandlerGraphRepository) ListOutboundLinks(_ context.Context, _ string) ([]domaingraph.PageLinks, error) {
	if r.err != nil {
		return nil, r.err
	}

	return r.pages, nil
}

func newReportHandlerFixture(t *testing.T, pages []domaingraph.PageLinks) *fiber.App {
	t.Helper()

	app := fiber.New()
	accountService := account.NewAccountService(
		newAuthTestAccountRepository(),
		account.WithRoleRepository(newAuthTestRoleRepository()),
	)
	handler := New(app, accountService, authTestJWTSecret)
	handler.SetPublicBaseURL("http://localhost:8080")
	handler.SetGraphService(domaingraph.NewService(&reportHandlerGraphRepository{pages: pages}))

	if err := handler.InitRoutes(); err != nil {
		t.Fatalf("InitRoutes() error = %v", err)
	}

	return app
}

func reportTestPages() []domaingraph.PageLinks {
	return []domaingraph.PageLinks{
		{
			ID: "page-alpha", Slug: "alpha", Title: "Alpha", CurrentRevision: "rev-a",
			Links: []markdown.Link{
				{Target: "beta", Slug: "beta", Title: "Beta", Resolved: true},
				{Target: "missing-page", Title: "Missing Page", Resolved: false},
			},
		},
		{
			ID: "page-beta", Slug: "beta", Title: "Beta", CurrentRevision: "rev-b",
			Links: []markdown.Link{
				{Target: "alpha", Slug: "alpha", Title: "Alpha", Resolved: true},
			},
		},
		// stub: no revision → Missing+Stub
		{ID: "page-stub", Slug: "stub", Title: "Stub Page"},
		// orphan: published but nothing links to it
		{ID: "page-orphan", Slug: "orphan", Title: "Orphan", CurrentRevision: "rev-o"},
	}
}

func TestGetReportWantedReturnsOK(t *testing.T) {
	t.Parallel()

	app := newReportHandlerFixture(t, reportTestPages())

	resp, body := pageRequest(t, app, "/api/v1/wiki/reports/wanted")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusOK, body)
	}

	var got reportEnvelope
	decodeJSON(t, body, &got)

	if !got.Ok {
		t.Fatalf("ok = false, error = %#v", got.Error)
	}

	if got.Data.Kind != "wanted" {
		t.Fatalf("kind = %q, want wanted", got.Data.Kind)
	}

	// stub + synthetic "Missing Page" = 2 missing nodes
	if got.Data.Total != 2 {
		t.Fatalf("total = %d, want 2; nodes = %v", got.Data.Total, got.Data.Nodes)
	}

	if len(got.Data.Nodes) != got.Data.Total {
		t.Fatalf("nodes len %d != total %d", len(got.Data.Nodes), got.Data.Total)
	}
}

func TestGetReportOrphansReturnsOK(t *testing.T) {
	t.Parallel()

	app := newReportHandlerFixture(t, reportTestPages())

	resp, body := pageRequest(t, app, "/api/v1/wiki/reports/orphans")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusOK, body)
	}

	var got reportEnvelope
	decodeJSON(t, body, &got)

	if !got.Ok {
		t.Fatalf("ok = false, error = %#v", got.Error)
	}

	if got.Data.Kind != "orphans" {
		t.Fatalf("kind = %q, want orphans", got.Data.Kind)
	}

	// orphan has no inbound links; alpha and beta link to each other
	if got.Data.Total != 1 {
		t.Fatalf("total = %d, want 1 (orphan only); nodes = %v", got.Data.Total, got.Data.Nodes)
	}

	if got.Data.Nodes[0].Slug != "orphan" {
		t.Fatalf("nodes[0].Slug = %q, want orphan", got.Data.Nodes[0].Slug)
	}
}

func TestGetReportDeadEndsReturnsOK(t *testing.T) {
	t.Parallel()

	app := newReportHandlerFixture(t, reportTestPages())

	resp, body := pageRequest(t, app, "/api/v1/wiki/reports/dead-ends")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusOK, body)
	}

	var got reportEnvelope
	decodeJSON(t, body, &got)

	if !got.Ok {
		t.Fatalf("ok = false, error = %#v", got.Error)
	}

	if got.Data.Kind != "dead-ends" {
		t.Fatalf("kind = %q, want dead-ends", got.Data.Kind)
	}

	// orphan has no outbound links; alpha→beta+missing, beta→alpha
	if got.Data.Total != 1 {
		t.Fatalf("total = %d, want 1 (orphan only); nodes = %v", got.Data.Total, got.Data.Nodes)
	}

	if got.Data.Nodes[0].Slug != "orphan" {
		t.Fatalf("nodes[0].Slug = %q, want orphan", got.Data.Nodes[0].Slug)
	}
}

func TestGetReportUnknownKindReturns404(t *testing.T) {
	t.Parallel()

	app := newReportHandlerFixture(t, reportTestPages())

	resp, _ := pageRequest(t, app, "/api/v1/wiki/reports/unknown-kind")
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusNotFound)
	}
}

func TestGetReportLangFilterPassedThrough(t *testing.T) {
	t.Parallel()

	// lang filter is a pass-through to the graph builder; the handler must accept it
	app := newReportHandlerFixture(t, reportTestPages())

	resp, body := pageRequest(t, app, "/api/v1/wiki/reports/wanted?lang=ru")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusOK, body)
	}
}
