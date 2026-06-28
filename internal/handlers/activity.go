package handlers

import (
	"errors"
	"log/slog"
	"strings"
	"time"

	domainpage "github.com/InsideGallery/fandom/internal/domain/page"
	"github.com/gofiber/fiber/v3"

	webserver "github.com/InsideGallery/core/server/webserver"
)

const recentChangesMaxItems = 50

// RecentChangeItem is a single entry in the recent-changes feed.
type RecentChangeItem struct {
	PageID      string     `json:"page_id"`
	RevisionID  string     `json:"revision_id"`
	Slug        string     `json:"slug"`
	Title       string     `json:"title"`
	Language    string     `json:"language"`
	PublishedAt time.Time  `json:"published_at"`
	PublishedBy string     `json:"published_by"`
	Author      *AuthorDTO `json:"author,omitempty"`
}

// RecentChangesResponse is the envelope payload for GET /recent-changes.
type RecentChangesResponse struct {
	Changes    []RecentChangeItem `json:"changes"`
	NextBefore string             `json:"next_before,omitempty"`
}

// GetRecentChanges godoc
//
//	@Summary		Recent published revisions
//	@Description	Return published page_revisions reverse-chronologically (published_at desc).
//	@Description	Paginate via ?before=<published_at ISO-8601> cursor from next_before. No authentication required.
//	@Tags			Wiki Public
//	@Produce		json
//	@Param			limit	query		int		false	"Page size, maximum 50"
//	@Param			before	query		string	false	"Cursor: published_at of last seen item (ISO-8601)"
//	@Success		200		{object}	webserver.Response{data=RecentChangesResponse}	"Recent changes"
//	@Failure		400		{object}	webserver.Response								"Invalid parameters"
//	@Failure		500		{object}	webserver.Response								"Internal error"
//	@Router			/api/v1/wiki/recent-changes [get]
func (h *Handler) GetRecentChanges(c fiber.Ctx) error {
	if h == nil || h.pageService == nil {
		err := errors.New("page service is required")
		slog.Error("recent changes route not configured", "err", err)

		return pageError(c, fiber.StatusInternalServerError, errors.New("failed to list recent changes"))
	}

	limit, err := parsePageLimit(c.Query("limit"))
	if err != nil {
		return pageError(c, fiber.StatusBadRequest, err)
	}

	if limit > recentChangesMaxItems {
		limit = recentChangesMaxItems
	}

	var before time.Time

	if rawBefore := strings.TrimSpace(c.Query("before")); rawBefore != "" {
		parsed, parseErr := time.Parse(time.RFC3339Nano, rawBefore)
		if parseErr != nil {
			parsed, parseErr = time.Parse(time.RFC3339, rawBefore)
		}

		if parseErr != nil {
			return pageError(c, fiber.StatusBadRequest, errors.New("before must be an ISO-8601 timestamp"))
		}

		before = parsed.UTC()
	}

	result, err := h.pageService.RecentRevisions(c.Context(), domainpage.RecentCursor{
		Before:   before,
		Limit:    limit,
		Language: strings.TrimSpace(c.Query("lang")),
	})
	if err != nil {
		slog.Error("recent changes failed", "err", err)

		return pageError(c, fiber.StatusInternalServerError, errors.New("failed to list recent changes"))
	}

	ids := distinctPublishedByIDs(result.Revisions)
	authors := h.batchResolveAuthors(c.Context(), ids)

	changes := make([]RecentChangeItem, 0, len(result.Revisions))
	for _, rev := range result.Revisions {
		if rev == nil {
			continue
		}

		changes = append(changes, RecentChangeItem{
			PageID:      rev.PageID,
			RevisionID:  rev.ID,
			Slug:        rev.Slug,
			Title:       rev.Title,
			Language:    rev.Language,
			PublishedAt: rev.PublishedAt,
			PublishedBy: rev.PublishedBy,
			Author:      authorFromMap(authors, rev.PublishedBy),
		})
	}

	data := RecentChangesResponse{Changes: changes, NextBefore: result.NextBefore}

	return c.JSON(webserver.GetSuccessResponseList(data, len(changes), 1, limit))
}
