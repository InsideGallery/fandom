package account

import (
	"strings"
	"time"

	"github.com/InsideGallery/fandom/pkg/validate"
)

const (
	PasswordMinLength = 8
	PasswordMaxLength = 128
	RoleIDMaxLength   = validate.MaxIDLength
	ScopeMaxLength    = 256
)

// Account is the storage-agnostic identity entity.
type Account struct {
	ID                         string     `json:"_id,omitempty" bson:"_id" validate:"required,max=128"`
	Email                      string     `json:"email" bson:"email" validate:"required,email,max=254"`
	Password                   string     `json:"-" bson:"password" validate:"required,max=128"`
	RoleID                     string     `json:"role_id" bson:"role_id" validate:"required,max=128"`
	Name                       string     `json:"name,omitempty" bson:"name,omitempty"`
	ExtraScopes                []string   `json:"extra_scopes,omitempty" bson:"extra_scopes,omitempty" validate:"dive,max=256"`
	EmailConfirmedAt           *time.Time `json:"email_confirmed_at,omitempty" bson:"email_confirmed_at,omitempty"`
	EmailConfirmationTokenHash string     `json:"-" bson:"email_confirmation_token_hash,omitempty" validate:"omitempty,max=128"`
	EmailConfirmationExpiresAt *time.Time `json:"-" bson:"email_confirmation_expires_at,omitempty"`
	CreatedAt                  time.Time  `json:"created_at" bson:"created_at"`
	UpdatedAt                  time.Time  `json:"updated_at" bson:"updated_at"`
}

func (a *Account) Validate() error {
	return validate.Struct(a)
}

func (a *Account) IsEmailConfirmed() bool {
	return a != nil && a.EmailConfirmedAt != nil && !a.EmailConfirmedAt.IsZero()
}

func NormalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

// AuthorRef is a lightweight author snapshot resolved from an account ID.
// Name prefers Account.Name when set, otherwise falls back to the account email.
type AuthorRef struct {
	ID    string
	Name  string
	Email string
}
