package watch

import "context"

// Repository is the storage port for the watch domain.
type Repository interface {
	// Follow adds a watch for the account+page pair; idempotent via unique compound index.
	Follow(ctx context.Context, w *Watch) error
	// Unfollow removes the watch for the account+page pair; no-op when not present.
	Unfollow(ctx context.Context, accountID, pageID string) error
	// ListByAccount returns watches for the account ordered newest-first.
	ListByAccount(ctx context.Context, accountID string, limit int) ([]*Watch, error)
	// IsWatching reports whether the account is currently following the page.
	IsWatching(ctx context.Context, accountID, pageID string) (bool, error)
	// ListWatcherIDs returns the account IDs watching a page (used for notification fan-out).
	ListWatcherIDs(ctx context.Context, pageID string) ([]string, error)
}
