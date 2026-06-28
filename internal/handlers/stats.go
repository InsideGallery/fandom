package handlers

import (
	"errors"
	"log/slog"

	"github.com/gofiber/fiber/v3"

	webserver "github.com/InsideGallery/core/server/webserver"
)

// SiteStatsResponse is the payload for GET /api/v1/wiki/stats.
type SiteStatsResponse struct {
	PublishedPages int64            `json:"published_pages"`
	StubPages      int64            `json:"stub_pages"`
	TotalRevisions int64            `json:"total_revisions"`
	Images         int64            `json:"images"`
	Categories     int64            `json:"categories"`
	AccountsByRole map[string]int64 `json:"accounts_by_role"`
}

// GetStats godoc
//
//	@Summary		Site statistics
//	@Description	Returns aggregate read-only counts: published pages, stubs, revisions, images, categories,
//	@Description	and accounts grouped by role. No authentication required.
//	@Tags			Wiki Public
//	@Produce		json
//	@Success		200	{object}	webserver.Response{data=SiteStatsResponse}	"Site statistics"
//	@Failure		500	{object}	webserver.Response								"Internal error"
//	@Router			/api/v1/wiki/stats [get]
func (h *Handler) GetStats(c fiber.Ctx) error {
	if h == nil || h.pageService == nil {
		err := errors.New("page service is required")
		slog.Error("stats route not configured", "err", err)

		return pageError(c, fiber.StatusInternalServerError, errors.New("failed to load statistics"))
	}

	pageStats, err := h.pageService.Stats(c.Context())
	if err != nil {
		slog.Error("stats: page stats failed", "err", err)

		return pageError(c, fiber.StatusInternalServerError, errors.New("failed to load statistics"))
	}

	accountsByRole, err := h.accountService.CountByRole(c.Context())
	if err != nil {
		slog.Error("stats: account stats failed", "err", err)

		return pageError(c, fiber.StatusInternalServerError, errors.New("failed to load statistics"))
	}

	if accountsByRole == nil {
		accountsByRole = map[string]int64{}
	}

	resp := SiteStatsResponse{
		PublishedPages: pageStats.PublishedPages,
		StubPages:      pageStats.StubPages,
		TotalRevisions: pageStats.TotalRevisions,
		Images:         pageStats.Images,
		Categories:     pageStats.Categories,
		AccountsByRole: accountsByRole,
	}

	return c.JSON(webserver.GetSuccessResponse(resp))
}
