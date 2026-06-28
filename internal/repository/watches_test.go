package repository_test

import (
	"context"
	"testing"
	"time"

	domainwatch "github.com/InsideGallery/fandom/internal/domain/watch"
	"github.com/InsideGallery/fandom/internal/repository"
)

// watchMemRepo is an in-memory watch repository for tests.
type watchMemRepo struct {
	watches []*domainwatch.Watch
}

func (r *watchMemRepo) Follow(_ context.Context, w *domainwatch.Watch) error {
	for _, existing := range r.watches {
		if existing.AccountID == w.AccountID && existing.PageID == w.PageID {
			return nil // idempotent
		}
	}

	r.watches = append(r.watches, w)

	return nil
}

func (r *watchMemRepo) Unfollow(_ context.Context, accountID, pageID string) error {
	next := r.watches[:0]

	for _, w := range r.watches {
		if w.AccountID == accountID && w.PageID == pageID {
			continue
		}

		next = append(next, w)
	}

	r.watches = next

	return nil
}

func (r *watchMemRepo) ListByAccount(_ context.Context, accountID string, limit int) ([]*domainwatch.Watch, error) {
	var result []*domainwatch.Watch

	for i := len(r.watches) - 1; i >= 0; i-- {
		if r.watches[i].AccountID != accountID {
			continue
		}

		result = append(result, r.watches[i])

		if limit > 0 && len(result) >= limit {
			break
		}
	}

	return result, nil
}

func (r *watchMemRepo) IsWatching(_ context.Context, accountID, pageID string) (bool, error) {
	for _, w := range r.watches {
		if w.AccountID == accountID && w.PageID == pageID {
			return true, nil
		}
	}

	return false, nil
}

func (r *watchMemRepo) ListWatcherIDs(_ context.Context, pageID string) ([]string, error) {
	var ids []string

	for _, w := range r.watches {
		if w.PageID == pageID {
			ids = append(ids, w.AccountID)
		}
	}

	return ids, nil
}

// watchRepoInterface asserts *repository.Watches satisfies domainwatch.Repository at compile time.
var _ domainwatch.Repository = (*repository.Watches)(nil)

func TestWatchMemRepo_IdempotentFollow(t *testing.T) {
	t.Parallel()

	repo := &watchMemRepo{}

	w := &domainwatch.Watch{
		ID:        "w1",
		AccountID: "acc-1",
		PageID:    "page-1",
		CreatedAt: time.Now().UTC(),
	}

	if err := repo.Follow(context.Background(), w); err != nil {
		t.Fatalf("Follow() error = %v", err)
	}

	if err := repo.Follow(context.Background(), w); err != nil {
		t.Fatalf("second Follow() error = %v (want idempotent)", err)
	}

	if len(repo.watches) != 1 {
		t.Fatalf("watches count = %d, want 1 after idempotent follow", len(repo.watches))
	}
}

func TestWatchMemRepo_Unfollow(t *testing.T) {
	t.Parallel()

	repo := &watchMemRepo{}

	w := &domainwatch.Watch{
		ID:        "w1",
		AccountID: "acc-1",
		PageID:    "page-1",
		CreatedAt: time.Now().UTC(),
	}

	_ = repo.Follow(context.Background(), w)

	if err := repo.Unfollow(context.Background(), "acc-1", "page-1"); err != nil {
		t.Fatalf("Unfollow() error = %v", err)
	}

	if len(repo.watches) != 0 {
		t.Fatalf("watches count = %d, want 0 after Unfollow", len(repo.watches))
	}

	// Unfollow when not present must be a no-op.
	if err := repo.Unfollow(context.Background(), "acc-1", "page-1"); err != nil {
		t.Fatalf("Unfollow() on missing watch error = %v, want nil", err)
	}
}

func TestWatchMemRepo_ListByAccount(t *testing.T) {
	t.Parallel()

	repo := &watchMemRepo{}
	now := time.Now().UTC()

	entries := []*domainwatch.Watch{
		{ID: "w1", AccountID: "acc-1", PageID: "page-1", CreatedAt: now.Add(-2 * time.Hour)},
		{ID: "w2", AccountID: "acc-1", PageID: "page-2", CreatedAt: now.Add(-1 * time.Hour)},
		{ID: "w3", AccountID: "acc-2", PageID: "page-1", CreatedAt: now},
	}

	for _, e := range entries {
		_ = repo.Follow(context.Background(), e)
	}

	result, err := repo.ListByAccount(context.Background(), "acc-1", 10)
	if err != nil {
		t.Fatalf("ListByAccount() error = %v", err)
	}

	if len(result) != 2 {
		t.Fatalf("ListByAccount() count = %d, want 2", len(result))
	}
}
