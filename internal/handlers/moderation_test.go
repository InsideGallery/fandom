package handlers

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/InsideGallery/fandom/internal/domain/account"
	domainpage "github.com/InsideGallery/fandom/internal/domain/page"
	domainproposal "github.com/InsideGallery/fandom/internal/domain/proposal"

	webserver "github.com/InsideGallery/core/server/webserver"
)

type proposalListTestEnvelope struct {
	Data       ProposalListResponse     `json:"data"`
	Error      *webserver.ErrorResponse `json:"error,omitempty"`
	Pagination *webserver.Pagination    `json:"pagination,omitempty"`
	Ok         bool                     `json:"ok"`
}

type proposalApprovalEnvelope struct {
	Data  ProposalApprovalResponse `json:"data"`
	Error *webserver.ErrorResponse `json:"error,omitempty"`
	Ok    bool                     `json:"ok"`
}

func TestListPendingProposalsEndpointAllowsModeratorGET(t *testing.T) {
	t.Parallel()

	fixture := newProposalHandlerFixture(t)
	fixture.proposals.proposals = []*domainproposal.Proposal{
		moderationTestProposal("proposal-1"),
		moderationTestProposal("proposal-2"),
	}
	token := proposalHandlerToken(t, account.RoleIDModerator, "moderator-1")

	resp, body := proposalGet(t, fixture.app, "/api/v1/wiki/moderation/proposals?limit=1", token)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusOK, body)
	}

	var got proposalListTestEnvelope
	decodeJSON(t, body, &got)

	if !got.Ok {
		t.Fatalf("ok = false, error = %#v", got.Error)
	}

	if got.Pagination == nil || got.Pagination.PerPage != 1 {
		t.Fatalf("pagination = %#v, want per_page 1", got.Pagination)
	}

	if len(got.Data.Proposals) != 1 || got.Data.Proposals[0].ID != "proposal-1" {
		t.Fatalf("proposals = %#v, want first pending proposal", got.Data.Proposals)
	}

	if got.Data.NextCursor != "proposal-1" {
		t.Fatalf("next_cursor = %q, want proposal-1", got.Data.NextCursor)
	}
}

func TestApproveProposalPublishesSanitizedRevision(t *testing.T) {
	t.Parallel()

	fixture := newProposalHandlerFixture(t)
	stub := &domainpage.Page{
		ID:        "page-1",
		Slug:      "akkardion",
		Title:     "Аккардион",
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
	}
	fixture.pages.byID[stub.ID] = stub
	fixture.pages.bySlug[stub.Slug] = stub
	fixture.proposals.proposals = []*domainproposal.Proposal{
		{
			ID:               "proposal-1",
			Kind:             domainproposal.KindNew,
			ProposedMarkdown: "# Аккардион\n\n<script>alert(1)</script>\n\n[[Виренор]]",
			Status:           domainproposal.StatusPending,
			AuthorID:         "author-1",
			Title:            "Аккардион",
			Slug:             "akkardion",
			CreatedAt:        time.Now().UTC(),
			UpdatedAt:        time.Now().UTC(),
		},
	}
	token := proposalHandlerToken(t, account.RoleIDModerator, "moderator-1")

	resp, body := proposalPostJSON(t, fixture.app, "/api/v1/wiki/moderation/proposals/proposal-1/approve", token, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusOK, body)
	}

	var got proposalApprovalEnvelope
	decodeJSON(t, body, &got)

	if got.Data.Proposal.Status != domainproposal.StatusApproved {
		t.Fatalf("proposal status = %q, want approved", got.Data.Proposal.Status)
	}

	if got.Data.Revision.Markdown != "# Аккардион\n\n<script>alert(1)</script>\n\n[[Виренор]]" {
		t.Fatalf("revision markdown = %q, want raw proposed markdown", got.Data.Revision.Markdown)
	}

	if strings.Contains(got.Data.Revision.RenderedHTML, "<script>") {
		t.Fatalf("rendered_html contains unsanitized script: %s", got.Data.Revision.RenderedHTML)
	}

	if fixture.revisions.published == nil || fixture.revisions.published.RenderedHTML == "" {
		t.Fatalf("published revision = %#v, want stored rendered HTML", fixture.revisions.published)
	}

	if fixture.revisions.expectedCurrent != "" {
		t.Fatalf("expected current revision = %q, want empty stub base", fixture.revisions.expectedCurrent)
	}

	if stub.CurrentRevision != got.Data.Revision.ID {
		t.Fatalf("page current_revision = %q, want published revision id %q", stub.CurrentRevision, got.Data.Revision.ID)
	}
}

func TestApproveProposalReturnsConflictForStaleBase(t *testing.T) {
	t.Parallel()

	fixture := newProposalHandlerFixture(t)
	page := &domainpage.Page{
		ID:              "page-1",
		Slug:            "Аккардион",
		Title:           "Аккардион",
		CurrentRevision: "revision-2",
	}
	fixture.pages.byID[page.ID] = page
	fixture.pages.bySlug[page.Slug] = page
	fixture.proposals.proposals = []*domainproposal.Proposal{
		{
			ID:               "proposal-1",
			Kind:             domainproposal.KindEdit,
			PageID:           "page-1",
			BaseRevision:     "revision-1",
			ProposedMarkdown: "updated content",
			Status:           domainproposal.StatusPending,
			AuthorID:         "author-1",
		},
	}
	token := proposalHandlerToken(t, account.RoleIDModerator, "moderator-1")

	resp, body := proposalPostJSON(t, fixture.app, "/api/v1/wiki/moderation/proposals/proposal-1/approve", token, nil)
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusConflict, body)
	}

	if fixture.revisions.published != nil {
		t.Fatal("stale proposal must not publish a revision")
	}

	if fixture.proposals.proposals[0].Status != domainproposal.StatusPending {
		t.Fatalf("proposal status = %q, want pending after conflict", fixture.proposals.proposals[0].Status)
	}
}

func TestRejectProposalMarksPendingProposalRejected(t *testing.T) {
	t.Parallel()

	fixture := newProposalHandlerFixture(t)
	fixture.proposals.proposals = []*domainproposal.Proposal{
		moderationTestProposal("proposal-1"),
	}
	token := proposalHandlerToken(t, account.RoleIDModerator, "moderator-1")

	resp, body := proposalPostJSON(t, fixture.app, "/api/v1/wiki/moderation/proposals/proposal-1/reject", token, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusOK, body)
	}

	var got proposalEnvelope
	decodeJSON(t, body, &got)

	if got.Data.Status != domainproposal.StatusRejected {
		t.Fatalf("status = %q, want rejected", got.Data.Status)
	}

	if got.Data.ModeratorID != "moderator-1" {
		t.Fatalf("moderator_id = %q, want moderator-1", got.Data.ModeratorID)
	}
}

func moderationTestProposal(id string) *domainproposal.Proposal {
	now := time.Now().UTC()

	return &domainproposal.Proposal{
		ID:               id,
		Kind:             domainproposal.KindNew,
		ProposedMarkdown: "# Аккардион",
		Status:           domainproposal.StatusPending,
		AuthorID:         "author-1",
		Title:            "Аккардион",
		Slug:             "Аккардион",
		CreatedAt:        now,
		UpdatedAt:        now,
	}
}
