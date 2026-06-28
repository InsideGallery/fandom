package proposal

import (
	"context"
	"errors"
	"testing"

	domainpage "github.com/InsideGallery/fandom/internal/domain/page"
)

type fakeProposalRepository struct {
	created   *Proposal
	proposals []*Proposal
	decideID  string
	decision  Decision
	decideErr error
}

type fakeProposalPagePublisher struct {
	stubPage       *domainpage.Page
	pageByID       *domainpage.Page
	published      *domainpage.PublishRevisionInput
	publishErr     error
	ensureStubErr  error
	getPageByIDErr error
}

func (r *fakeProposalRepository) Create(_ context.Context, proposal *Proposal) error {
	r.created = proposal
	r.proposals = append(r.proposals, proposal)

	return nil
}

func (r *fakeProposalRepository) ListPending(_ context.Context, cursor Cursor) ([]*Proposal, error) {
	proposals := make([]*Proposal, 0, len(r.proposals))
	for _, proposal := range r.proposals {
		if proposal.Status != StatusPending {
			continue
		}

		if cursor.LastID == "" || proposal.ID > cursor.LastID {
			proposals = append(proposals, proposal)
		}
	}

	if len(proposals) > cursor.Limit {
		return proposals[:cursor.Limit], nil
	}

	return proposals, nil
}

func (r *fakeProposalRepository) GetByID(_ context.Context, id string) (*Proposal, error) {
	for _, proposal := range r.proposals {
		if proposal.ID == id {
			return proposal, nil
		}
	}

	return nil, ErrProposalNotFound
}

func (p *fakeProposalPagePublisher) EnsureStubBySlug(
	_ context.Context,
	input domainpage.CreateStubInput,
) (*domainpage.Page, error) {
	if p.ensureStubErr != nil {
		return nil, p.ensureStubErr
	}

	if p.stubPage != nil {
		return p.stubPage, nil
	}

	return &domainpage.Page{
		ID:    "page-1",
		Slug:  input.Slug,
		Title: input.Title,
	}, nil
}

func (p *fakeProposalPagePublisher) GetPageByID(_ context.Context, _ string) (*domainpage.Page, error) {
	if p.getPageByIDErr != nil {
		return nil, p.getPageByIDErr
	}

	if p.pageByID != nil {
		return p.pageByID, nil
	}

	return nil, domainpage.ErrPageNotFound
}

func (p *fakeProposalPagePublisher) PublishRevision(
	_ context.Context,
	input domainpage.PublishRevisionInput,
) (*domainpage.PageRevision, error) {
	if p.publishErr != nil {
		return nil, p.publishErr
	}

	published := input
	p.published = &published

	return &domainpage.PageRevision{
		ID:           "revision-2",
		PageID:       input.PageID,
		BaseRevision: input.BaseRevision,
		Slug:         input.Slug,
		Title:        input.Title,
		Markdown:     input.Markdown,
		RenderedHTML: "<p>stored</p>",
		PublishedBy:  input.PublishedBy,
	}, nil
}

func (r *fakeProposalRepository) Decide(_ context.Context, id string, decision Decision) (*Proposal, error) {
	if r.decideErr != nil {
		return nil, r.decideErr
	}

	r.decideID = id
	r.decision = decision

	for _, proposal := range r.proposals {
		if proposal.ID != id {
			continue
		}

		proposal.Status = decision.Status
		proposal.ModeratorID = decision.ModeratorID
		proposal.DecidedAt = &decision.DecidedAt
		proposal.UpdatedAt = decision.DecidedAt

		return proposal, nil
	}

	return nil, ErrProposalNotFound
}

func TestCreateNewProposalNormalizesForPendingQueue(t *testing.T) {
	t.Parallel()

	repo := &fakeProposalRepository{}
	service := NewService(repo)

	created, err := service.Create(context.Background(), CreateInput{
		Kind:             KindNew,
		Slug:             " Аккардион.md ",
		Title:            " Аккардион ",
		ProposedMarkdown: "\n# Аккардион\n",
		AuthorID:         " author-1 ",
		Summary:          " first page ",
	})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	if created.ID == "" {
		t.Fatal("expected generated proposal id")
	}

	if repo.created != created {
		t.Fatal("expected repository to receive returned proposal")
	}

	if created.Kind != KindNew {
		t.Fatalf("Kind = %q, want %q", created.Kind, KindNew)
	}

	if created.Status != StatusPending {
		t.Fatalf("Status = %q, want %q", created.Status, StatusPending)
	}

	if created.AuthorID != "author-1" {
		t.Fatalf("AuthorID = %q, want trimmed author", created.AuthorID)
	}

	if created.Slug != "Аккардион" {
		t.Fatalf("Slug = %q, want native-title slug", created.Slug)
	}

	if created.Title != "Аккардион" {
		t.Fatalf("Title = %q, want trimmed title", created.Title)
	}

	if created.ProposedMarkdown != "\n# Аккардион\n" {
		t.Fatal("expected proposed markdown to be stored unchanged")
	}

	if created.Summary != "first page" {
		t.Fatalf("Summary = %q, want trimmed summary", created.Summary)
	}

	if created.ModeratorID != "" || created.DecidedAt != nil {
		t.Fatalf("moderation fields = %q/%v, want empty pending proposal", created.ModeratorID, created.DecidedAt)
	}

	if created.CreatedAt.IsZero() || created.UpdatedAt.IsZero() {
		t.Fatal("expected created and updated timestamps")
	}
}

func TestCreateEditProposalAllowsStubBaseRevision(t *testing.T) {
	t.Parallel()

	repo := &fakeProposalRepository{}
	service := NewService(repo)

	created, err := service.Create(context.Background(), CreateInput{
		Kind:             KindEdit,
		PageID:           " page-1 ",
		BaseRevision:     "",
		ProposedMarkdown: "stub content",
		AuthorID:         "author-1",
		// Title/Language are denormalized from the target page by the handler (here passed
		// directly) so the moderation queue can show the title + filter by language.
		Title:    "Аккардион",
		Language: "ru",
		Slug:     "ignored",
	})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	if created.PageID != "page-1" {
		t.Fatalf("PageID = %q, want trimmed page id", created.PageID)
	}

	if created.BaseRevision != "" {
		t.Fatalf("BaseRevision = %q, want empty stub base revision", created.BaseRevision)
	}

	if created.Slug != "" {
		t.Fatalf("Slug = %q, want slug cleared for edit", created.Slug)
	}

	if created.Title != "Аккардион" || created.Language != "ru" {
		t.Fatalf("Title/Language = %q/%q, want page title+language kept for edit", created.Title, created.Language)
	}
}

func TestCreateProposalRejectsInvalidInput(t *testing.T) {
	t.Parallel()

	service := NewService(&fakeProposalRepository{})

	tests := []struct {
		name  string
		input CreateInput
	}{
		{
			name: "invalid kind",
			input: CreateInput{
				Kind:             Kind("delete"),
				ProposedMarkdown: "content",
				AuthorID:         "author-1",
			},
		},
		{
			name: "new page missing title",
			input: CreateInput{
				Kind:             KindNew,
				ProposedMarkdown: "content",
				AuthorID:         "author-1",
			},
		},
		{
			name: "edit missing page id",
			input: CreateInput{
				Kind:             KindEdit,
				ProposedMarkdown: "content",
				AuthorID:         "author-1",
			},
		},
		{
			name: "empty markdown",
			input: CreateInput{
				Kind:             KindNew,
				Title:            "Аккардион",
				ProposedMarkdown: " \n ",
				AuthorID:         "author-1",
			},
		},
		{
			name: "missing author",
			input: CreateInput{
				Kind:             KindNew,
				Title:            "Аккардион",
				ProposedMarkdown: "content",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := service.Create(context.Background(), tt.input)
			if !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("Create() error = %v, want %v", err, ErrInvalidInput)
			}
		})
	}
}

func TestListPendingNormalizesCursorAndReturnsNextCursor(t *testing.T) {
	t.Parallel()

	repo := &fakeProposalRepository{
		proposals: []*Proposal{
			{ID: "proposal-1", Status: StatusPending},
			{ID: "proposal-2", Status: StatusPending},
			{ID: "proposal-3", Status: StatusPending},
		},
	}
	service := NewService(repo)

	result, err := service.ListPending(context.Background(), Cursor{LastID: " proposal-1 ", Limit: 2})
	if err != nil {
		t.Fatalf("ListPending() error = %v", err)
	}

	if len(result.Proposals) != 2 {
		t.Fatalf("len(Proposals) = %d, want 2", len(result.Proposals))
	}

	if result.Proposals[0].ID != "proposal-2" || result.Proposals[1].ID != "proposal-3" {
		t.Fatalf("Proposals = %#v, want proposals after cursor", result.Proposals)
	}

	if result.NextCursor != "proposal-3" {
		t.Fatalf("NextCursor = %q, want proposal-3", result.NextCursor)
	}
}

func TestDecideProposalSendsApprovedTransition(t *testing.T) {
	t.Parallel()

	repo := &fakeProposalRepository{
		proposals: []*Proposal{
			{ID: "proposal-1", Status: StatusPending},
		},
	}
	service := NewService(repo)

	decided, err := service.Decide(context.Background(), DecideInput{
		ID:          " proposal-1 ",
		Status:      StatusApproved,
		ModeratorID: " moderator-1 ",
	})
	if err != nil {
		t.Fatalf("Decide() error = %v", err)
	}

	if repo.decideID != "proposal-1" {
		t.Fatalf("decideID = %q, want trimmed id", repo.decideID)
	}

	if repo.decision.Status != StatusApproved {
		t.Fatalf("decision status = %q, want approved", repo.decision.Status)
	}

	if repo.decision.ModeratorID != "moderator-1" {
		t.Fatalf("decision moderator = %q, want trimmed moderator", repo.decision.ModeratorID)
	}

	if repo.decision.DecidedAt.IsZero() {
		t.Fatal("expected decision timestamp")
	}

	if decided.Status != StatusApproved || decided.DecidedAt == nil {
		t.Fatalf("decided proposal = %#v, want approved with decided_at", decided)
	}
}

func TestDecideProposalRejectsPendingStatus(t *testing.T) {
	t.Parallel()

	service := NewService(&fakeProposalRepository{})

	_, err := service.Decide(context.Background(), DecideInput{
		ID:          "proposal-1",
		Status:      StatusPending,
		ModeratorID: "moderator-1",
	})
	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("Decide() error = %v, want %v", err, ErrInvalidInput)
	}
}

func TestDecideProposalPropagatesConflict(t *testing.T) {
	t.Parallel()

	repo := &fakeProposalRepository{decideErr: ErrProposalDecisionConflict}
	service := NewService(repo)

	_, err := service.Decide(context.Background(), DecideInput{
		ID:          "proposal-1",
		Status:      StatusRejected,
		ModeratorID: "moderator-1",
	})
	if !errors.Is(err, ErrProposalDecisionConflict) {
		t.Fatalf("Decide() error = %v, want %v", err, ErrProposalDecisionConflict)
	}
}

func TestApproveNewProposalPublishesStubRevisionThenMarksApproved(t *testing.T) {
	t.Parallel()

	repo := &fakeProposalRepository{
		proposals: []*Proposal{
			{
				ID:               "proposal-1",
				Kind:             KindNew,
				ProposedMarkdown: "# Аккардион\n\n<script>alert(1)</script>",
				Status:           StatusPending,
				AuthorID:         "author-1",
				Title:            "Аккардион",
				Slug:             "Аккардион",
			},
		},
	}
	pages := &fakeProposalPagePublisher{
		stubPage: &domainpage.Page{
			ID:    "page-1",
			Slug:  "Аккардион",
			Title: "Аккардион",
		},
	}
	service := NewService(repo, pages)

	result, err := service.Approve(context.Background(), ApproveInput{
		ID:          " proposal-1 ",
		ModeratorID: " moderator-1 ",
	})
	if err != nil {
		t.Fatalf("Approve() error = %v", err)
	}

	if pages.published == nil {
		t.Fatal("expected proposed content to be published as a page revision")
	}

	if pages.published.PageID != "page-1" || pages.published.BaseRevision != "" {
		t.Fatalf("publish input page/base = %q/%q, want stub first revision", pages.published.PageID, pages.published.BaseRevision)
	}

	if pages.published.Markdown != "# Аккардион\n\n<script>alert(1)</script>" {
		t.Fatalf("published markdown = %q, want proposed markdown", pages.published.Markdown)
	}

	if pages.published.PublishedBy != "moderator-1" {
		t.Fatalf("published_by = %q, want moderator-1", pages.published.PublishedBy)
	}

	if repo.decision.Status != StatusApproved {
		t.Fatalf("decision status = %q, want approved", repo.decision.Status)
	}

	if result.Proposal.Status != StatusApproved || result.Revision.ID != "revision-2" {
		t.Fatalf("result = %#v, want approved proposal and revision", result)
	}
}

func TestApproveEditProposalRejectsStaleBaseRevision(t *testing.T) {
	t.Parallel()

	repo := &fakeProposalRepository{
		proposals: []*Proposal{
			{
				ID:               "proposal-1",
				Kind:             KindEdit,
				PageID:           "page-1",
				BaseRevision:     "revision-1",
				ProposedMarkdown: "updated content",
				Status:           StatusPending,
				AuthorID:         "author-1",
			},
		},
	}
	pages := &fakeProposalPagePublisher{
		pageByID: &domainpage.Page{
			ID:              "page-1",
			Slug:            "Аккардион",
			Title:           "Аккардион",
			CurrentRevision: "revision-2",
		},
	}
	service := NewService(repo, pages)

	_, err := service.Approve(context.Background(), ApproveInput{
		ID:          "proposal-1",
		ModeratorID: "moderator-1",
	})
	if !errors.Is(err, domainpage.ErrRevisionConflict) {
		t.Fatalf("Approve() error = %v, want %v", err, domainpage.ErrRevisionConflict)
	}

	if pages.published != nil {
		t.Fatal("stale proposal must not publish a revision")
	}

	if repo.decision.Status != "" {
		t.Fatalf("decision status = %q, want no proposal decision on publish conflict", repo.decision.Status)
	}
}
