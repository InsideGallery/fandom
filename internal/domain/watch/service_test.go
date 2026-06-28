package watch_test

import (
	"context"
	"testing"

	domainwatch "github.com/InsideGallery/fandom/internal/domain/watch"
)

// memWatchRepo is an in-memory Repository implementation for unit tests.
type memWatchRepo struct {
	watches []*domainwatch.Watch
}

func (r *memWatchRepo) Follow(_ context.Context, w *domainwatch.Watch) error {
	for _, existing := range r.watches {
		if existing.AccountID == w.AccountID && existing.PageID == w.PageID {
			return nil // idempotent
		}
	}

	r.watches = append(r.watches, w)

	return nil
}

func (r *memWatchRepo) Unfollow(_ context.Context, accountID, pageID string) error {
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

func (r *memWatchRepo) ListByAccount(_ context.Context, accountID string, limit int) ([]*domainwatch.Watch, error) {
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

func (r *memWatchRepo) IsWatching(_ context.Context, accountID, pageID string) (bool, error) {
	for _, w := range r.watches {
		if w.AccountID == accountID && w.PageID == pageID {
			return true, nil
		}
	}

	return false, nil
}

func (r *memWatchRepo) ListWatcherIDs(_ context.Context, pageID string) ([]string, error) {
	var ids []string

	for _, w := range r.watches {
		if w.PageID == pageID {
			ids = append(ids, w.AccountID)
		}
	}

	return ids, nil
}

func TestService_FollowAndUnfollow(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		accountID string
		pageID    string
		wantErr   bool
	}{
		{name: "valid", accountID: "acc-1", pageID: "page-1"},
		{name: "empty account", accountID: "", pageID: "page-1", wantErr: true},
		{name: "empty page", accountID: "acc-1", pageID: "", wantErr: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			repo := &memWatchRepo{}
			svc := domainwatch.NewService(repo)

			err := svc.Follow(context.Background(), tc.accountID, tc.pageID)

			if (err != nil) != tc.wantErr {
				t.Fatalf("Follow() error = %v, wantErr %t", err, tc.wantErr)
			}

			if tc.wantErr {
				return
			}

			// Second follow must be idempotent.
			if err = svc.Follow(context.Background(), tc.accountID, tc.pageID); err != nil {
				t.Fatalf("second Follow() error = %v, want nil (idempotent)", err)
			}

			if len(repo.watches) != 1 {
				t.Fatalf("watches count = %d, want 1 after idempotent follow", len(repo.watches))
			}

			// Unfollow must remove the entry.
			if err = svc.Unfollow(context.Background(), tc.accountID, tc.pageID); err != nil {
				t.Fatalf("Unfollow() error = %v", err)
			}

			if len(repo.watches) != 0 {
				t.Fatalf("watches count = %d, want 0 after unfollow", len(repo.watches))
			}
		})
	}
}

func TestService_List(t *testing.T) {
	t.Parallel()

	repo := &memWatchRepo{}
	svc := domainwatch.NewService(repo)

	ctx := context.Background()

	_ = svc.Follow(ctx, "acc-1", "page-1")
	_ = svc.Follow(ctx, "acc-1", "page-2")
	_ = svc.Follow(ctx, "acc-2", "page-1")

	list, err := svc.List(ctx, "acc-1", 10)
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}

	if len(list) != 2 {
		t.Fatalf("List() count = %d, want 2", len(list))
	}
}

func TestService_IsWatching(t *testing.T) {
	t.Parallel()

	repo := &memWatchRepo{}
	svc := domainwatch.NewService(repo)

	ctx := context.Background()

	watching, err := svc.IsWatching(ctx, "acc-1", "page-1")
	if err != nil {
		t.Fatalf("IsWatching() error = %v", err)
	}

	if watching {
		t.Fatal("IsWatching() = true before Follow, want false")
	}

	_ = svc.Follow(ctx, "acc-1", "page-1")

	watching, err = svc.IsWatching(ctx, "acc-1", "page-1")
	if err != nil {
		t.Fatalf("IsWatching() after Follow error = %v", err)
	}

	if !watching {
		t.Fatal("IsWatching() = false after Follow, want true")
	}
}

func TestService_ListWatcherIDs(t *testing.T) {
	t.Parallel()

	repo := &memWatchRepo{}
	svc := domainwatch.NewService(repo)

	ctx := context.Background()

	_ = svc.Follow(ctx, "acc-1", "page-1")
	_ = svc.Follow(ctx, "acc-2", "page-1")
	_ = svc.Follow(ctx, "acc-3", "page-2")

	ids, err := svc.ListWatcherIDs(ctx, "page-1")
	if err != nil {
		t.Fatalf("ListWatcherIDs() error = %v", err)
	}

	if len(ids) != 2 {
		t.Fatalf("ListWatcherIDs() count = %d, want 2", len(ids))
	}
}
