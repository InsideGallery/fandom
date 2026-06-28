package handlers

import (
	"errors"
	"log/slog"
	"strconv"
	"strings"
	"time"

	domainaudit "github.com/InsideGallery/fandom/internal/domain/audit"
	"github.com/gofiber/fiber/v3"

	webserver "github.com/InsideGallery/core/server/webserver"
)

// AuditEntryResponse is the audit log entry returned to the client.
type AuditEntryResponse struct {
	ID         string    `json:"id"`
	At         time.Time `json:"at"`
	ActorID    string    `json:"actor_id"`
	ActorName  string    `json:"actor_name"`
	Action     string    `json:"action"`
	TargetType string    `json:"target_type"`
	TargetID   string    `json:"target_id"`
	Summary    string    `json:"summary,omitempty"`
}

// AuditLogResponse is the paginated audit log list.
type AuditLogResponse struct {
	Entries    []AuditEntryResponse `json:"entries"`
	NextBefore string               `json:"next_before,omitempty"`
}

// GetAuditLog godoc
//
//	@Summary		List audit log entries
//	@Description	Return moderator/admin actions in reverse-chronological order. Cursor-paginated. Requires moderator scope.
//	@Tags			Wiki Moderation
//	@Produce		json
//	@Security		BearerAuth
//	@Param			limit	query		int		false	"Page size, maximum 100"
//	@Param			before	query		string	false	"RFC3339 timestamp; return entries older than this"
//	@Success		200		{object}	webserver.Response{data=AuditLogResponse}	"Audit log entries"
//	@Failure		400		{object}	webserver.Response							"Invalid pagination"
//	@Failure		401		{object}	webserver.Response							"Unauthorized"
//	@Failure		403		{object}	webserver.Response							"Forbidden"
//	@Failure		500		{object}	webserver.Response							"Internal error"
//	@Router			/api/v1/wiki/moderation/audit [get]
func (h *Handler) GetAuditLog(c fiber.Ctx) error {
	if h == nil || h.auditService == nil {
		err := errors.New("audit service is required")
		slog.Error("audit log route not configured", "err", err)

		return pageError(c, fiber.StatusInternalServerError, errors.New("failed to load audit log"))
	}

	limit := domainaudit.DefaultListLimit

	if raw := strings.TrimSpace(c.Query("limit")); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 1 {
			return pageError(c, fiber.StatusBadRequest, errors.New("limit must be a positive integer"))
		}

		limit = parsed
	}

	var before time.Time

	if raw := strings.TrimSpace(c.Query("before")); raw != "" {
		parsed, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			return pageError(c, fiber.StatusBadRequest, errors.New("before must be a valid RFC3339 timestamp"))
		}

		before = parsed.UTC()
	}

	result, err := h.auditService.List(c.Context(), domainaudit.Cursor{
		Before: before,
		Limit:  limit,
	})
	if err != nil {
		slog.Error("list audit log failed", "err", err)

		return pageError(c, fiber.StatusInternalServerError, errors.New("failed to load audit log"))
	}

	resp := AuditLogResponse{
		Entries: auditEntryResponses(result.Entries),
	}

	if !result.NextBefore.IsZero() {
		resp.NextBefore = result.NextBefore.UTC().Format(time.RFC3339Nano)
	}

	return c.JSON(webserver.GetSuccessResponse(resp))
}

func auditEntryResponses(entries []*domainaudit.Entry) []AuditEntryResponse {
	if len(entries) == 0 {
		return []AuditEntryResponse{}
	}

	out := make([]AuditEntryResponse, 0, len(entries))
	for _, e := range entries {
		if e == nil {
			continue
		}

		out = append(out, AuditEntryResponse{
			ID:         e.ID,
			At:         e.At,
			ActorID:    e.ActorID,
			ActorName:  e.ActorName,
			Action:     string(e.Action),
			TargetType: e.TargetType,
			TargetID:   e.TargetID,
			Summary:    e.Summary,
		})
	}

	return out
}
