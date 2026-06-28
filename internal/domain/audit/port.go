package audit

import (
	"context"
	"time"
)

// Cursor is a reverse-chronological pagination cursor for ListBefore.
type Cursor struct {
	// Before is an exclusive upper bound on At. Zero means start from the newest entry.
	Before time.Time
	Limit  int
}

// Repository is the storage port for the audit domain.
type Repository interface {
	Append(ctx context.Context, entry *Entry) error
	ListBefore(ctx context.Context, cursor Cursor) ([]*Entry, error)
}
