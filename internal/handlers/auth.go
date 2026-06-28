package handlers

import (
	"encoding/json"
	"errors"
	"log/slog"

	"github.com/InsideGallery/fandom/internal/domain/account"
	"github.com/InsideGallery/fandom/internal/dto"
	"github.com/InsideGallery/fandom/pkg/middlewares"
	"github.com/InsideGallery/fandom/pkg/validate"
	"github.com/gofiber/fiber/v3"
)

// Register godoc
//
//	@Summary		Register wiki account
//	@Description	Create a contributor account with email and password.
//	@Tags			Auth
//	@Accept			json
//	@Produce		json
//	@Param			request	body		dto.RegisterRequest	true	"Email and password"
//	@Success		200		{object}	dto.RegisterResponse	"Registration successful"
//	@Failure		400		{object}	map[string]interface{}	"Invalid input"
//	@Failure		409		{object}	map[string]interface{}	"Account already exists"
//	@Failure		429		{object}	map[string]interface{}	"Too many requests"
//	@Router			/api/v1/auth/register [post]
func (h *Handler) Register(c fiber.Ctx) error {
	var req dto.RegisterRequest
	if err := json.Unmarshal(c.Body(), &req); err != nil {
		return jsonError(c, fiber.StatusBadRequest, err.Error())
	}

	req.Email = account.NormalizeEmail(req.Email)

	if err := validate.Struct(&req); err != nil {
		return jsonError(c, fiber.StatusBadRequest, err.Error())
	}

	if req.Password != req.ConfirmPassword {
		return jsonError(c, fiber.StatusBadRequest, "password confirmation does not match")
	}

	roleID := account.DefaultRegisteredRoleID
	if h.isSuperadminEmail(req.Email) {
		roleID = account.RoleIDSuperadmin
	}

	acc, err := h.accountService.CreateAccount(c.Context(), account.CreateAccountInput{
		Email:    req.Email,
		Password: req.Password,
		RoleID:   roleID,
	})
	if err != nil {
		switch {
		case errors.Is(err, account.ErrWeakPassword),
			errors.Is(err, account.ErrPasswordTooLong),
			errors.Is(err, account.ErrInvalidEmail),
			errors.Is(err, account.ErrInvalidInput):
			return jsonError(c, fiber.StatusBadRequest, err.Error())
		case errors.Is(err, account.ErrAccountAlreadyExists):
			return jsonError(c, fiber.StatusConflict, err.Error())
		default:
			slog.Error("registration failed", "err", err)

			return jsonError(c, fiber.StatusInternalServerError, "registration failed")
		}
	}

	return c.JSON(dto.RegisterResponse{
		Account: accountResponse(acc),
	})
}

// Login godoc
//
//	@Summary		Login with email and password
//	@Description	Authenticate an account, resolve role scopes, and return an email Bearer JWT.
//	@Tags			Auth
//	@Accept			json
//	@Produce		json
//	@Param			request	body		dto.LoginRequest	true	"Email and password"
//	@Success		200		{object}	dto.LoginResponse	"Login successful"
//	@Failure		400		{object}	map[string]interface{}	"Invalid input"
//	@Failure		401		{object}	map[string]interface{}	"Invalid credentials"
//	@Failure		429		{object}	map[string]interface{}	"Too many requests"
//	@Router			/api/v1/auth/login [post]
func (h *Handler) Login(c fiber.Ctx) error {
	var req dto.LoginRequest
	if err := json.Unmarshal(c.Body(), &req); err != nil {
		return jsonError(c, fiber.StatusBadRequest, err.Error())
	}

	req.Email = account.NormalizeEmail(req.Email)

	if err := validate.Struct(&req); err != nil {
		return jsonError(c, fiber.StatusBadRequest, err.Error())
	}

	acc, err := h.accountService.Authenticate(c.Context(), req.Email, req.Password)
	if err != nil {
		if errors.Is(err, account.ErrInvalidCredentials) {
			return jsonError(c, fiber.StatusUnauthorized, err.Error())
		}

		slog.Error("authentication failed", "err", err)

		return jsonError(c, fiber.StatusInternalServerError, "authentication failed")
	}

	// Reconcile the superadmin allowlist on login so an account whose email was added
	// to WIKI_SUPERADMIN_EMAILS after it registered is promoted (and the issued JWT
	// already carries superadmin scopes). Best-effort: a promotion failure must not
	// block a valid login.
	if h.isSuperadminEmail(acc.Email) && acc.RoleID != account.RoleIDSuperadmin {
		if promoted, roleErr := h.accountService.UpdateRole(c.Context(), acc.ID, account.RoleIDSuperadmin); roleErr != nil {
			slog.Error("superadmin allowlist promotion failed", "account_id", acc.ID, "err", roleErr)
		} else {
			acc = promoted
		}
	}

	tokenScopes, tokenCapabilities, err := h.accountService.ResolveScopes(c.Context(), acc)
	if err != nil {
		slog.Error("scope resolution failed", "account_id", acc.ID, "role_id", acc.RoleID, "err", err)

		return jsonError(c, fiber.StatusInternalServerError, "role configuration error")
	}

	token, err := middlewares.IssueEmailJWT(
		h.jwtSecret,
		h.jwtIssuer,
		h.jwtAudience,
		acc.ID,
		acc.Email,
		acc.RoleID,
		acc.RoleID,
		tokenScopes,
		tokenCapabilities,
		h.jwtTTL,
	)
	if err != nil {
		slog.Error("token issuance failed", "account_id", acc.ID, "err", err)

		return jsonError(c, fiber.StatusInternalServerError, "failed to issue token")
	}

	return c.JSON(dto.LoginResponse{
		Token:   token,
		Account: accountResponse(acc),
	})
}

// Me godoc
//
//	@Summary		Return authenticated account claims
//	@Description	Return account identity, role, scopes, and capabilities from the Bearer JWT.
//	@Tags			Auth
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Success		200	{object}	dto.MeResponse			"Authenticated account"
//	@Failure		401	{object}	map[string]interface{}	"Unauthorized"
//	@Router			/api/v1/auth/me [get]
func (h *Handler) Me(c fiber.Ctx) error {
	claims := middlewares.GetAccountClaims(c)
	if claims == nil {
		return jsonError(c, fiber.StatusUnauthorized, "unauthorized")
	}

	return c.JSON(dto.MeResponse{
		ID:           claims.AccountID,
		Email:        claims.Email,
		RoleID:       claims.RoleID,
		Scopes:       claims.Scopes,
		Capabilities: claims.Capabilities,
	})
}

// ChangePassword godoc
//
//	@Summary		Change current account password
//	@Description	Verify the current password and replace it with a new password for the authenticated account.
//	@Tags			Auth
//	@Accept			json
//	@Produce		json
//	@Security		BearerAuth
//	@Param			request	body		dto.ChangePasswordRequest	true	"Current and new password"
//	@Success		200		{object}	dto.AccountResponse			"Password changed"
//	@Failure		400		{object}	map[string]interface{}		"Invalid input"
//	@Failure		401		{object}	map[string]interface{}		"Unauthorized or invalid current password"
//	@Failure		404		{object}	map[string]interface{}		"Account not found"
//	@Router			/api/v1/auth/password [patch]
func (h *Handler) ChangePassword(c fiber.Ctx) error {
	claims := middlewares.GetAccountClaims(c)
	if claims == nil {
		return jsonError(c, fiber.StatusUnauthorized, "unauthorized")
	}

	var req dto.ChangePasswordRequest
	if err := json.Unmarshal(c.Body(), &req); err != nil {
		return jsonError(c, fiber.StatusBadRequest, err.Error())
	}

	if err := validate.Struct(&req); err != nil {
		return jsonError(c, fiber.StatusBadRequest, err.Error())
	}

	acc, err := h.accountService.ChangePassword(c.Context(), claims.AccountID, req.CurrentPassword, req.NewPassword)
	if err != nil {
		switch {
		case errors.Is(err, account.ErrInvalidCredentials):
			return jsonError(c, fiber.StatusUnauthorized, err.Error())
		case errors.Is(err, account.ErrAccountNotFound):
			return jsonError(c, fiber.StatusNotFound, err.Error())
		case errors.Is(err, account.ErrWeakPassword),
			errors.Is(err, account.ErrPasswordTooLong),
			errors.Is(err, account.ErrInvalidInput):
			return jsonError(c, fiber.StatusBadRequest, err.Error())
		default:
			slog.Error("password change failed", "account_id", claims.AccountID, "err", err)

			return jsonError(c, fiber.StatusInternalServerError, "password change failed")
		}
	}

	return c.JSON(accountResponse(acc))
}

func accountResponse(acc *account.Account) dto.AccountResponse {
	if acc == nil {
		return dto.AccountResponse{}
	}

	return dto.AccountResponse{
		ID:               acc.ID,
		Email:            acc.Email,
		RoleID:           acc.RoleID,
		ExtraScopes:      acc.ExtraScopes,
		EmailConfirmedAt: acc.EmailConfirmedAt,
		CreatedAt:        acc.CreatedAt,
		UpdatedAt:        acc.UpdatedAt,
	}
}

func jsonError(c fiber.Ctx, status int, message string) error {
	return c.Status(status).JSON(fiber.Map{
		"ok":    false,
		"error": message,
	})
}
