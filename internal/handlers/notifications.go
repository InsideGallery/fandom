package handlers

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	domainnotification "github.com/InsideGallery/fandom/internal/domain/notification"
	domainproposal "github.com/InsideGallery/fandom/internal/domain/proposal"
	"github.com/InsideGallery/fandom/pkg/middlewares"
	"github.com/gofiber/fiber/v3"

	webserver "github.com/InsideGallery/core/server/webserver"
)

// NotificationResponse is a single notification entry returned to the client.
type NotificationResponse struct {
	ID         string `json:"id"`
	Kind       string `json:"kind"`
	TargetType string `json:"target_type"`
	TargetID   string `json:"target_id"`
	Summary    string `json:"summary"`
	Read       bool   `json:"read"`
	CreatedAt  string `json:"created_at"`
}

// NotificationListResponse is returned by GET /api/v1/wiki/notifications.
type NotificationListResponse struct {
	Notifications []NotificationResponse `json:"notifications"`
	UnreadCount   int                    `json:"unread_count"`
}

// GetNotifications godoc
//
//	@Summary		List caller's notifications
//	@Description	Return the authenticated account's notifications, unread first. Requires contributor scope.
//	@Tags			Wiki Notifications
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	webserver.Response{data=NotificationListResponse}	"Notifications"
//	@Failure		401	{object}	webserver.Response									"Unauthorized"
//	@Failure		403	{object}	webserver.Response									"Forbidden"
//	@Failure		500	{object}	webserver.Response									"Internal error"
//	@Router			/api/v1/wiki/notifications [get]
func (h *Handler) GetNotifications(c fiber.Ctx) error {
	if h == nil || h.notificationService == nil {
		return pageError(c, fiber.StatusInternalServerError, errors.New("notification service not configured"))
	}

	accountID := strings.TrimSpace(middlewares.GetScopeAccountID(c))
	if accountID == "" {
		return pageError(c, fiber.StatusUnauthorized, errors.New("authenticated account is required"))
	}

	notifs, err := h.notificationService.List(c.Context(), accountID, domainnotification.DefaultListLimit)
	if err != nil {
		slog.Error("list notifications failed", "err", err)
		return pageError(c, fiber.StatusInternalServerError, errors.New("failed to list notifications"))
	}

	return c.JSON(webserver.GetSuccessResponse(buildNotificationListResponse(notifs)))
}

// MarkNotificationRead godoc
//
//	@Summary		Mark notification read
//	@Description	Mark a single notification as read. The notification must belong to the caller.
//	@Tags			Wiki Notifications
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id	path		string				true	"Notification ID"
//	@Success		200	{object}	webserver.Response	"Marked as read"
//	@Failure		400	{object}	webserver.Response	"Invalid ID"
//	@Failure		401	{object}	webserver.Response	"Unauthorized"
//	@Failure		403	{object}	webserver.Response	"Forbidden"
//	@Failure		404	{object}	webserver.Response	"Notification not found"
//	@Failure		500	{object}	webserver.Response	"Internal error"
//	@Router			/api/v1/wiki/notifications/{id}/read [post]
func (h *Handler) MarkNotificationRead(c fiber.Ctx) error {
	if h == nil || h.notificationService == nil {
		return pageError(c, fiber.StatusInternalServerError, errors.New("notification service not configured"))
	}

	accountID := strings.TrimSpace(middlewares.GetScopeAccountID(c))
	if accountID == "" {
		return pageError(c, fiber.StatusUnauthorized, errors.New("authenticated account is required"))
	}

	id := strings.TrimSpace(c.Params("id"))
	if id == "" {
		return pageError(c, fiber.StatusBadRequest, errors.New("notification id is required"))
	}

	if err := h.notificationService.MarkRead(c.Context(), id, accountID); err != nil {
		if errors.Is(err, domainnotification.ErrNotificationNotFound) {
			return pageError(c, fiber.StatusNotFound, errors.New("notification not found"))
		}

		slog.Error("mark notification read failed", "err", err)

		return pageError(c, fiber.StatusInternalServerError, errors.New("failed to mark notification as read"))
	}

	return c.JSON(webserver.GetSuccessResponse(nil))
}

// MarkAllNotificationsRead godoc
//
//	@Summary		Mark all notifications read
//	@Description	Mark all of the caller's notifications as read.
//	@Tags			Wiki Notifications
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	webserver.Response	"All marked as read"
//	@Failure		401	{object}	webserver.Response	"Unauthorized"
//	@Failure		403	{object}	webserver.Response	"Forbidden"
//	@Failure		500	{object}	webserver.Response	"Internal error"
//	@Router			/api/v1/wiki/notifications/read-all [post]
func (h *Handler) MarkAllNotificationsRead(c fiber.Ctx) error {
	if h == nil || h.notificationService == nil {
		return pageError(c, fiber.StatusInternalServerError, errors.New("notification service not configured"))
	}

	accountID := strings.TrimSpace(middlewares.GetScopeAccountID(c))
	if accountID == "" {
		return pageError(c, fiber.StatusUnauthorized, errors.New("authenticated account is required"))
	}

	if err := h.notificationService.MarkAllRead(c.Context(), accountID); err != nil {
		slog.Error("mark all notifications read failed", "err", err)
		return pageError(c, fiber.StatusInternalServerError, errors.New("failed to mark all notifications as read"))
	}

	return c.JSON(webserver.GetSuccessResponse(nil))
}

// notifyOnApprove emits in-app notifications for the proposal author and all page watchers
// after a successful approval, and a best-effort email to the author when SMTP is configured.
// Never fails the calling request.
func (h *Handler) notifyOnApprove(c fiber.Ctx, result domainproposal.ApproveResult) {
	if h == nil || h.notificationService == nil || result.Proposal == nil || result.Page == nil {
		return
	}

	ctx := c.Context()
	pageID := result.Page.ID
	pageTitle := result.Page.Title
	proposalID := result.Proposal.ID
	authorID := result.Proposal.AuthorID

	approveSummary := fmt.Sprintf("Proposal approved: %s", pageTitle)
	publishSummary := fmt.Sprintf("Page published: %s", pageTitle)

	h.notificationService.NotifyProposalDecision(ctx, authorID, proposalID, approveSummary, true)
	h.notificationService.NotifyWatchers(ctx, pageID, publishSummary)

	// Optional inline email — best-effort, never fails the request (ADR-0005).
	h.sendNotificationEmail(ctx, authorID, "Your proposal was approved", approveSummary)
}

// notifyOnReject emits an in-app notification for the proposal author after a rejection
// and a best-effort email when SMTP is configured.
// Never fails the calling request.
func (h *Handler) notifyOnReject(c fiber.Ctx, proposal *domainproposal.Proposal) {
	if h == nil || h.notificationService == nil || proposal == nil {
		return
	}

	summary := fmt.Sprintf("Proposal rejected: %s", proposal.ID)
	h.notificationService.NotifyProposalDecision(c.Context(), proposal.AuthorID, proposal.ID, summary, false)

	h.sendNotificationEmail(c.Context(), proposal.AuthorID, "Your proposal was rejected", summary)
}

// sendNotificationEmail sends a best-effort email to an account.
// Errors are logged but never returned.
func (h *Handler) sendNotificationEmail(ctx context.Context, accountID, subject, body string) {
	if h == nil || h.emailSender == nil || h.accountService == nil {
		return
	}

	refs, err := h.accountService.NamesByIDs(ctx, []string{accountID})
	if err != nil {
		slog.Error("send notification email: look up account", "account_id", accountID, "err", err)
		return
	}

	ref, ok := refs[accountID]
	if !ok || ref.Email == "" {
		return
	}

	if err := h.emailSender.Send(ctx, ref.Email, subject, body); err != nil {
		slog.Error("send notification email: send failed", "to", ref.Email, "subject", subject, "err", err)
	}
}

func buildNotificationListResponse(notifs []*domainnotification.Notification) NotificationListResponse {
	items := make([]NotificationResponse, 0, len(notifs))
	unread := 0

	for _, n := range notifs {
		if n == nil {
			continue
		}

		if !n.Read {
			unread++
		}

		items = append(items, NotificationResponse{
			ID:         n.ID,
			Kind:       string(n.Kind),
			TargetType: n.TargetType,
			TargetID:   n.TargetID,
			Summary:    n.Summary,
			Read:       n.Read,
			CreatedAt:  n.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
		})
	}

	return NotificationListResponse{
		Notifications: items,
		UnreadCount:   unread,
	}
}
