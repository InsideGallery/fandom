package handlers

import (
	"errors"
	"log/slog"
	"net/url"
	"strings"

	"github.com/gofiber/fiber/v3"

	webserver "github.com/InsideGallery/core/server/webserver"
)

// CategoryCountResponse is one entry in the category index.
type CategoryCountResponse struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// CategoryListResponse is the envelope data for GET /categories.
type CategoryListResponse struct {
	Categories []CategoryCountResponse `json:"categories"`
}

// ListCategories godoc
//
//	@Summary		List all categories
//	@Description	Return all category names and their page counts, sorted alphabetically (ru collation).
//	@Tags			Wiki Public
//	@Produce		json
//	@Param			lang	path		string	true	"Content language (en, uk, ru)"
//	@Success		200		{object}	webserver.Response{data=CategoryListResponse}	"Category list"
//	@Failure		500		{object}	webserver.Response								"Internal error"
//	@Router			/api/v1/wiki/{lang}/categories [get]
func (h *Handler) ListCategories(c fiber.Ctx) error {
	counts, err := h.pageService.ListCategories(c.Context(), c.Params("lang"))
	if err != nil {
		slog.Error("list categories failed", "err", err)

		return pageError(c, fiber.StatusInternalServerError, errors.New("failed to list categories"))
	}

	resp := make([]CategoryCountResponse, 0, len(counts))
	for _, cat := range counts {
		resp = append(resp, CategoryCountResponse{Name: cat.Name, Count: cat.Count})
	}

	return c.JSON(webserver.GetSuccessResponse(CategoryListResponse{Categories: resp}))
}

// ListPagesByCategory godoc
//
//	@Summary		List pages in a category
//	@Description	Return paginated wiki pages tagged with the given category.
//	@Tags			Wiki Public
//	@Produce		json
//	@Param			lang	path		string	true	"Content language (en, uk, ru)"
//	@Param			name	path		string	true	"Category name"
//	@Param			limit	query		int		false	"Page size, maximum 100"
//	@Param			cursor	query		string	false	"Continuation cursor"
//	@Success		200		{object}	webserver.Response{data=PageListResponse}	"Pages in category"
//	@Failure		400		{object}	webserver.Response							"Invalid request"
//	@Failure		500		{object}	webserver.Response							"Internal error"
//	@Router			/api/v1/wiki/{lang}/categories/{name} [get]
func (h *Handler) ListPagesByCategory(c fiber.Ctx) error {
	rawName := c.Params("name")
	if decoded, err := url.PathUnescape(rawName); err == nil {
		rawName = decoded
	}

	name := strings.TrimSpace(rawName)
	if name == "" {
		return pageError(c, fiber.StatusBadRequest, errors.New("category name is required"))
	}

	cursor, requestedLimit, err := parsePageCursor(c)
	if err != nil {
		return pageError(c, fiber.StatusBadRequest, err)
	}

	result, err := h.pageService.ListByCategory(c.Context(), name, cursor)
	if err != nil {
		return handlePageServiceError(c, err, "list pages by category failed", "failed to list pages by category")
	}

	return c.JSON(pageListEnvelope(pageListResponse(result), requestedLimit))
}
