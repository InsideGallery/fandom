package handlers

import (
	"github.com/gofiber/fiber/v3"

	webserver "github.com/InsideGallery/core/server/webserver"
)

// SiteInfoResponse is the public site metadata returned by GET /api/v1/wiki/site.
type SiteInfoResponse struct {
	MainPageSlug string `json:"main_page_slug"`
	SiteTitle    string `json:"site_title"`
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
	return c.JSON(webserver.GetSuccessResponse(SiteInfoResponse{
		MainPageSlug: h.mainPageSlug,
		SiteTitle:    h.siteTitle,
	}))
}
