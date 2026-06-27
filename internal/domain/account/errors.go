package account

import "errors"

var (
	ErrInvalidInput         = errors.New("invalid account input")
	ErrAccountAlreadyExists = errors.New("account with this email already exists")
	ErrAccountNotFound      = errors.New("account not found")
	ErrInvalidCredentials   = errors.New("invalid email or password")
	ErrEmailNotConfirmed    = errors.New("email is not confirmed")
	ErrConfirmationExpired  = errors.New("email confirmation token expired")
	ErrInvalidEmail         = errors.New("email is required")
	ErrRoleNotFound         = errors.New("role not found")
	ErrWeakPassword         = errors.New("password must be at least 8 characters")
	ErrPasswordTooLong      = errors.New("password must be at most 128 characters")
)
