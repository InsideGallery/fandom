package notification

import "context"

// Repository is the storage port for the notification domain.
type Repository interface {
	Create(ctx context.Context, n *Notification) error
	ListByAccount(ctx context.Context, accountID string, limit int) ([]*Notification, error)
	MarkRead(ctx context.Context, id, accountID string) error
	MarkAllRead(ctx context.Context, accountID string) error
}

// WatcherLister provides the account IDs watching a page — injected from the watch domain.
type WatcherLister interface {
	ListWatcherIDs(ctx context.Context, pageID string) ([]string, error)
}
