package handlers

import (
	"encoding/json"
	"errors"
	"log/slog"
	"strconv"
	"strings"
	"time"

	domainpage "github.com/InsideGallery/fandom/internal/domain/page"
	domainproposal "github.com/InsideGallery/fandom/internal/domain/proposal"
	"github.com/InsideGallery/fandom/pkg/middlewares"
	"github.com/gofiber/fiber/v3"

	webserver "github.com/InsideGallery/core/server/webserver"
)

type CreateProposalRequest struct {
	Kind             domainproposal.Kind `json:"kind"`
	PageID           string              `json:"page_id,omitempty"`
	BaseRevision     string              `json:"base_revision,omitempty"`
	ProposedMarkdown string              `json:"proposed_markdown"`
	Summary          string              `json:"summary,omitempty"`
	Title            string              `json:"title,omitempty"`
	Slug             string              `json:"slug,omitempty"`
	Language         string              `json:"language,omitempty"`
	TranslationGroup string              `json:"translation_group,omitempty"`
	Categories       []string            `json:"categories,omitempty"`
}

type ProposalResponse struct {
	ID               string                `json:"id"`
	Kind             domainproposal.Kind   `json:"kind"`
	PageID           string                `json:"page_id,omitempty"`
	BaseRevision     string                `json:"base_revision,omitempty"`
	ProposedMarkdown string                `json:"proposed_markdown"`
	Status           domainproposal.Status `json:"status"`
	AuthorID         string                `json:"author_id"`
	ModeratorID      string                `json:"moderator_id,omitempty"`
	DecidedAt        *time.Time            `json:"decided_at,omitempty"`
	Summary          string                `json:"summary,omitempty"`
	Title            string                `json:"title,omitempty"`
	Slug             string                `json:"slug,omitempty"`
	Language         string                `json:"language,omitempty"`
	TranslationGroup string                `json:"translation_group,omitempty"`
	Categories       []string              `json:"categories,omitempty"`
	CreatedAt        time.Time             `json:"created_at"`
	UpdatedAt        time.Time             `json:"updated_at"`
}

type ProposalListResponse struct {
	Proposals  []ProposalResponse `json:"proposals"`
	NextCursor string             `json:"next_cursor,omitempty"`
}

type RevisionPublishResponse struct {
	ID           string       `json:"id"`
	PageID       string       `json:"page_id"`
	BaseRevision string       `json:"base_revision,omitempty"`
	Slug         string       `json:"slug"`
	Title        string       `json:"title"`
	Markdown     string       `json:"markdown"`
	RenderedHTML string       `json:"rendered_html"`
	MediaURLs    []string     `json:"media_urls"`
	Links        []LinkDTO    `json:"links"`
	Headings     []HeadingDTO `json:"headings"`
	Infobox      InfoboxDTO   `json:"infobox"`
	PublishedBy  string       `json:"published_by"`
	PublishedAt  time.Time    `json:"published_at"`
}

type ProposalApprovalResponse struct {
	Proposal ProposalResponse        `json:"proposal"`
	Page     PageSummaryResponse     `json:"page"`
	Revision RevisionPublishResponse `json:"revision"`
}

// CreateProposal godoc
//
//	@Summary		Submit wiki proposal
//	@Description	Create a pending new-page or edit proposal from untrusted markdown. Requires contributor scope and is IP rate-limited.
//	@Tags			Wiki Proposals
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			request	body		CreateProposalRequest							true	"Proposal content"
//	@Success		201		{object}	webserver.Response{data=ProposalResponse}	"Created proposal"
//	@Failure		400		{object}	webserver.Response							"Invalid input"
//	@Failure		401		{object}	webserver.Response							"Unauthorized"
//	@Failure		403		{object}	webserver.Response							"Forbidden"
//	@Failure		409		{object}	webserver.Response							"Proposal already exists"
//	@Failure		429		{object}	webserver.Response							"Too many requests"
//	@Failure		500		{object}	webserver.Response							"Internal error"
//	@Router			/api/v1/wiki/proposals [post]
func (h *Handler) CreateProposal(c fiber.Ctx) error {
	if h == nil || h.proposalService == nil {
		err := errors.New("proposal service is required")
		slog.Error("proposal create route not configured", "err", err)

		return pageError(c, fiber.StatusInternalServerError, errors.New("failed to create proposal"))
	}

	authorID, err := requiredAccountID(c)
	if err != nil {
		return pageError(c, fiber.StatusUnauthorized, err)
	}

	var req CreateProposalRequest
	if err = json.Unmarshal(c.Body(), &req); err != nil {
		return pageError(c, fiber.StatusBadRequest, err)
	}

	// Denormalize the target page's title + language onto edit proposals so the
	// moderation queue can display the title and filter by content language.
	title, language := req.Title, req.Language
	if req.Kind == domainproposal.KindEdit && h.pageService != nil {
		if pageID := strings.TrimSpace(req.PageID); pageID != "" {
			if page, perr := h.pageService.GetPageByID(c.Context(), pageID); perr == nil {
				title = page.Title
				language = page.Language
			}
		}
	}

	created, err := h.proposalService.Create(c.Context(), domainproposal.CreateInput{
		Kind:             req.Kind,
		PageID:           req.PageID,
		BaseRevision:     req.BaseRevision,
		ProposedMarkdown: req.ProposedMarkdown,
		AuthorID:         authorID,
		Summary:          req.Summary,
		Title:            title,
		Slug:             req.Slug,
		Language:         language,
		TranslationGroup: req.TranslationGroup,
		Categories:       req.Categories,
	})
	if err != nil {
		return handleProposalServiceError(c, err, "create proposal failed", "failed to create proposal")
	}

	return c.Status(fiber.StatusCreated).JSON(webserver.GetSuccessResponse(proposalResponse(created)))
}

func parseProposalCursor(c fiber.Ctx) (domainproposal.Cursor, int, error) {
	limit, err := parseProposalLimit(c.Query("limit"))
	if err != nil {
		return domainproposal.Cursor{}, 0, err
	}

	lastID := strings.TrimSpace(c.Query("cursor"))
	if lastID == "" {
		lastID = strings.TrimSpace(c.Query("last_id"))
	}

	return domainproposal.Cursor{
		LastID:   lastID,
		Limit:    limit,
		Language: strings.TrimSpace(c.Query("lang")),
	}, limit, nil
}

func parseProposalLimit(raw string) (int, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return domainproposal.DefaultListLimit, nil
	}

	limit, err := strconv.Atoi(value)
	if err != nil {
		return 0, errors.New("limit must be an integer")
	}

	if limit < 1 {
		return 0, errors.New("limit must be greater than zero")
	}

	if limit > domainproposal.MaxListLimit {
		return domainproposal.MaxListLimit, nil
	}

	return limit, nil
}

func proposalListEnvelope(data ProposalListResponse, requestedLimit int) *webserver.Response {
	return webserver.GetSuccessResponseList(data, len(data.Proposals), 1, requestedLimit)
}

func proposalListResponse(result domainproposal.ListResult) ProposalListResponse {
	proposals := make([]ProposalResponse, 0, len(result.Proposals))
	for _, proposal := range result.Proposals {
		proposals = append(proposals, proposalResponse(proposal))
	}

	return ProposalListResponse{
		Proposals:  proposals,
		NextCursor: result.NextCursor,
	}
}

func proposalResponse(proposal *domainproposal.Proposal) ProposalResponse {
	if proposal == nil {
		return ProposalResponse{}
	}

	return ProposalResponse{
		ID:               proposal.ID,
		Kind:             proposal.Kind,
		PageID:           proposal.PageID,
		BaseRevision:     proposal.BaseRevision,
		ProposedMarkdown: proposal.ProposedMarkdown,
		Status:           proposal.Status,
		AuthorID:         proposal.AuthorID,
		ModeratorID:      proposal.ModeratorID,
		DecidedAt:        proposal.DecidedAt,
		Summary:          proposal.Summary,
		Title:            proposal.Title,
		Slug:             proposal.Slug,
		Language:         proposal.Language,
		TranslationGroup: proposal.TranslationGroup,
		Categories:       proposal.Categories,
		CreatedAt:        proposal.CreatedAt,
		UpdatedAt:        proposal.UpdatedAt,
	}
}

func proposalApprovalResponse(result domainproposal.ApproveResult) ProposalApprovalResponse {
	return ProposalApprovalResponse{
		Proposal: proposalResponse(result.Proposal),
		Page:     pageSummaryResponse(result.Page),
		Revision: revisionPublishResponse(result.Revision),
	}
}

func revisionPublishResponse(revision *domainpage.PageRevision) RevisionPublishResponse {
	if revision == nil {
		return RevisionPublishResponse{
			MediaURLs: []string{},
			Links:     []LinkDTO{},
			Headings:  []HeadingDTO{},
			Infobox:   InfoboxDTO{Items: []InfoboxItemDTO{}},
		}
	}

	return RevisionPublishResponse{
		ID:           revision.ID,
		PageID:       revision.PageID,
		BaseRevision: revision.BaseRevision,
		Slug:         revision.Slug,
		Title:        revision.Title,
		Markdown:     revision.Markdown,
		RenderedHTML: revision.RenderedHTML,
		MediaURLs:    mediaURLsResponse(revision.MediaURLs),
		Links:        linksResponse(revision.Links),
		Headings:     headingsResponse(revision.Headings),
		Infobox:      infoboxResponse(revision.Infobox),
		PublishedBy:  revision.PublishedBy,
		PublishedAt:  revision.PublishedAt,
	}
}

func requiredAccountID(c fiber.Ctx) (string, error) {
	accountID := strings.TrimSpace(middlewares.GetScopeAccountID(c))
	if accountID == "" {
		return "", errors.New("authenticated account is required")
	}

	return accountID, nil
}

func handleProposalServiceError(c fiber.Ctx, err error, logMessage, publicMessage string) error {
	switch {
	case errors.Is(err, domainproposal.ErrInvalidInput),
		errors.Is(err, domainpage.ErrInvalidInput):
		return pageError(c, fiber.StatusBadRequest, err)
	case errors.Is(err, domainproposal.ErrProposalNotFound),
		errors.Is(err, domainpage.ErrPageNotFound),
		errors.Is(err, domainpage.ErrRevisionNotFound):
		return pageError(c, fiber.StatusNotFound, err)
	case errors.Is(err, domainproposal.ErrProposalAlreadyExists),
		errors.Is(err, domainproposal.ErrProposalDecisionConflict),
		errors.Is(err, domainpage.ErrPageAlreadyExists),
		errors.Is(err, domainpage.ErrRevisionConflict):
		return pageError(c, fiber.StatusConflict, err)
	default:
		slog.Error(logMessage, "err", err)

		return pageError(c, fiber.StatusInternalServerError, errors.New(publicMessage))
	}
}
