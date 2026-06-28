package account

import (
	"context"
	"time"

	"github.com/InsideGallery/fandom/pkg/storage/models"
)

type AccountRepository interface {
	CreateAccount(ctx context.Context, account *Account) error
	GetByEmail(ctx context.Context, email string) (*Account, error)
	GetByID(ctx context.Context, id string) (*Account, error)
	ListAccounts(ctx context.Context, offset, limit int64, role string) ([]*Account, error)
	CountAccounts(ctx context.Context, role string) (int64, error)
	UpdateRole(ctx context.Context, id, roleID string) error
	SetExtraScopes(ctx context.Context, id string, scopes []string) error
	UpdatePassword(ctx context.Context, id, passwordHash string) error
	SetEmailConfirmation(ctx context.Context, id, tokenHash string, expiresAt time.Time) error
	GetByEmailConfirmationTokenHash(ctx context.Context, tokenHash string) (*Account, error)
	ConfirmEmail(ctx context.Context, id string, confirmedAt time.Time) error
	// NamesByIDs returns a map of account ID → AuthorRef for the given ids.
	// IDs that do not match any account are omitted from the result.
	NamesByIDs(ctx context.Context, ids []string) (map[string]AuthorRef, error)
}

type RoleRepository interface {
	GetByID(ctx context.Context, id string) (*models.Role, error)
}

// StatsAccountRepository is the optional capability for per-role account counts.
type StatsAccountRepository interface {
	CountByRole(ctx context.Context) (map[string]int64, error)
}
