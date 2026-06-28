package handlers

import (
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"time"

	domainpage "github.com/InsideGallery/fandom/internal/domain/page"
	domainwatch "github.com/InsideGallery/fandom/internal/domain/watch"
	"github.com/InsideGallery/fandom/pkg/middlewares"
	"github.com/gofiber/fiber/v3"

	webserver "github.com/InsideGallery/core/server/webserver"
)

// FollowPageRequest is the body for POST /api/v1/wiki/watches.
type FollowPageRequest struct {
	PageID string `json:"page_id"`
}

// WatchedPageResponse is a single entry in the watched-pages list.
type WatchedPageResponse struct {
	PageID    string    `json:"page_id"`
	Slug      string    `json:"slug,omitempty"`
	Title     string    `json:"title,omitempty"`
	Language  string    `json:"language,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

// WatchedPagesListResponse is returned by GET /api/v1/wiki/watches.
type WatchedPagesListResponse struct {
	Watches []WatchedPageResponse `json:"watches"`
}

// FollowPage godoc
//
//	@Summary		Follow a wiki page
//	@Description	Add the authenticated account's watchlist entry for the given page. Idempotent.
//	@Tags			Wiki Watches
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			request	body		FollowPageRequest								true	"Page to follow"
//	@Success		200		{object}	webserver.Response{data=WatchedPageResponse}	"Followed"
//	@Failure		400		{object}	webserver.Response								"Invalid input"
//	@Failure		401		{object}	webserver.Response								"Unauthorized"
//	@Failure		403		{object}	webserver.Response								"Forbidden"
//	@Failure		500		{object}	webserver.Response								"Internal error"
//	@Router			/api/v1/wiki/watches [post]
func (h *Handler) FollowPage(c fiber.Ctx) error {
	if h == nil || h.watchService == nil {
		err := errors.New("watch service is required")
		slog.Error("follow page route not configured", "err", err)

		return pageError(c, fiber.StatusInternalServerError, errors.New("failed to follow page"))
	}

	accountID, err := requiredAccountID(c)
	if err != nil {
		return pageError(c, fiber.StatusUnauthorized, err)
	}

	var req FollowPageRequest
	if err = json.Unmarshal(c.Body(), &req); err != nil {
		return pageError(c, fiber.StatusBadRequest, err)
	}

	req.PageID = strings.TrimSpace(req.PageID)
	if req.PageID == "" {
		return pageError(c, fiber.StatusBadRequest, errors.New("page_id is required"))
	}

	if err = h.watchService.Follow(c.Context(), accountID, req.PageID); err != nil {
		if errors.Is(err, domainwatch.ErrInvalidInput) {
			return pageError(c, fiber.StatusBadRequest, err)
		}

		slog.Error("follow page failed", "err", err)

		return pageError(c, fiber.StatusInternalServerError, errors.New("failed to follow page"))
	}

	return c.JSON(webserver.GetSuccessResponse(WatchedPageResponse{
		PageID: req.PageID,
	}))
}

// UnfollowPage godoc
//
//	@Summary		Unfollow a wiki page
//	@Description	Remove the authenticated account's watchlist entry for the given page. No-op if not present.
//	@Tags			Wiki Watches
//	@Produce		json
//	@Security		BearerAuth
//	@Param			page_id	path		string				true	"Page ID to unfollow"
//	@Success		200		{object}	webserver.Response	"Unfollowed"
//	@Failure		401		{object}	webserver.Response	"Unauthorized"
//	@Failure		403		{object}	webserver.Response	"Forbidden"
//	@Failure		500		{object}	webserver.Response	"Internal error"
//	@Router			/api/v1/wiki/watches/{page_id} [delete]
func (h *Handler) UnfollowPage(c fiber.Ctx) error {
	if h == nil || h.watchService == nil {
		err := errors.New("watch service is required")
		slog.Error("unfollow page route not configured", "err", err)

		return pageError(c, fiber.StatusInternalServerError, errors.New("failed to unfollow page"))
	}

	accountID, err := requiredAccountID(c)
	if err != nil {
		return pageError(c, fiber.StatusUnauthorized, err)
	}

	pageID := strings.TrimSpace(c.Params("page_id"))
	if pageID == "" {
		return pageError(c, fiber.StatusBadRequest, errors.New("page_id is required"))
	}

	if err = h.watchService.Unfollow(c.Context(), accountID, pageID); err != nil {
		if errors.Is(err, domainwatch.ErrInvalidInput) {
			return pageError(c, fiber.StatusBadRequest, err)
		}

		slog.Error("unfollow page failed", "err", err)

		return pageError(c, fiber.StatusInternalServerError, errors.New("failed to unfollow page"))
	}

	return c.JSON(webserver.GetSuccessResponse(nil))
}

// ListWatches godoc
//
//	@Summary		List watched pages
//	@Description	Return the authenticated account's watched pages with title and slug enriched from the page store.
//	@Tags			Wiki Watches
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200		{object}	webserver.Response{data=WatchedPagesListResponse}	"Watched pages"
//	@Failure		401		{object}	webserver.Response									"Unauthorized"
//	@Failure		403		{object}	webserver.Response									"Forbidden"
//	@Failure		500		{object}	webserver.Response									"Internal error"
//	@Router			/api/v1/wiki/watches [get]
func (h *Handler) ListWatches(c fiber.Ctx) error {
	if h == nil || h.watchService == nil {
		err := errors.New("watch service is required")
		slog.Error("list watches route not configured", "err", err)

		return pageError(c, fiber.StatusInternalServerError, errors.New("failed to list watches"))
	}

	accountID := strings.TrimSpace(middlewares.GetScopeAccountID(c))
	if accountID == "" {
		return pageError(c, fiber.StatusUnauthorized, errors.New("authenticated account is required"))
	}

	watches, err := h.watchService.List(c.Context(), accountID, domainwatch.DefaultListLimit)
	if err != nil {
		slog.Error("list watches failed", "err", err)

		return pageError(c, fiber.StatusInternalServerError, errors.New("failed to list watches"))
	}

	resp := WatchedPagesListResponse{
		Watches: watchedPageResponses(c, h, watches),
	}

	return c.JSON(webserver.GetSuccessResponse(resp))
}

// watchedPageResponses enriches watch records with page metadata when pageService is available.
func watchedPageResponses(c fiber.Ctx, h *Handler, watches []*domainwatch.Watch) []WatchedPageResponse {
	out := make([]WatchedPageResponse, 0, len(watches))

	for _, w := range watches {
		if w == nil {
			continue
		}

		entry := WatchedPageResponse{
			PageID:    w.PageID,
			CreatedAt: w.CreatedAt,
		}

		if h.pageService != nil {
			page, lookupErr := h.pageService.GetPageByID(c.Context(), w.PageID)
			if lookupErr == nil && page != nil {
				entry.Slug = page.Slug
				entry.Title = page.Title
				entry.Language = page.Language
			} else if !errors.Is(lookupErr, domainpage.ErrPageNotFound) {
				slog.Warn("could not enrich watched page", "page_id", w.PageID, "err", lookupErr)
			}
		}

		out = append(out, entry)
	}

	return out
}
