package watch

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
)

const (
	DefaultListLimit = 50
	MaxListLimit     = 100
)

// Service is the domain service for watchlist operations.
type Service struct {
	repo Repository
}

// NewService creates a Service backed by repo.
func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

// Follow makes accountID watch pageID. Idempotent: a second follow of the same
// pair is a no-op (enforced by the unique compound index in the repository).
func (s *Service) Follow(ctx context.Context, accountID, pageID string) error {
	if s == nil || s.repo == nil {
		return fmt.Errorf("%w: watch repository is required", ErrInvalidInput)
	}

	accountID = strings.TrimSpace(accountID)
	pageID = strings.TrimSpace(pageID)

	if accountID == "" {
		return fmt.Errorf("%w: account_id is required", ErrInvalidInput)
	}

	if pageID == "" {
		return fmt.Errorf("%w: page_id is required", ErrInvalidInput)
	}

	id, err := generateID()
	if err != nil {
		return fmt.Errorf("generate watch id: %w", err)
	}

	return s.repo.Follow(ctx, &Watch{
		ID:        id,
		AccountID: accountID,
		PageID:    pageID,
		CreatedAt: time.Now().UTC(),
	})
}

// Unfollow removes the watch for accountID+pageID. No-op if not present.
func (s *Service) Unfollow(ctx context.Context, accountID, pageID string) error {
	if s == nil || s.repo == nil {
		return fmt.Errorf("%w: watch repository is required", ErrInvalidInput)
	}

	accountID = strings.TrimSpace(accountID)
	pageID = strings.TrimSpace(pageID)

	if accountID == "" {
		return fmt.Errorf("%w: account_id is required", ErrInvalidInput)
	}

	if pageID == "" {
		return fmt.Errorf("%w: page_id is required", ErrInvalidInput)
	}

	return s.repo.Unfollow(ctx, accountID, pageID)
}

// List returns watches for accountID, newest first, capped at limit.
func (s *Service) List(ctx context.Context, accountID string, limit int) ([]*Watch, error) {
	if s == nil || s.repo == nil {
		return nil, fmt.Errorf("%w: watch repository is required", ErrInvalidInput)
	}

	accountID = strings.TrimSpace(accountID)
	if accountID == "" {
		return nil, fmt.Errorf("%w: account_id is required", ErrInvalidInput)
	}

	if limit <= 0 {
		limit = DefaultListLimit
	}

	if limit > MaxListLimit {
		limit = MaxListLimit
	}

	return s.repo.ListByAccount(ctx, accountID, limit)
}

// IsWatching reports whether accountID follows pageID.
func (s *Service) IsWatching(ctx context.Context, accountID, pageID string) (bool, error) {
	if s == nil || s.repo == nil {
		return false, fmt.Errorf("%w: watch repository is required", ErrInvalidInput)
	}

	return s.repo.IsWatching(ctx, strings.TrimSpace(accountID), strings.TrimSpace(pageID))
}

// ListWatcherIDs returns the account IDs currently watching pageID.
// Used by the notification fan-out (ACK-111).
func (s *Service) ListWatcherIDs(ctx context.Context, pageID string) ([]string, error) {
	if s == nil || s.repo == nil {
		return nil, fmt.Errorf("%w: watch repository is required", ErrInvalidInput)
	}

	return s.repo.ListWatcherIDs(ctx, strings.TrimSpace(pageID))
}

func generateID() (string, error) {
	buf := make([]byte, 12)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}

	return hex.EncodeToString(buf), nil
}
