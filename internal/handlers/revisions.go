package handlers

import (
	"errors"
	"log/slog"
	"time"

	domainpage "github.com/InsideGallery/fandom/internal/domain/page"
	"github.com/InsideGallery/fandom/pkg/markdown"
	"github.com/gofiber/fiber/v3"

	webserver "github.com/InsideGallery/core/server/webserver"
)

// RevisionSummaryResponse is a lightweight list item — excludes markdown and rendered_html.
type RevisionSummaryResponse struct {
	ID           string    `json:"id"`
	BaseRevision string    `json:"base_revision,omitempty"`
	Slug         string    `json:"slug"`
	Title        string    `json:"title"`
	PublishedBy  string    `json:"published_by"`
	PublishedAt  time.Time `json:"published_at"`
}

type RevisionListResponse struct {
	Revisions  []RevisionSummaryResponse `json:"revisions"`
	NextCursor string                    `json:"next_cursor,omitempty"`
}

// RevisionReadResponse is the full revision including content fields.
type RevisionReadResponse struct {
	ID           string             `json:"id"`
	PageID       string             `json:"page_id"`
	BaseRevision string             `json:"base_revision,omitempty"`
	Slug         string             `json:"slug"`
	Title        string             `json:"title"`
	Markdown     string             `json:"markdown"`
	RenderedHTML string             `json:"rendered_html"`
	Links        []markdown.Link    `json:"links"`
	Headings     []markdown.Heading `json:"headings"`
	Infobox      markdown.Infobox   `json:"infobox"`
	PublishedBy  string             `json:"published_by"`
	PublishedAt  time.Time          `json:"published_at"`
}

// ListRevisions godoc
//
//	@Summary		List revision history for a page
//	@Description	Return a cursor-paginated list of revision summaries for a page identified by slug. No authentication required.
//	@Tags			Wiki Public
//	@Produce		json
//	@Param			lang	path		string	true	"Content language (en, uk, ru)"
//	@Param			slug	path		string	true	"Page slug"
//	@Param			limit	query		int		false	"Page size, maximum 100"
//	@Param			cursor	query		string	false	"Continuation cursor from the previous page"
//	@Success		200		{object}	webserver.Response{data=RevisionListResponse}	"Revision list"
//	@Failure		400		{object}	webserver.Response								"Invalid slug or pagination"
//	@Failure		404		{object}	webserver.Response								"Page not found"
//	@Failure		500		{object}	webserver.Response								"Internal error"
//	@Router			/api/v1/wiki/{lang}/pages/{slug}/revisions [get]
func (h *Handler) ListRevisions(c fiber.Ctx) error {
	if h == nil || h.pageService == nil {
		err := errors.New("page service is required")
		slog.Error("list revisions route not configured", "err", err)

		return pageError(c, fiber.StatusInternalServerError, errors.New("failed to list revisions"))
	}

	page, err := h.pageService.GetLangPageBySlug(c.Context(), c.Params("lang"), c.Params("slug"))
	if err != nil {
		return handlePageServiceError(c, err, "list revisions: resolve slug failed", "failed to list revisions")
	}

	cursor, requestedLimit, err := parsePageCursor(c)
	if err != nil {
		return pageError(c, fiber.StatusBadRequest, err)
	}

	result, err := h.pageService.ListRevisions(c.Context(), page.ID, cursor)
	if err != nil {
		return handlePageServiceError(c, err, "list revisions failed", "failed to list revisions")
	}

	return c.JSON(revisionListEnvelope(revisionListResponse(result), requestedLimit))
}

// GetRevision godoc
//
//	@Summary		Read a single revision by ID
//	@Description	Return the full content of one wiki revision, including markdown and rendered HTML. No authentication required.
//	@Description	Revisions are immutable after publish; responses carry Cache-Control: public, max-age=86400 (Tier 1).
//	@Tags			Wiki Public
//	@Produce		json
//	@Param			id	path		string	true	"Revision ID"
//	@Success		200	{object}	webserver.Response{data=RevisionReadResponse}	"Revision"
//	@Failure		400	{object}	webserver.Response								"Invalid ID"
//	@Failure		404	{object}	webserver.Response								"Revision not found"
//	@Failure		500	{object}	webserver.Response								"Internal error"
//	@Router			/api/v1/wiki/revisions/{id} [get]
func (h *Handler) GetRevision(c fiber.Ctx) error {
	if h == nil || h.pageService == nil {
		err := errors.New("page service is required")
		slog.Error("get revision route not configured", "err", err)

		return pageError(c, fiber.StatusInternalServerError, errors.New("failed to get revision"))
	}

	revision, err := h.pageService.GetRevision(c.Context(), c.Params("id"))
	if err != nil {
		return handlePageServiceError(c, err, "get revision failed", "failed to get revision")
	}

	// Revisions are immutable after publish — long-lived public cache is safe (Tier 1).
	c.Set(fiber.HeaderCacheControl, "public, max-age=86400")

	return c.JSON(webserver.GetSuccessResponse(revisionReadResponse(revision)))
}

func revisionListEnvelope(data RevisionListResponse, requestedLimit int) *webserver.Response {
	return webserver.GetSuccessResponseList(data, len(data.Revisions), 1, requestedLimit)
}

func revisionListResponse(result domainpage.RevisionListResult) RevisionListResponse {
	summaries := make([]RevisionSummaryResponse, 0, len(result.Revisions))
	for _, rev := range result.Revisions {
		summaries = append(summaries, revisionSummaryResponse(rev))
	}

	return RevisionListResponse{
		Revisions:  summaries,
		NextCursor: result.NextCursor,
	}
}

func revisionSummaryResponse(rev *domainpage.PageRevision) RevisionSummaryResponse {
	if rev == nil {
		return RevisionSummaryResponse{}
	}

	return RevisionSummaryResponse{
		ID:           rev.ID,
		BaseRevision: rev.BaseRevision,
		Slug:         rev.Slug,
		Title:        rev.Title,
		PublishedBy:  rev.PublishedBy,
		PublishedAt:  rev.PublishedAt,
	}
}

func revisionReadResponse(rev *domainpage.PageRevision) RevisionReadResponse {
	if rev == nil {
		return RevisionReadResponse{
			Links:    []markdown.Link{},
			Headings: []markdown.Heading{},
			Infobox:  markdown.Infobox{Items: []markdown.InfoboxItem{}},
		}
	}

	return RevisionReadResponse{
		ID:           rev.ID,
		PageID:       rev.PageID,
		BaseRevision: rev.BaseRevision,
		Slug:         rev.Slug,
		Title:        rev.Title,
		Markdown:     rev.Markdown,
		RenderedHTML: rev.RenderedHTML,
		Links:        linksResponse(rev.Links),
		Headings:     headingsResponse(rev.Headings),
		Infobox:      infoboxResponse(rev.Infobox),
		PublishedBy:  rev.PublishedBy,
		PublishedAt:  rev.PublishedAt,
	}
}
