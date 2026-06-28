package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"

	"github.com/InsideGallery/fandom/internal/domain/account"
	domainaudit "github.com/InsideGallery/fandom/internal/domain/audit"
	"github.com/InsideGallery/fandom/internal/dto"
	"github.com/InsideGallery/fandom/pkg/middlewares"
	"github.com/gofiber/fiber/v3"
)

// AdminListUsers godoc
//
//	@Summary		List wiki accounts
//	@Description	List accounts with page/limit pagination. Optional ?role= filter (e.g. moderator). Superadmin only.
//	@Tags			Wiki Admin
//	@Produce		json
//	@Security		BearerAuth
//	@Param			page	query		int		false	"Page number, starting at 1"
//	@Param			limit	query		int		false	"Page size, maximum 100"
//	@Param			role	query		string	false	"Filter by role ID (e.g. moderator)"
//	@Success		200		{object}	dto.AccountListResponse	"Accounts"
//	@Failure		400		{object}	map[string]interface{}	"Invalid pagination"
//	@Failure		401		{object}	map[string]interface{}	"Unauthorized"
//	@Failure		403		{object}	map[string]interface{}	"Forbidden — superadmin only"
//	@Failure		500		{object}	map[string]interface{}	"Internal error"
//	@Router			/api/v1/wiki/admin/users [get]
func (h *Handler) AdminListUsers(c fiber.Ctx) error {
	page, err := parseAdminPositiveIntQuery(c.Query("page"), account.ListAccountsDefaultPage, "page")
	if err != nil {
		return jsonError(c, fiber.StatusBadRequest, err.Error())
	}

	limit, err := parseAdminPositiveIntQuery(c.Query("limit"), account.ListAccountsDefaultLimit, "limit")
	if err != nil {
		return jsonError(c, fiber.StatusBadRequest, err.Error())
	}

	role := strings.TrimSpace(c.Query("role"))

	result, err := h.accountService.ListAccounts(c.Context(), account.ListAccountsInput{
		Page:  page,
		Limit: limit,
		Role:  role,
	})
	if err != nil {
		if errors.Is(err, account.ErrInvalidInput) {
			return jsonError(c, fiber.StatusBadRequest, err.Error())
		}

		slog.Error("admin list users failed", "err", err)

		return jsonError(c, fiber.StatusInternalServerError, "failed to list users")
	}

	return c.JSON(dto.AccountListResponse{
		Accounts: accountListResponse(result.Accounts),
		Pagination: dto.PaginationResponse{
			Page:  result.Page,
			Limit: result.Limit,
			Total: result.Total,
		},
	})
}

// AdminUpdateUserRole godoc
//
//	@Summary		Change wiki account role
//	@Description	Changes an account role_id. The role must exist. Superadmin only.
//	@Tags			Wiki Admin
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path		string					true	"Account ID"
//	@Param			request	body		dto.UpdateRoleRequest	true	"Role update"
//	@Success		200		{object}	dto.AccountResponse		"Updated account"
//	@Failure		400		{object}	map[string]interface{}	"Invalid input"
//	@Failure		401		{object}	map[string]interface{}	"Unauthorized"
//	@Failure		403		{object}	map[string]interface{}	"Forbidden"
//	@Failure		404		{object}	map[string]interface{}	"Account or role not found"
//	@Failure		500		{object}	map[string]interface{}	"Internal error"
//	@Router			/api/v1/wiki/admin/users/{id}/role [patch]
func (h *Handler) AdminUpdateUserRole(c fiber.Ctx) error {
	var req dto.UpdateRoleRequest
	if err := json.Unmarshal(c.Body(), &req); err != nil {
		return jsonError(c, fiber.StatusBadRequest, err.Error())
	}

	targetID := c.Params("id")

	acc, err := h.accountService.UpdateRole(c.Context(), targetID, req.RoleID)
	if err != nil {
		return adminUserMutationError(c, err, "admin update user role failed")
	}

	adminID := adminActorID(c)
	h.recordAudit(c, domainaudit.RecordInput{
		ActorID:    adminID,
		ActorName:  actorEmail(c),
		Action:     domainaudit.ActionUserRoleChange,
		TargetType: "user",
		TargetID:   targetID,
		Summary:    fmt.Sprintf("changed role to %s", req.RoleID),
	})

	return c.JSON(accountResponse(acc))
}

// AdminSetUserExtraScopes godoc
//
//	@Summary		Set wiki account extra scopes
//	@Description	Replaces an account's ExtraScopes. These scopes merge with role scopes at login. Requires admin write scope.
//	@Tags			Wiki Admin
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			id		path		string						true	"Account ID"
//	@Param			request	body		dto.SetExtraScopesRequest	true	"Extra scopes"
//	@Success		200		{object}	dto.AccountResponse			"Updated account"
//	@Failure		400		{object}	map[string]interface{}		"Invalid input"
//	@Failure		401		{object}	map[string]interface{}		"Unauthorized"
//	@Failure		403		{object}	map[string]interface{}		"Forbidden"
//	@Failure		404		{object}	map[string]interface{}		"Account not found"
//	@Failure		500		{object}	map[string]interface{}		"Internal error"
//	@Router			/api/v1/wiki/admin/users/{id}/scopes [patch]
func (h *Handler) AdminSetUserExtraScopes(c fiber.Ctx) error {
	var req dto.SetExtraScopesRequest
	if err := json.Unmarshal(c.Body(), &req); err != nil {
		return jsonError(c, fiber.StatusBadRequest, err.Error())
	}

	targetID := c.Params("id")

	acc, err := h.accountService.SetExtraScopes(c.Context(), targetID, req.ExtraScopes)
	if err != nil {
		return adminUserMutationError(c, err, "admin set user extra scopes failed")
	}

	adminID := adminActorID(c)
	h.recordAudit(c, domainaudit.RecordInput{
		ActorID:    adminID,
		ActorName:  actorEmail(c),
		Action:     domainaudit.ActionUserScopeChange,
		TargetType: "user",
		TargetID:   targetID,
		Summary:    fmt.Sprintf("set extra scopes: %v", req.ExtraScopes),
	})

	return c.JSON(accountResponse(acc))
}

func adminUserMutationError(c fiber.Ctx, err error, logMessage string) error {
	switch {
	case errors.Is(err, account.ErrInvalidInput):
		return jsonError(c, fiber.StatusBadRequest, err.Error())
	case errors.Is(err, account.ErrAccountNotFound),
		errors.Is(err, account.ErrRoleNotFound):
		return jsonError(c, fiber.StatusNotFound, err.Error())
	default:
		slog.Error(logMessage, "err", err)

		return jsonError(c, fiber.StatusInternalServerError, "admin user update failed")
	}
}

func parseAdminPositiveIntQuery(raw string, fallback int, name string) (int, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return fallback, nil
	}

	parsed, err := strconv.Atoi(value)
	if err != nil {
		return 0, fmt.Errorf("%s must be an integer", name)
	}

	if parsed < 1 {
		return 0, fmt.Errorf("%s must be greater than zero", name)
	}

	return parsed, nil
}

// adminActorID extracts the acting admin's account ID from Fiber locals.
func adminActorID(c fiber.Ctx) string {
	claims := middlewares.GetAccountClaims(c)
	if claims == nil {
		return ""
	}

	return claims.AccountID
}

func accountListResponse(accounts []*account.Account) []dto.AccountResponse {
	if len(accounts) == 0 {
		return []dto.AccountResponse{}
	}

	response := make([]dto.AccountResponse, 0, len(accounts))
	for _, acc := range accounts {
		response = append(response, accountResponse(acc))
	}

	return response
}
