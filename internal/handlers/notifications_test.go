package handlers

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/InsideGallery/fandom/internal/domain/account"
	domainnotification "github.com/InsideGallery/fandom/internal/domain/notification"
	domainpage "github.com/InsideGallery/fandom/internal/domain/page"
	domainproposal "github.com/InsideGallery/fandom/internal/domain/proposal"
)

// notifHandlerMemRepo is an in-memory implementation of domainnotification.Repository.
type notifHandlerMemRepo struct {
	created []*domainnotification.Notification
}

func (r *notifHandlerMemRepo) Create(_ context.Context, n *domainnotification.Notification) error {
	r.created = append(r.created, n)
	return nil
}

func (r *notifHandlerMemRepo) ListByAccount(_ context.Context, accountID string, limit int) ([]*domainnotification.Notification, error) {
	var result []*domainnotification.Notification
	for _, n := range r.created {
		if n.AccountID == accountID {
			result = append(result, n)
		}
		if limit > 0 && len(result) >= limit {
			break
		}
	}
	return result, nil
}

func (r *notifHandlerMemRepo) MarkRead(_ context.Context, _, _ string) error { return nil }
func (r *notifHandlerMemRepo) MarkAllRead(_ context.Context, _ string) error { return nil }

// notifHandlerWatchLister is an in-memory WatcherLister for notification fan-out.
type notifHandlerWatchLister struct {
	// watchers maps pageID → list of watcher account IDs.
	watchers map[string][]string
}

func (w *notifHandlerWatchLister) ListWatcherIDs(_ context.Context, pageID string) ([]string, error) {
	return w.watchers[pageID], nil
}

// TestApproveProposalNotifiesWatcher asserts that approving a proposal for a watched page
// creates a page.published notification for each watcher even when no email sender is set.
func TestApproveProposalNotifiesWatcher(t *testing.T) {
	t.Parallel()

	fixture := newProposalHandlerFixture(t)

	// Seed a published page that a watcher is following.
	page := &domainpage.Page{
		ID:        "page-w1",
		Slug:      "Виренор",
		Title:     "Виренор",
		CreatedAt: time.Now().UTC(),
		UpdatedAt: time.Now().UTC(),
	}
	fixture.pages.byID[page.ID] = page
	fixture.pages.bySlug[page.Slug] = page

	fixture.proposals.proposals = []*domainproposal.Proposal{
		{
			ID:               "proposal-w1",
			Kind:             domainproposal.KindNew,
			ProposedMarkdown: "# Виренор",
			Status:           domainproposal.StatusPending,
			AuthorID:         "author-1",
			Title:            "Виренор",
			Slug:             "Виренор",
			CreatedAt:        time.Now().UTC(),
			UpdatedAt:        time.Now().UTC(),
		},
	}

	// Wire up notification service with one watcher for the page.
	notifRepo := &notifHandlerMemRepo{}
	watchLister := &notifHandlerWatchLister{
		watchers: map[string][]string{
			page.ID: {"watcher-1"},
		},
	}
	notifService := domainnotification.NewService(notifRepo, watchLister)
	fixture.handler.SetNotificationService(notifService)

	token := proposalHandlerToken(t, account.RoleIDModerator, "moderator-1")
	resp, body := proposalPostJSON(t, fixture.app, "/api/v1/wiki/moderation/proposals/proposal-w1/approve", token, nil)

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusOK, body)
	}

	// The watcher must receive a page.published notification.
	var watcherNotif *domainnotification.Notification
	for _, n := range notifRepo.created {
		if n.AccountID == "watcher-1" {
			watcherNotif = n
			break
		}
	}

	if watcherNotif == nil {
		t.Fatal("watcher-1 must receive a notification when the watched page is published")
	}

	if watcherNotif.Kind != domainnotification.KindPagePublished {
		t.Fatalf("watcher notification kind = %q, want %q", watcherNotif.Kind, domainnotification.KindPagePublished)
	}

	if watcherNotif.TargetType != "page" {
		t.Fatalf("watcher notification target_type = %q, want page", watcherNotif.TargetType)
	}
}
