package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/InsideGallery/fandom/internal/domain/account"
	domainpage "github.com/InsideGallery/fandom/internal/domain/page"
	domainproposal "github.com/InsideGallery/fandom/internal/domain/proposal"
	"github.com/InsideGallery/fandom/pkg/middlewares"
	"github.com/gofiber/fiber/v3"

	webserver "github.com/InsideGallery/core/server/webserver"
)

type proposalHandlerFixture struct {
	app       *fiber.App
	handler   *Handler
	pages     *handlerPageRepository
	revisions *handlerRevisionRepository
	proposals *handlerProposalRepository
	accounts  *authTestAccountRepository
}

type handlerProposalRepository struct {
	created   *domainproposal.Proposal
	proposals []*domainproposal.Proposal
	decideID  string
	decision  domainproposal.Decision
}

type handlerPageRepository struct {
	byID   map[string]*domainpage.Page
	bySlug map[string]*domainpage.Page
}

type handlerRevisionRepository struct {
	byID            map[string]*domainpage.PageRevision
	pages           *handlerPageRepository
	published       *domainpage.PageRevision
	expectedCurrent string
	publishErr      error
}

type proposalEnvelope struct {
	Data       ProposalResponse         `json:"data"`
	Error      *webserver.ErrorResponse `json:"error,omitempty"`
	Pagination *webserver.Pagination    `json:"pagination,omitempty"`
	Ok         bool                     `json:"ok"`
}

func newProposalHandlerFixture(t *testing.T) *proposalHandlerFixture {
	t.Helper()

	app := fiber.New()
	pages := newHandlerPageRepository()
	revisions := &handlerRevisionRepository{
		byID:  make(map[string]*domainpage.PageRevision),
		pages: pages,
	}
	proposals := &handlerProposalRepository{}
	accounts := newAuthTestAccountRepository()
	accountService := account.NewAccountService(
		accounts,
		account.WithRoleRepository(newAuthTestRoleRepository()),
	)
	pageService := domainpage.NewService(pages, revisions)
	proposalService := domainproposal.NewService(proposals, pageService)
	handler := New(app, accountService, authTestJWTSecret, pageService)
	handler.SetProposalService(proposalService)
	handler.SetPublicBaseURL("http://localhost:8080")

	if err := handler.InitRoutes(); err != nil {
		t.Fatalf("InitRoutes() error = %v", err)
	}

	return &proposalHandlerFixture{
		app:       app,
		handler:   handler,
		pages:     pages,
		revisions: revisions,
		proposals: proposals,
		accounts:  accounts,
	}
}

func newHandlerPageRepository() *handlerPageRepository {
	return &handlerPageRepository{
		byID:   make(map[string]*domainpage.Page),
		bySlug: make(map[string]*domainpage.Page),
	}
}

func (r *handlerProposalRepository) Create(_ context.Context, proposal *domainproposal.Proposal) error {
	r.created = proposal
	r.proposals = append(r.proposals, proposal)

	return nil
}

func (r *handlerProposalRepository) ListPending(
	_ context.Context,
	cursor domainproposal.Cursor,
) ([]*domainproposal.Proposal, error) {
	proposals := make([]*domainproposal.Proposal, 0, len(r.proposals))
	for _, proposal := range r.proposals {
		if proposal.Status != domainproposal.StatusPending {
			continue
		}

		if cursor.LastID == "" || proposal.ID > cursor.LastID {
			proposals = append(proposals, proposal)
		}
	}

	sort.Slice(proposals, func(i, j int) bool {
		return proposals[i].ID < proposals[j].ID
	})

	if len(proposals) > cursor.Limit {
		return proposals[:cursor.Limit], nil
	}

	return proposals, nil
}

func (r *handlerProposalRepository) GetByID(_ context.Context, id string) (*domainproposal.Proposal, error) {
	for _, proposal := range r.proposals {
		if proposal.ID == id {
			return proposal, nil
		}
	}

	return nil, domainproposal.ErrProposalNotFound
}

func (r *handlerProposalRepository) Decide(
	_ context.Context,
	id string,
	decision domainproposal.Decision,
) (*domainproposal.Proposal, error) {
	r.decideID = id
	r.decision = decision

	for _, proposal := range r.proposals {
		if proposal.ID != id {
			continue
		}

		if proposal.Status != domainproposal.StatusPending {
			return nil, domainproposal.ErrProposalDecisionConflict
		}

		proposal.Status = decision.Status
		proposal.ModeratorID = decision.ModeratorID
		proposal.DecidedAt = &decision.DecidedAt
		proposal.UpdatedAt = decision.DecidedAt

		return proposal, nil
	}

	return nil, domainproposal.ErrProposalNotFound
}

func (r *handlerPageRepository) Create(_ context.Context, page *domainpage.Page) error {
	if _, exists := r.bySlug[page.Slug]; exists {
		return domainpage.ErrPageAlreadyExists
	}

	r.byID[page.ID] = page
	r.bySlug[page.Slug] = page

	return nil
}

func (r *handlerPageRepository) GetByID(_ context.Context, id string) (*domainpage.Page, error) {
	page, ok := r.byID[id]
	if !ok {
		return nil, domainpage.ErrPageNotFound
	}

	return page, nil
}

func (r *handlerPageRepository) GetBySlug(_ context.Context, slug string) (*domainpage.Page, error) {
	page, ok := r.bySlug[slug]
	if !ok {
		return nil, domainpage.ErrPageNotFound
	}

	return page, nil
}

func (r *handlerPageRepository) GetBySlugOrAlias(_ context.Context, slug string) (*domainpage.Page, error) {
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

func (r *handlerPageRepository) GetByLangSlug(_ context.Context, _, slug string) (*domainpage.Page, error) {
	page, ok := r.bySlug[slug]
	if !ok {
		return nil, domainpage.ErrPageNotFound
	}

	return page, nil
}

func (r *handlerPageRepository) GetByLangSlugOrAlias(_ context.Context, _, slug string) (*domainpage.Page, error) {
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

func (r *handlerPageRepository) ListByTranslationGroup(_ context.Context, _ string) ([]*domainpage.Page, error) {
	return nil, nil
}

func (r *handlerPageRepository) List(_ context.Context, cursor domainpage.Cursor) ([]*domainpage.Page, error) {
	pages := make([]*domainpage.Page, 0, len(r.byID))
	for _, page := range r.byID {
		if cursor.LastID == "" || page.ID > cursor.LastID {
			pages = append(pages, page)
		}
	}

	sort.Slice(pages, func(i, j int) bool {
		return pages[i].ID < pages[j].ID
	})

	if len(pages) > cursor.Limit {
		return pages[:cursor.Limit], nil
	}

	return pages, nil
}

func (r *handlerPageRepository) Search(_ context.Context, _ string, cursor domainpage.Cursor) ([]*domainpage.Page, error) {
	return r.List(context.Background(), cursor)
}

func (r *handlerRevisionRepository) GetByID(_ context.Context, id string) (*domainpage.PageRevision, error) {
	revision, ok := r.byID[id]
	if !ok {
		return nil, domainpage.ErrRevisionNotFound
	}

	return revision, nil
}

func (r *handlerRevisionRepository) ListByPage(
	_ context.Context,
	pageID string,
	cursor domainpage.Cursor,
) ([]*domainpage.PageRevision, error) {
	revisions := make([]*domainpage.PageRevision, 0, len(r.byID))
	for _, revision := range r.byID {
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

func (r *handlerRevisionRepository) PublishRevision(
	_ context.Context,
	revision *domainpage.PageRevision,
	expectedCurrentRevision string,
) error {
	if r.publishErr != nil {
		return r.publishErr
	}

	page, ok := r.pages.byID[revision.PageID]
	if !ok {
		return domainpage.ErrPageNotFound
	}

	if strings.TrimSpace(page.CurrentRevision) != strings.TrimSpace(expectedCurrentRevision) {
		return domainpage.ErrRevisionConflict
	}

	r.published = revision
	r.expectedCurrent = expectedCurrentRevision
	r.byID[revision.ID] = revision

	delete(r.pages.bySlug, page.Slug)
	page.Slug = revision.Slug
	page.Title = revision.Title
	page.CurrentRevision = revision.ID
	page.UpdatedAt = revision.PublishedAt
	r.pages.bySlug[page.Slug] = page

	return nil
}

func TestCreateProposalEndpointUsesAuthenticatedAuthor(t *testing.T) {
	t.Parallel()

	fixture := newProposalHandlerFixture(t)
	token := proposalHandlerToken(t, account.RoleIDContributor, "author-1")

	resp, body := proposalPostJSON(t, fixture.app, "/api/v1/wiki/proposals", token, CreateProposalRequest{
		Kind:             domainproposal.KindNew,
		Title:            " Аккардион ",
		Slug:             " Аккардион.md ",
		ProposedMarkdown: "# Аккардион",
		Summary:          " first page ",
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusCreated, body)
	}

	var got proposalEnvelope
	decodeJSON(t, body, &got)

	if !got.Ok {
		t.Fatalf("ok = false, error = %#v", got.Error)
	}

	if got.Data.AuthorID != "author-1" {
		t.Fatalf("author_id = %q, want authenticated account", got.Data.AuthorID)
	}

	if got.Data.Status != domainproposal.StatusPending {
		t.Fatalf("status = %q, want pending", got.Data.Status)
	}

	if got.Data.Slug != "Аккардион" {
		t.Fatalf("slug = %q, want native-title slug", got.Data.Slug)
	}

	if fixture.proposals.created == nil || fixture.proposals.created.AuthorID != "author-1" {
		t.Fatalf("created proposal = %#v, want JWT author", fixture.proposals.created)
	}
}

func TestCreateProposalEndpointIsRateLimited(t *testing.T) {
	fixture := newProposalHandlerFixture(t)
	token := proposalHandlerToken(t, account.RoleIDContributor, "author-1")
	body := CreateProposalRequest{
		Kind:             domainproposal.KindNew,
		Title:            "Аккардион",
		ProposedMarkdown: "# Аккардион",
	}

	for i := 0; i < middlewares.ProposalIPMax; i++ {
		resp, responseBody := proposalPostJSON(t, fixture.app, "/api/v1/wiki/proposals", token, body)
		if resp.StatusCode == http.StatusTooManyRequests {
			t.Fatalf("request %d was rate limited too early; body = %s", i+1, responseBody)
		}
	}

	resp, responseBody := proposalPostJSON(t, fixture.app, "/api/v1/wiki/proposals", token, body)
	if resp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusTooManyRequests, responseBody)
	}
}

func proposalHandlerToken(t *testing.T, roleID, accountID string) string {
	t.Helper()

	for _, role := range account.PredefinedRoles() {
		if role.ID != roleID {
			continue
		}

		token, err := middlewares.IssueEmailJWT(
			authTestJWTSecret,
			middlewares.JWTIssuer,
			middlewares.JWTAudienceEmail,
			accountID,
			accountID+"@example.com",
			roleID,
			roleID,
			role.Scopes,
			role.Capabilities,
			time.Hour,
		)
		if err != nil {
			t.Fatalf("IssueEmailJWT() error = %v", err)
		}

		return token
	}

	t.Fatalf("role %q not found", roleID)

	return ""
}

func proposalPostJSON(
	t *testing.T,
	app *fiber.App,
	path string,
	token string,
	body interface{},
) (*http.Response, []byte) {
	t.Helper()

	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("json.Marshal() error = %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test(%s) error = %v", path, err)
	}

	return resp, readBody(t, resp)
}

func proposalGet(
	t *testing.T,
	app *fiber.App,
	path string,
	token string,
) (*http.Response, []byte) {
	t.Helper()

	req := httptest.NewRequest(http.MethodGet, path, nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}

	resp, err := app.Test(req)
	if err != nil {
		t.Fatalf("app.Test(%s) error = %v", path, err)
	}

	return resp, readBody(t, resp)
}
