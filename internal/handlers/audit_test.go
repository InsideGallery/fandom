package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/InsideGallery/fandom/internal/domain/account"
	domainaudit "github.com/InsideGallery/fandom/internal/domain/audit"
	domainpage "github.com/InsideGallery/fandom/internal/domain/page"
	domainproposal "github.com/InsideGallery/fandom/internal/domain/proposal"
	"github.com/gofiber/fiber/v3"

	webserver "github.com/InsideGallery/core/server/webserver"
)

// auditHandlerRepo is an in-memory audit repository for handler-level tests.
type auditHandlerRepo struct {
	entries []*domainaudit.Entry
}

func (r *auditHandlerRepo) Append(_ context.Context, entry *domainaudit.Entry) error {
	if err := entry.Validate(); err != nil {
		return err
	}

	r.entries = append(r.entries, entry)

	return nil
}

func (r *auditHandlerRepo) ListBefore(_ context.Context, cursor domainaudit.Cursor) ([]*domainaudit.Entry, error) {
	var result []*domainaudit.Entry

	for i := len(r.entries) - 1; i >= 0; i-- {
		e := r.entries[i]
		if !cursor.Before.IsZero() && !e.At.Before(cursor.Before) {
			continue
		}

		result = append(result, e)
	}

	if cursor.Limit > 0 && len(result) > cursor.Limit {
		result = result[:cursor.Limit]
	}

	return result, nil
}

type auditHandlerEnvelope struct {
	Data  AuditLogResponse         `json:"data"`
	Error *webserver.ErrorResponse `json:"error,omitempty"`
	Ok    bool                     `json:"ok"`
}

func newProposalHandlerFixtureWithAudit(t *testing.T) (*proposalHandlerFixture, *auditHandlerRepo) {
	t.Helper()

	auditRepo := &auditHandlerRepo{}
	auditSvc := domainaudit.NewService(auditRepo)

	app := fiber.New()
	pages := newHandlerPageRepository()
	revisions := &handlerRevisionRepository{
		byID:  make(map[string]*domainpage.PageRevision),
		pages: pages,
	}
	proposals := &handlerProposalRepository{}
	accountService := account.NewAccountService(
		newAuthTestAccountRepository(),
		account.WithRoleRepository(newAuthTestRoleRepository()),
	)
	pageService := domainpage.NewService(pages, revisions)
	proposalService := domainproposal.NewService(proposals, pageService)
	handler := New(app, accountService, authTestJWTSecret, pageService)
	handler.SetProposalService(proposalService)
	handler.SetAuditService(auditSvc)
	handler.SetPublicBaseURL("http://localhost:8080")

	if err := handler.InitRoutes(); err != nil {
		t.Fatalf("InitRoutes() error = %v", err)
	}

	return &proposalHandlerFixture{
		app:       app,
		pages:     pages,
		revisions: revisions,
		proposals: proposals,
	}, auditRepo
}

func TestApproveProposalWritesAuditEntry(t *testing.T) {
	t.Parallel()

	fixture, auditRepo := newProposalHandlerFixtureWithAudit(t)
	stub := &domainpage.Page{
		ID:        "page-1",
		Slug:      "test-page",
		Title:     "Test Page",
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
	}
	fixture.pages.byID[stub.ID] = stub
	fixture.pages.bySlug[stub.Slug] = stub
	fixture.proposals.proposals = []*domainproposal.Proposal{
		{
			ID:               "proposal-1",
			Kind:             domainproposal.KindNew,
			ProposedMarkdown: "# Test Page",
			Status:           domainproposal.StatusPending,
			AuthorID:         "author-1",
			Title:            "Test Page",
			Slug:             "test-page",
			CreatedAt:        time.Now().UTC(),
			UpdatedAt:        time.Now().UTC(),
		},
	}
	token := proposalHandlerToken(t, account.RoleIDModerator, "moderator-1")

	resp, body := proposalPostJSON(t, fixture.app, "/api/v1/wiki/moderation/proposals/proposal-1/approve", token, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusOK, body)
	}

	if len(auditRepo.entries) != 1 {
		t.Fatalf("audit entries = %d, want 1 after approve", len(auditRepo.entries))
	}

	e := auditRepo.entries[0]
	if e.Action != domainaudit.ActionProposalApprove {
		t.Errorf("audit action = %q, want %q", e.Action, domainaudit.ActionProposalApprove)
	}

	if e.TargetType != "proposal" {
		t.Errorf("audit target_type = %q, want \"proposal\"", e.TargetType)
	}

	if e.TargetID != "proposal-1" {
		t.Errorf("audit target_id = %q, want \"proposal-1\"", e.TargetID)
	}
}

func TestGetAuditLogRequiresModerator(t *testing.T) {
	t.Parallel()

	fixture, auditRepo := newProposalHandlerFixtureWithAudit(t)
	_ = auditRepo

	// Anonymous request must be rejected with 401.
	req := httptest.NewRequest(http.MethodGet, "/api/v1/wiki/moderation/audit", nil)
	resp, err := fixture.app.Test(req)
	if err != nil {
		t.Fatalf("app.Test() error = %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("anonymous status = %d, want %d", resp.StatusCode, http.StatusUnauthorized)
	}

	// Contributor (non-moderator) must be rejected with 403.
	contributorToken := proposalHandlerToken(t, account.RoleIDContributor, "contributor-1")
	req = httptest.NewRequest(http.MethodGet, "/api/v1/wiki/moderation/audit", nil)
	req.Header.Set("Authorization", "Bearer "+contributorToken)
	resp2, err := fixture.app.Test(req)
	if err != nil {
		t.Fatalf("app.Test() error = %v", err)
	}
	defer resp2.Body.Close()

	if resp2.StatusCode != http.StatusForbidden {
		t.Errorf("contributor status = %d, want %d", resp2.StatusCode, http.StatusForbidden)
	}
}

func TestGetAuditLogReturnsModeratorsEntries(t *testing.T) {
	t.Parallel()

	fixture, auditRepo := newProposalHandlerFixtureWithAudit(t)
	_ = fixture

	now := time.Now().UTC()
	_ = auditRepo.Append(context.Background(), &domainaudit.Entry{
		ID:         "e1",
		At:         now,
		ActorID:    "mod-1",
		ActorName:  "mod@example.com",
		Action:     domainaudit.ActionProposalApprove,
		TargetType: "proposal",
		TargetID:   "prop-1",
		Summary:    "approved",
	})

	token := proposalHandlerToken(t, account.RoleIDModerator, "moderator-1")
	resp, body := proposalGet(t, fixture.app, "/api/v1/wiki/moderation/audit", token)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusOK, body)
	}

	var got auditHandlerEnvelope
	decodeJSON(t, body, &got)

	if !got.Ok {
		t.Fatalf("ok = false, error = %#v", got.Error)
	}

	if len(got.Data.Entries) != 1 {
		t.Fatalf("entries count = %d, want 1", len(got.Data.Entries))
	}

	if got.Data.Entries[0].Action != string(domainaudit.ActionProposalApprove) {
		t.Errorf("entry action = %q, want %q", got.Data.Entries[0].Action, domainaudit.ActionProposalApprove)
	}
}
