package dto

import "time"

type AccountResponse struct {
	ID               string     `json:"id"`
	Email            string     `json:"email"`
	RoleID           string     `json:"role_id"`
	ExtraScopes      []string   `json:"extra_scopes,omitempty"`
	EmailConfirmedAt *time.Time `json:"email_confirmed_at,omitempty"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
}

type AccountListResponse struct {
	Accounts   []AccountResponse  `json:"accounts"`
	Pagination PaginationResponse `json:"pagination"`
}

type PaginationResponse struct {
	Page  int   `json:"page"`
	Limit int   `json:"limit"`
	Total int64 `json:"total"`
}

type RegisterRequest struct {
	Email           string `json:"email" validate:"required,email,max=254"`
	Password        string `json:"password" validate:"required,min=8,max=128"`
	ConfirmPassword string `json:"confirm_password" validate:"required,min=8,max=128"`
}

type RegisterResponse struct {
	Account AccountResponse `json:"account"`
	Message string          `json:"message,omitempty"`
}

type ConfirmEmailResponse struct {
	Account AccountResponse `json:"account"`
	Message string          `json:"message"`
}

type LoginRequest struct {
	Email    string `json:"email" validate:"required,email,max=254"`
	Password string `json:"password" validate:"required,min=1,max=128"`
}

type LoginResponse struct {
	Token   string          `json:"token"`
	Account AccountResponse `json:"account"`
}

type MeResponse struct {
	ID           string   `json:"id"`
	Email        string   `json:"email"`
	RoleID       string   `json:"role_id"`
	Scopes       []string `json:"scopes,omitempty"`
	Capabilities []string `json:"capabilities,omitempty"`
}

type ChangePasswordRequest struct {
	CurrentPassword string `json:"current_password" validate:"required,min=1,max=128"`
	NewPassword     string `json:"new_password" validate:"required,min=8,max=128"`
}

type UpdateRoleRequest struct {
	RoleID string `json:"role_id"`
}

type SetExtraScopesRequest struct {
	ExtraScopes []string `json:"extra_scopes"`
}
