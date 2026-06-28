package notification_test

import (
	"context"
	"errors"
	"testing"

	domainnotification "github.com/InsideGallery/fandom/internal/domain/notification"
)

// memNotificationRepo is an in-memory Repository for unit tests.
type memNotificationRepo struct {
	notifications []*domainnotification.Notification
	createErr     error
}

func (r *memNotificationRepo) Create(_ context.Context, n *domainnotification.Notification) error {
	if r.createErr != nil {
		return r.createErr
	}

	cp := *n
	r.notifications = append(r.notifications, &cp)

	return nil
}

func (r *memNotificationRepo) ListByAccount(_ context.Context, accountID string, limit int) ([]*domainnotification.Notification, error) {
	var result []*domainnotification.Notification

	for _, n := range r.notifications {
		if n.AccountID == accountID {
			cp := *n
			result = append(result, &cp)

			if limit > 0 && len(result) >= limit {
				break
			}
		}
	}

	return result, nil
}

func (r *memNotificationRepo) MarkRead(_ context.Context, id, accountID string) error {
	for _, n := range r.notifications {
		if n.ID == id && n.AccountID == accountID {
			n.Read = true
			return nil
		}
	}

	return domainnotification.ErrNotificationNotFound
}

func (r *memNotificationRepo) MarkAllRead(_ context.Context, accountID string) error {
	for _, n := range r.notifications {
		if n.AccountID == accountID {
			n.Read = true
		}
	}

	return nil
}

// memWatcherLister is an in-memory WatcherLister for unit tests.
type memWatcherLister struct {
	watchersByPage map[string][]string
}

func (w *memWatcherLister) ListWatcherIDs(_ context.Context, pageID string) ([]string, error) {
	return w.watchersByPage[pageID], nil
}

func TestService_NotifyProposalDecision_Approved(t *testing.T) {
	t.Parallel()

	repo := &memNotificationRepo{}
	svc := domainnotification.NewService(repo, nil)

	svc.NotifyProposalDecision(context.Background(), "author-1", "proposal-1", "Proposal approved: My Page", true)

	if len(repo.notifications) != 1 {
		t.Fatalf("notification count = %d, want 1", len(repo.notifications))
	}

	n := repo.notifications[0]

	if n.Kind != domainnotification.KindProposalApproved {
		t.Errorf("kind = %s, want %s", n.Kind, domainnotification.KindProposalApproved)
	}

	if n.AccountID != "author-1" {
		t.Errorf("account_id = %s, want author-1", n.AccountID)
	}

	if n.Read {
		t.Error("read = true, want false for new notification")
	}
}

func TestService_NotifyProposalDecision_Rejected(t *testing.T) {
	t.Parallel()

	repo := &memNotificationRepo{}
	svc := domainnotification.NewService(repo, nil)

	svc.NotifyProposalDecision(context.Background(), "author-2", "proposal-2", "Proposal rejected", false)

	if len(repo.notifications) != 1 {
		t.Fatalf("notification count = %d, want 1", len(repo.notifications))
	}

	if repo.notifications[0].Kind != domainnotification.KindProposalRejected {
		t.Errorf("kind = %s, want %s", repo.notifications[0].Kind, domainnotification.KindProposalRejected)
	}
}

func TestService_NotifyProposalDecision_RepoError_DoesNotPanic(t *testing.T) {
	t.Parallel()

	repo := &memNotificationRepo{createErr: errors.New("db down")}
	svc := domainnotification.NewService(repo, nil)

	// Must not panic or return an error — best-effort.
	svc.NotifyProposalDecision(context.Background(), "author-1", "proposal-1", "summary", true)
}

func TestService_NotifyWatchers_FansOut(t *testing.T) {
	t.Parallel()

	repo := &memNotificationRepo{}
	watchers := &memWatcherLister{
		watchersByPage: map[string][]string{
			"page-1": {"acc-A", "acc-B"},
		},
	}
	svc := domainnotification.NewService(repo, watchers)

	svc.NotifyWatchers(context.Background(), "page-1", "Page published: My Page")

	if len(repo.notifications) != 2 {
		t.Fatalf("notification count = %d, want 2", len(repo.notifications))
	}

	for _, n := range repo.notifications {
		if n.Kind != domainnotification.KindPagePublished {
			t.Errorf("kind = %s, want %s", n.Kind, domainnotification.KindPagePublished)
		}

		if n.TargetID != "page-1" {
			t.Errorf("target_id = %s, want page-1", n.TargetID)
		}
	}
}

func TestService_List(t *testing.T) {
	t.Parallel()

	repo := &memNotificationRepo{}
	svc := domainnotification.NewService(repo, nil)

	ctx := context.Background()
	svc.NotifyProposalDecision(ctx, "acc-1", "p1", "approved", true)
	svc.NotifyProposalDecision(ctx, "acc-1", "p2", "rejected", false)
	svc.NotifyProposalDecision(ctx, "acc-2", "p3", "approved", true)

	list, err := svc.List(ctx, "acc-1", 10)
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}

	if len(list) != 2 {
		t.Fatalf("List() count = %d, want 2", len(list))
	}
}

func TestService_List_EmptyAccountID_Error(t *testing.T) {
	t.Parallel()

	repo := &memNotificationRepo{}
	svc := domainnotification.NewService(repo, nil)

	_, err := svc.List(context.Background(), "", 10)
	if err == nil {
		t.Fatal("List() with empty accountID should return error")
	}
}

func TestService_MarkRead(t *testing.T) {
	t.Parallel()

	repo := &memNotificationRepo{}
	svc := domainnotification.NewService(repo, nil)

	ctx := context.Background()
	svc.NotifyProposalDecision(ctx, "acc-1", "p1", "approved", true)

	id := repo.notifications[0].ID

	if err := svc.MarkRead(ctx, id, "acc-1"); err != nil {
		t.Fatalf("MarkRead() error = %v", err)
	}

	if !repo.notifications[0].Read {
		t.Error("notification.Read = false after MarkRead, want true")
	}
}

func TestService_MarkRead_WrongAccount_NotFound(t *testing.T) {
	t.Parallel()

	repo := &memNotificationRepo{}
	svc := domainnotification.NewService(repo, nil)

	ctx := context.Background()
	svc.NotifyProposalDecision(ctx, "acc-1", "p1", "approved", true)

	id := repo.notifications[0].ID

	err := svc.MarkRead(ctx, id, "acc-2")
	if !errors.Is(err, domainnotification.ErrNotificationNotFound) {
		t.Fatalf("MarkRead() wrong account error = %v, want ErrNotificationNotFound", err)
	}
}

func TestService_MarkAllRead(t *testing.T) {
	t.Parallel()

	repo := &memNotificationRepo{}
	svc := domainnotification.NewService(repo, nil)

	ctx := context.Background()
	svc.NotifyProposalDecision(ctx, "acc-1", "p1", "approved", true)
	svc.NotifyProposalDecision(ctx, "acc-1", "p2", "rejected", false)

	if err := svc.MarkAllRead(ctx, "acc-1"); err != nil {
		t.Fatalf("MarkAllRead() error = %v", err)
	}

	for _, n := range repo.notifications {
		if !n.Read {
			t.Errorf("notification %s still unread after MarkAllRead", n.ID)
		}
	}
}
