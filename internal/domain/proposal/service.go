package proposal

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	domainpage "github.com/InsideGallery/fandom/internal/domain/page"
	"github.com/InsideGallery/fandom/pkg/validate"
)

const (
	DefaultListLimit = 25
	MaxListLimit     = 100
)

type Service struct {
	proposals ProposalRepository
	pages     PagePublisher
}

type CreateInput struct {
	Kind             Kind
	PageID           string
	BaseRevision     string
	ProposedMarkdown string
	AuthorID         string
	Summary          string
	Title            string
	Slug             string
	Language         string
	TranslationGroup string
	Categories       []string
}

type ListResult struct {
	Proposals  []*Proposal
	NextCursor string
}

type ApproveInput struct {
	ID          string
	ModeratorID string
}

type ApproveResult struct {
	Proposal *Proposal
	Page     *domainpage.Page
	Revision *domainpage.PageRevision
}

type DecideInput struct {
	ID          string
	Status      Status
	ModeratorID string
}

type PagePublisher interface {
	EnsureStubBySlug(ctx context.Context, input domainpage.CreateStubInput) (*domainpage.Page, error)
	GetPageByID(ctx context.Context, id string) (*domainpage.Page, error)
	PublishRevision(ctx context.Context, input domainpage.PublishRevisionInput) (*domainpage.PageRevision, error)
}

func NewService(proposals ProposalRepository, pagePublisher ...PagePublisher) *Service {
	var pages PagePublisher
	if len(pagePublisher) > 0 {
		pages = pagePublisher[0]
	}

	return &Service{proposals: proposals, pages: pages}
}

func (s *Service) Create(ctx context.Context, input CreateInput) (*Proposal, error) {
	if s == nil || s.proposals == nil {
		return nil, fmt.Errorf("%w: proposal repository is required", ErrInvalidInput)
	}

	id, err := generateID()
	if err != nil {
		return nil, fmt.Errorf("generate proposal id: %w", err)
	}

	now := time.Now().UTC()
	proposal := &Proposal{
		ID:               id,
		Kind:             input.Kind,
		PageID:           input.PageID,
		BaseRevision:     input.BaseRevision,
		ProposedMarkdown: input.ProposedMarkdown,
		Status:           StatusPending,
		AuthorID:         input.AuthorID,
		Summary:          input.Summary,
		Title:            input.Title,
		Slug:             input.Slug,
		Language:         input.Language,
		TranslationGroup: input.TranslationGroup,
		Categories:       input.Categories,
		CreatedAt:        now,
		UpdatedAt:        now,
	}

	if err = proposal.NormalizeForCreate(); err != nil {
		return nil, err
	}

	if err = s.proposals.Create(ctx, proposal); err != nil {
		return nil, err
	}

	return proposal, nil
}

func (s *Service) ListPending(ctx context.Context, cursor Cursor) (ListResult, error) {
	if s == nil || s.proposals == nil {
		return ListResult{}, fmt.Errorf("%w: proposal repository is required", ErrInvalidInput)
	}

	normalizedCursor, err := normalizeCursor(cursor)
	if err != nil {
		return ListResult{}, err
	}

	proposals, err := s.proposals.ListPending(ctx, normalizedCursor)
	if err != nil {
		return ListResult{}, err
	}

	return ListResult{
		Proposals:  proposals,
		NextCursor: nextCursorFromProposals(proposals, normalizedCursor.Limit),
	}, nil
}

func (s *Service) GetByID(ctx context.Context, id string) (*Proposal, error) {
	if s == nil || s.proposals == nil {
		return nil, fmt.Errorf("%w: proposal repository is required", ErrInvalidInput)
	}

	proposalID, err := normalizeProposalID(id)
	if err != nil {
		return nil, err
	}

	return s.proposals.GetByID(ctx, proposalID)
}

func (s *Service) Approve(ctx context.Context, input ApproveInput) (ApproveResult, error) {
	if s == nil || s.proposals == nil {
		return ApproveResult{}, fmt.Errorf("%w: proposal repository is required", ErrInvalidInput)
	}

	if s.pages == nil {
		return ApproveResult{}, fmt.Errorf("%w: page service is required", ErrInvalidInput)
	}

	proposalID, err := normalizeProposalID(input.ID)
	if err != nil {
		return ApproveResult{}, err
	}

	decision := Decision{
		Status:      StatusApproved,
		ModeratorID: input.ModeratorID,
		DecidedAt:   time.Now().UTC(),
	}
	if err = decision.Normalize(); err != nil {
		return ApproveResult{}, err
	}

	proposal, err := s.proposals.GetByID(ctx, proposalID)
	if err != nil {
		return ApproveResult{}, err
	}

	if !proposal.IsPending() {
		return ApproveResult{}, ErrProposalDecisionConflict
	}

	publishInput, page, err := s.publishInputForProposal(ctx, proposal, decision.ModeratorID)
	if err != nil {
		return ApproveResult{}, err
	}

	revision, err := s.pages.PublishRevision(ctx, publishInput)
	if err != nil {
		return ApproveResult{}, err
	}

	page.CurrentRevision = revision.ID
	page.Slug = revision.Slug
	page.Title = revision.Title
	page.UpdatedAt = revision.PublishedAt

	decided, err := s.proposals.Decide(ctx, proposalID, decision)
	if err != nil {
		return ApproveResult{}, err
	}

	return ApproveResult{
		Proposal: decided,
		Page:     page,
		Revision: revision,
	}, nil
}

func (s *Service) Decide(ctx context.Context, input DecideInput) (*Proposal, error) {
	if s == nil || s.proposals == nil {
		return nil, fmt.Errorf("%w: proposal repository is required", ErrInvalidInput)
	}

	proposalID, err := normalizeProposalID(input.ID)
	if err != nil {
		return nil, err
	}

	decision := Decision{
		Status:      input.Status,
		ModeratorID: input.ModeratorID,
		DecidedAt:   time.Now().UTC(),
	}
	if err = decision.Normalize(); err != nil {
		return nil, err
	}

	return s.proposals.Decide(ctx, proposalID, decision)
}

func (s *Service) publishInputForProposal(
	ctx context.Context,
	proposal *Proposal,
	moderatorID string,
) (domainpage.PublishRevisionInput, *domainpage.Page, error) {
	if proposal == nil {
		return domainpage.PublishRevisionInput{}, nil, ErrProposalNotFound
	}

	switch proposal.Kind {
	case KindNew:
		page, err := s.pages.EnsureStubBySlug(ctx, domainpage.CreateStubInput{
			Slug:             proposal.Slug,
			Title:            proposal.Title,
			Language:         proposal.Language,
			TranslationGroup: proposal.TranslationGroup,
		})
		if err != nil {
			return domainpage.PublishRevisionInput{}, nil, err
		}

		return domainpage.PublishRevisionInput{
			PageID:      page.ID,
			Slug:        proposal.Slug,
			Title:       proposal.Title,
			Markdown:    proposal.ProposedMarkdown,
			PublishedBy: moderatorID,
			Categories:  proposal.Categories,
		}, page, nil

	case KindEdit:
		page, err := s.pages.GetPageByID(ctx, proposal.PageID)
		if err != nil {
			return domainpage.PublishRevisionInput{}, nil, err
		}

		baseRevision := strings.TrimSpace(proposal.BaseRevision)
		if strings.TrimSpace(page.CurrentRevision) != baseRevision {
			return domainpage.PublishRevisionInput{}, nil, domainpage.ErrRevisionConflict
		}

		return domainpage.PublishRevisionInput{
			PageID:       page.ID,
			BaseRevision: baseRevision,
			Slug:         page.Slug,
			Title:        page.Title,
			Markdown:     proposal.ProposedMarkdown,
			PublishedBy:  moderatorID,
			Categories:   proposal.Categories,
		}, page, nil

	default:
		return domainpage.PublishRevisionInput{}, nil, fmt.Errorf("%w: kind must be new or edit", ErrInvalidInput)
	}
}

func normalizeCursor(cursor Cursor) (Cursor, error) {
	limit := cursor.Limit
	if limit <= 0 {
		limit = DefaultListLimit
	}

	if limit > MaxListLimit {
		limit = MaxListLimit
	}

	lastID := strings.TrimSpace(cursor.LastID)
	if lastID != "" {
		if err := validate.MongoID(lastID); err != nil {
			return Cursor{}, fmt.Errorf("%w: last_id: %w", ErrInvalidInput, err)
		}
	}

	return Cursor{
		LastID: lastID,
		Limit:  limit,
	}, nil
}

func normalizeProposalID(id string) (string, error) {
	proposalID := strings.TrimSpace(id)
	if err := validate.MongoID(proposalID); err != nil {
		return "", fmt.Errorf("%w: proposal id: %w", ErrInvalidInput, err)
	}

	return proposalID, nil
}

func nextCursorFromProposals(proposals []*Proposal, limit int) string {
	if limit <= 0 || len(proposals) < limit {
		return ""
	}

	last := proposals[len(proposals)-1]
	if last == nil {
		return ""
	}

	return last.ID
}

func generateID() (string, error) {
	buffer := make([]byte, 12)
	if _, err := rand.Read(buffer); err != nil {
		return "", err
	}

	return hex.EncodeToString(buffer), nil
}
