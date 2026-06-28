package handlers

import (
	"errors"
	"log/slog"

	domaingraph "github.com/InsideGallery/fandom/internal/domain/graph"
	"github.com/gofiber/fiber/v3"

	webserver "github.com/InsideGallery/core/server/webserver"
)

// ReportResponse is the envelope for a link-graph report.
type ReportResponse struct {
	Kind  string             `json:"kind"`
	Nodes []domaingraph.Node `json:"nodes"`
	Total int                `json:"total"`
}

// GetReport godoc
//
//	@Summary		Read a link-graph report
//	@Description	Return one of three pre-computed link-graph reports:
//	@Description	  - wanted    – nodes with no published page (stub pages and synthetic missing-link nodes)
//	@Description	  - orphans   – published pages with zero inbound links
//	@Description	  - dead-ends – published pages with zero outbound links
//	@Description	Results are sorted by title (case-insensitive). The optional ?lang= query parameter
//	@Description	filters nodes to one content language; omit for all languages.
//	@Tags			Wiki Public
//	@Produce		json
//	@Param			kind	path		string	true	"Report kind: wanted | orphans | dead-ends"
//	@Param			lang	query		string	false	"Content language filter (en, uk, ru)"
//	@Success		200		{object}	webserver.Response{data=ReportResponse}	"Report"
//	@Failure		404		{object}	webserver.Response						"Unknown report kind"
//	@Failure		500		{object}	webserver.Response						"Internal error"
//	@Router			/api/v1/wiki/reports/{kind} [get]
func (h *Handler) GetReport(c fiber.Ctx) error {
	kind := c.Params("kind")
	lang := c.Query("lang")

	var (
		nodes []domaingraph.Node
		err   error
	)

	switch kind {
	case "wanted":
		nodes, err = h.graphService.Wanted(c.Context(), lang)
	case "orphans":
		nodes, err = h.graphService.Orphans(c.Context(), lang)
	case "dead-ends":
		nodes, err = h.graphService.DeadEnds(c.Context(), lang)
	default:
		return pageError(c, fiber.StatusNotFound, errors.New("unknown report kind: "+kind))
	}

	if err != nil {
		slog.Error("read report failed", "kind", kind, "err", err)

		return pageError(c, fiber.StatusInternalServerError, errors.New("failed to read report"))
	}

	if nodes == nil {
		nodes = []domaingraph.Node{}
	}

	return c.JSON(webserver.GetSuccessResponse(ReportResponse{
		Kind:  kind,
		Nodes: nodes,
		Total: len(nodes),
	}))
}
