package handlers

import (
	"errors"
	"log/slog"

	domaingraph "github.com/InsideGallery/fandom/internal/domain/graph"
	domainpage "github.com/InsideGallery/fandom/internal/domain/page"
	"github.com/gofiber/fiber/v3"

	webserver "github.com/InsideGallery/core/server/webserver"
)

type (
	WikiGraphResponse = domaingraph.Graph
	PageGraphResponse = domaingraph.Neighborhood
)

// GetWikiGraph godoc
//
//	@Summary		Read public wiki link graph
//	@Description	Return the full wiki link graph with nodes, edges, adjacency, backlinks, and inbound/outbound counts.
//	@Description	The optional ?lang= query parameter filters nodes to one content language; omit for all languages.
//	@Description	Each node carries an optional `categories` array (the page's categories) for colour-coding the graph by category.
//	@Tags			Wiki Public
//	@Produce		json
//	@Param			lang	query		string	false	"Content language filter (en, uk, ru)"
//	@Success		200		{object}	webserver.Response{data=WikiGraphResponse}	"Wiki graph"
//	@Failure		500		{object}	webserver.Response							"Internal error"
//	@Router			/api/v1/wiki/graph [get]
func (h *Handler) GetWikiGraph(c fiber.Ctx) error {
	graph, err := h.graphService.Full(c.Context(), c.Query("lang"))
	if err != nil {
		return handleGraphServiceError(c, err, "read wiki graph failed", "failed to read wiki graph")
	}

	return c.JSON(webserver.GetSuccessResponse(graph))
}

// GetPageGraph godoc
//
//	@Summary		Read public wiki page graph neighborhood
//	@Description	Return a page's one-hop graph neighborhood plus direct backlinks.
//	@Tags			Wiki Public
//	@Produce		json
//	@Param			slug	path		string	true	"Page slug"
//	@Success		200		{object}	webserver.Response{data=PageGraphResponse}	"Page graph"
//	@Failure		400		{object}	webserver.Response								"Invalid slug"
//	@Failure		404		{object}	webserver.Response								"Page not found"
//	@Failure		500		{object}	webserver.Response								"Internal error"
//	@Router			/api/v1/wiki/pages/{slug}/graph [get]
func (h *Handler) GetPageGraph(c fiber.Ctx) error {
	graph, err := h.graphService.Neighborhood(c.Context(), c.Params("slug"))
	if err != nil {
		return handleGraphServiceError(c, err, "read page graph failed", "failed to read page graph")
	}

	return c.JSON(webserver.GetSuccessResponse(graph))
}

func handleGraphServiceError(c fiber.Ctx, err error, logMessage, publicMessage string) error {
	switch {
	case errors.Is(err, domainpage.ErrInvalidInput):
		return pageError(c, fiber.StatusBadRequest, err)
	case errors.Is(err, domainpage.ErrPageNotFound):
		return pageError(c, fiber.StatusNotFound, err)
	default:
		slog.Error(logMessage, "err", err)

		return pageError(c, fiber.StatusInternalServerError, errors.New(publicMessage))
	}
}
