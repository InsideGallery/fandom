package handlers

import (
	"log/slog"

	"github.com/gofiber/fiber/v3"

	webserver "github.com/InsideGallery/core/server/webserver"
)

// SiteInfoResponse is the public site metadata returned by GET /api/v1/wiki/site.
type SiteInfoResponse struct {
	MainPageSlug string `json:"main_page_slug"`
	// MainPages maps a content language to that language's main page slug, derived
	// from the main page translation group. Lets the SPA resolve the home page per
	// language (e.g. /en/ → the English main page) instead of a single global slug.
	MainPages map[string]string `json:"main_pages,omitempty"`
	SiteTitle string            `json:"site_title"`
}

// GetSiteInfo godoc
//
//	@Summary		Public wiki site metadata
//	@Description	Returns the configured main page slug and site title. No authentication required.
//	@Tags			Wiki Public
//	@Produce		json
//	@Success		200	{object}	webserver.Response{data=SiteInfoResponse}	"Site info"
//	@Router			/api/v1/wiki/site [get]
func (h *Handler) GetSiteInfo(c fiber.Ctx) error {
	mainPages := map[string]string{}

	if h.pageService != nil && h.mainPageTransKey != "" {
		translations, err := h.pageService.GetTranslations(c.Context(), h.mainPageTransKey)
		if err != nil {
			slog.Warn("get site info: resolve main page translations failed", "err", err)
		} else {
			for _, tr := range translations {
				mainPages[tr.Language] = tr.Slug
			}
		}
	}

	return c.JSON(webserver.GetSuccessResponse(SiteInfoResponse{
		MainPageSlug: h.mainPageSlug,
		MainPages:    mainPages,
		SiteTitle:    h.siteTitle,
	}))
}
