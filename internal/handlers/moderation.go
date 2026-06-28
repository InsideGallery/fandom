package handlers

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	domainaudit "github.com/InsideGallery/fandom/internal/domain/audit"
	domainpage "github.com/InsideGallery/fandom/internal/domain/page"
	domainproposal "github.com/InsideGallery/fandom/internal/domain/proposal"
	wikidiff "github.com/InsideGallery/fandom/pkg/diff"
	"github.com/InsideGallery/fandom/pkg/middlewares"
	"github.com/gofiber/fiber/v3"

	webserver "github.com/InsideGallery/core/server/webserver"
)

type ProposalDiffResponse struct {
	ProposalID   string              `json:"proposal_id"`
	Kind         domainproposal.Kind `json:"kind"`
	PageID       string              `json:"page_id,omitempty"`
	BaseRevision string              `json:"base_revision,omitempty"`
	Hunks        []wikidiff.Hunk     `json:"hunks"`
}

// ListPendingProposals godoc
//
//	@Summary		List pending wiki proposals
//	@Description	List pending proposals awaiting moderation. Requires moderator scope.
//	@Tags			Wiki Moderation
//	@Produce		json
//	@Security		BearerAuth
//	@Param			limit	query		int		false	"Page size, maximum 100"
//	@Param			cursor	query		string	false	"Continuation cursor from the previous page"
//	@Success		200		{object}	webserver.Response{data=ProposalListResponse}	"Pending proposals"
//	@Failure		400		{object}	webserver.Response								"Invalid pagination"
//	@Failure		401		{object}	webserver.Response								"Unauthorized"
//	@Failure		403		{object}	webserver.Response								"Forbidden"
//	@Failure		500		{object}	webserver.Response								"Internal error"
//	@Router			/api/v1/wiki/moderation/proposals [get]
func (h *Handler) ListPendingProposals(c fiber.Ctx) error {
	if h == nil || h.proposalService == nil {
		err := errors.New("proposal service is required")
		slog.Error("proposal list route not configured", "err", err)

		return pageError(c, fiber.StatusInternalServerError, errors.New("failed to list proposals"))
	}

	cursor, requestedLimit, err := parseProposalCursor(c)
	if err != nil {
		return pageError(c, fiber.StatusBadRequest, err)
	}

	result, err := h.proposalService.ListPending(c.Context(), cursor)
	if err != nil {
		return handleProposalServiceError(c, err, "list proposals failed", "failed to list proposals")
	}

	return c.JSON(proposalListEnvelope(proposalListResponse(result), requestedLimit))
}

// GetProposalDiff godoc
//
//	@Summary		Get proposal unified diff
//	@Description	Return structured line-mode unified diff hunks for a moderation proposal. Requires moderator scope.
//	@Tags			Wiki Moderation
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id	path		string	true	"Proposal ID"
//	@Success		200	{object}	webserver.Response{data=ProposalDiffResponse}	"Proposal diff"
//	@Failure		400	{object}	webserver.Response							"Invalid proposal or revision ID"
//	@Failure		401	{object}	webserver.Response							"Unauthorized"
//	@Failure		403	{object}	webserver.Response							"Forbidden"
//	@Failure		404	{object}	webserver.Response							"Proposal or base revision not found"
//	@Failure		500	{object}	webserver.Response							"Internal error"
//	@Router			/api/v1/wiki/moderation/proposals/{id}/diff [get]
func (h *Handler) GetProposalDiff(c fiber.Ctx) error {
	if h == nil || h.proposalService == nil {
		err := errors.New("proposal service is required")
		slog.Error("proposal diff route not configured", "err", err)

		return pageError(c, fiber.StatusInternalServerError, errors.New("failed to build proposal diff"))
	}

	proposal, err := h.proposalService.GetByID(c.Context(), c.Params("id"))
	if err != nil {
		return handleProposalDiffError(c, err, "get proposal for diff failed", "failed to get proposal diff")
	}

	baseMarkdown, err := h.proposalDiffBaseMarkdown(c.Context(), proposal)
	if err != nil {
		return handleProposalDiffError(c, err, "get proposal base revision failed", "failed to get proposal diff")
	}

	hunks := wikidiff.UnifiedDiff(baseMarkdown, proposal.ProposedMarkdown)
	if hunks == nil {
		hunks = []wikidiff.Hunk{}
	}

	return c.JSON(webserver.GetSuccessResponse(ProposalDiffResponse{
		ProposalID:   proposal.ID,
		Kind:         proposal.Kind,
		PageID:       proposal.PageID,
		BaseRevision: proposal.BaseRevision,
		Hunks:        hunks,
	}))
}

// ApproveProposal godoc
//
//	@Summary		Approve wiki proposal
//	@Description	Render and sanitize the proposed markdown, publish an immutable page revision, and advance current_revision with optimistic concurrency. Requires moderator scope.
//	@Tags			Wiki Moderation
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id	path		string	true	"Proposal ID"
//	@Success		200	{object}	webserver.Response{data=ProposalApprovalResponse}	"Published revision"
//	@Failure		400	{object}	webserver.Response									"Invalid proposal or page input"
//	@Failure		401	{object}	webserver.Response									"Unauthorized"
//	@Failure		403	{object}	webserver.Response									"Forbidden"
//	@Failure		404	{object}	webserver.Response									"Proposal, page, or base revision not found"
//	@Failure		409	{object}	webserver.Response									"Proposal already decided or base revision conflict"
//	@Failure		500	{object}	webserver.Response									"Internal error"
//	@Router			/api/v1/wiki/moderation/proposals/{id}/approve [post]
func (h *Handler) ApproveProposal(c fiber.Ctx) error {
	if h == nil || h.proposalService == nil {
		err := errors.New("proposal service is required")
		slog.Error("proposal approve route not configured", "err", err)

		return pageError(c, fiber.StatusInternalServerError, errors.New("failed to approve proposal"))
	}

	moderatorID, err := requiredAccountID(c)
	if err != nil {
		return pageError(c, fiber.StatusUnauthorized, err)
	}

	result, err := h.proposalService.Approve(c.Context(), domainproposal.ApproveInput{
		ID:          c.Params("id"),
		ModeratorID: moderatorID,
	})
	if err != nil {
		return handleProposalServiceError(c, err, "approve proposal failed", "failed to approve proposal")
	}

	h.recordAudit(c, domainaudit.RecordInput{
		ActorID:    moderatorID,
		ActorName:  actorEmail(c),
		Action:     domainaudit.ActionProposalApprove,
		TargetType: "proposal",
		TargetID:   result.Proposal.ID,
		Summary:    fmt.Sprintf("approved proposal for page %s", result.Proposal.PageID),
	})

	h.notifyOnApprove(c, result)

	return c.JSON(webserver.GetSuccessResponse(proposalApprovalResponse(result)))
}

// RejectProposal godoc
//
//	@Summary		Reject wiki proposal
//	@Description	Reject a pending proposal without publishing a revision. Requires moderator scope.
//	@Tags			Wiki Moderation
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id	path		string	true	"Proposal ID"
//	@Success		200	{object}	webserver.Response{data=ProposalResponse}	"Rejected proposal"
//	@Failure		400	{object}	webserver.Response						"Invalid proposal ID"
//	@Failure		401	{object}	webserver.Response						"Unauthorized"
//	@Failure		403	{object}	webserver.Response						"Forbidden"
//	@Failure		404	{object}	webserver.Response						"Proposal not found"
//	@Failure		409	{object}	webserver.Response						"Proposal already decided"
//	@Failure		500	{object}	webserver.Response						"Internal error"
//	@Router			/api/v1/wiki/moderation/proposals/{id}/reject [post]
func (h *Handler) RejectProposal(c fiber.Ctx) error {
	if h == nil || h.proposalService == nil {
		err := errors.New("proposal service is required")
		slog.Error("proposal reject route not configured", "err", err)

		return pageError(c, fiber.StatusInternalServerError, errors.New("failed to reject proposal"))
	}

	moderatorID, err := requiredAccountID(c)
	if err != nil {
		return pageError(c, fiber.StatusUnauthorized, err)
	}

	proposal, err := h.proposalService.Decide(c.Context(), domainproposal.DecideInput{
		ID:          c.Params("id"),
		Status:      domainproposal.StatusRejected,
		ModeratorID: moderatorID,
	})
	if err != nil {
		return handleProposalServiceError(c, err, "reject proposal failed", "failed to reject proposal")
	}

	h.recordAudit(c, domainaudit.RecordInput{
		ActorID:    moderatorID,
		ActorName:  actorEmail(c),
		Action:     domainaudit.ActionProposalReject,
		TargetType: "proposal",
		TargetID:   proposal.ID,
		Summary:    fmt.Sprintf("rejected proposal for page %s", proposal.PageID),
	})

	h.notifyOnReject(c, proposal)

	return c.JSON(webserver.GetSuccessResponse(proposalResponse(proposal)))
}

func (h *Handler) proposalDiffBaseMarkdown(ctx context.Context, proposal *domainproposal.Proposal) (string, error) {
	if proposal == nil {
		return "", domainproposal.ErrProposalNotFound
	}

	baseRevision := strings.TrimSpace(proposal.BaseRevision)
	if baseRevision == "" {
		return "", nil
	}

	if h == nil || h.pageService == nil {
		return "", errors.New("page service is required")
	}

	revision, err := h.pageService.GetRevision(ctx, baseRevision)
	if err != nil {
		return "", err
	}

	if revision == nil {
		return "", domainpage.ErrRevisionNotFound
	}

	return revision.Markdown, nil
}

// recordAudit writes an audit log entry after a successful action.
// Errors are logged but never propagate to the caller to avoid blocking the HTTP response.
func (h *Handler) recordAudit(c fiber.Ctx, input domainaudit.RecordInput) {
	if h == nil || h.auditService == nil {
		return
	}

	if err := h.auditService.Record(c.Context(), input); err != nil {
		slog.Error("audit record failed", "action", input.Action, "target_id", input.TargetID, "err", err)
	}
}

// actorEmail returns the email stored in the JWT claims for use as the actor name in audit entries.
func actorEmail(c fiber.Ctx) string {
	claims := middlewares.GetAccountClaims(c)
	if claims == nil {
		return ""
	}

	return claims.Email
}

func handleProposalDiffError(c fiber.Ctx, err error, logMessage, publicMessage string) error {
	switch {
	case errors.Is(err, domainproposal.ErrInvalidInput),
		errors.Is(err, domainpage.ErrInvalidInput):
		return pageError(c, fiber.StatusBadRequest, err)
	case errors.Is(err, domainproposal.ErrProposalNotFound),
		errors.Is(err, domainpage.ErrRevisionNotFound):
		return pageError(c, fiber.StatusNotFound, err)
	default:
		slog.Error(logMessage, "err", err)

		return pageError(c, fiber.StatusInternalServerError, errors.New(publicMessage))
	}
}
