package notification

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"strings"
	"time"
)

const (
	DefaultListLimit = 25
	MaxListLimit     = 100
)

// Service is the domain service for notification operations.
type Service struct {
	repo     Repository
	watchers WatcherLister
}

// NewService constructs a Service backed by repo. watchers is used for page-publish fan-out.
func NewService(repo Repository, watchers WatcherLister) *Service {
	return &Service{repo: repo, watchers: watchers}
}

// NotifyProposalDecision emits an in-app notification for the proposal author after
// an approve/reject decision. Best-effort: errors are logged, never returned.
func (s *Service) NotifyProposalDecision(ctx context.Context, authorID, proposalID, summary string, approved bool) {
	if s == nil || s.repo == nil {
		return
	}

	kind := KindProposalRejected
	if approved {
		kind = KindProposalApproved
	}

	id, err := generateID()
	if err != nil {
		slog.Error("notify proposal decision: generate id", "err", err)
		return
	}

	n := &Notification{
		ID:         id,
		AccountID:  authorID,
		Kind:       kind,
		TargetType: "proposal",
		TargetID:   proposalID,
		Summary:    summary,
		Read:       false,
		CreatedAt:  time.Now().UTC(),
	}

	if err := s.repo.Create(ctx, n); err != nil {
		slog.Error("notify proposal decision: create", "kind", kind, "err", err)
	}
}

// NotifyWatchers emits a page.published notification for every watcher of pageID.
// Best-effort: errors are logged, never returned.
func (s *Service) NotifyWatchers(ctx context.Context, pageID, summary string) {
	if s == nil || s.repo == nil || s.watchers == nil {
		return
	}

	watcherIDs, err := s.watchers.ListWatcherIDs(ctx, pageID)
	if err != nil {
		slog.Error("notify watchers: list watcher ids", "page_id", pageID, "err", err)
		return
	}

	for _, accountID := range watcherIDs {
		id, err := generateID()
		if err != nil {
			slog.Error("notify watchers: generate id", "err", err)
			continue
		}

		n := &Notification{
			ID:         id,
			AccountID:  accountID,
			Kind:       KindPagePublished,
			TargetType: "page",
			TargetID:   pageID,
			Summary:    summary,
			Read:       false,
			CreatedAt:  time.Now().UTC(),
		}

		if err := s.repo.Create(ctx, n); err != nil {
			slog.Error("notify watchers: create", "account_id", accountID, "err", err)
		}
	}
}

// List returns the caller's notifications, unread first (then newest), capped at limit.
func (s *Service) List(ctx context.Context, accountID string, limit int) ([]*Notification, error) {
	if s == nil || s.repo == nil {
		return nil, fmt.Errorf("%w: notification repository is required", ErrInvalidInput)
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

// MarkRead marks a single notification as read. The notification must belong to accountID.
func (s *Service) MarkRead(ctx context.Context, id, accountID string) error {
	if s == nil || s.repo == nil {
		return fmt.Errorf("%w: notification repository is required", ErrInvalidInput)
	}

	id = strings.TrimSpace(id)
	if id == "" {
		return fmt.Errorf("%w: id is required", ErrInvalidInput)
	}

	accountID = strings.TrimSpace(accountID)
	if accountID == "" {
		return fmt.Errorf("%w: account_id is required", ErrInvalidInput)
	}

	return s.repo.MarkRead(ctx, id, accountID)
}

// MarkAllRead marks all of accountID's notifications as read.
func (s *Service) MarkAllRead(ctx context.Context, accountID string) error {
	if s == nil || s.repo == nil {
		return fmt.Errorf("%w: notification repository is required", ErrInvalidInput)
	}

	accountID = strings.TrimSpace(accountID)
	if accountID == "" {
		return fmt.Errorf("%w: account_id is required", ErrInvalidInput)
	}

	return s.repo.MarkAllRead(ctx, accountID)
}

func generateID() (string, error) {
	buf := make([]byte, 12)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}

	return hex.EncodeToString(buf), nil
}
