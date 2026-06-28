package repository

import (
	"context"
	"testing"

	domainnotification "github.com/InsideGallery/fandom/internal/domain/notification"
	"go.mongodb.org/mongo-driver/bson"
)

// Compile-time: *Notifications must satisfy the notification.Repository port.
var _ domainnotification.Repository = (*Notifications)(nil)

func TestNotificationIndexModelsContainsAccountReadCreatedIndex(t *testing.T) {
	t.Parallel()

	models := notificationIndexModels()

	if len(models) != 1 {
		t.Fatalf("notificationIndexModels len = %d, want 1", len(models))
	}

	m := models[0]

	if m.Options == nil || m.Options.Name == nil {
		t.Fatal("index model missing options or name")
	}

	if *m.Options.Name != indexNotifAccountReadCreated {
		t.Fatalf("index name = %q, want %q", *m.Options.Name, indexNotifAccountReadCreated)
	}
}

// TestNotificationIndexUnreadFirstSortKey verifies that the compound index is ordered
// so that unread notifications (read=false=0) sort before read ones (read=true=1),
// and within the same read state the newest notification appears first.
func TestNotificationIndexUnreadFirstSortKey(t *testing.T) {
	t.Parallel()

	models := notificationIndexModels()

	keys, ok := models[0].Keys.(bson.D)
	if !ok || len(keys) != 3 {
		t.Fatalf("index keys = %v, want 3 fields", models[0].Keys)
	}

	cases := []struct {
		field string
		dir   interface{}
	}{
		{notifAccountIDField, 1},
		{notifReadField, 1},       // false(0) < true(1) → unread sorts first
		{notifCreatedAtField, -1}, // newest first within each group
	}

	for i, tc := range cases {
		if keys[i].Key != tc.field || keys[i].Value != tc.dir {
			t.Fatalf("keys[%d] = {%v: %v}, want {%v: %v}",
				i, keys[i].Key, keys[i].Value, tc.field, tc.dir)
		}
	}
}

func TestNotificationsRequireDBRejectsNil(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	repo := NewNotifications(nil)
	n := &domainnotification.Notification{ID: "n1", AccountID: "acc-1"}

	tests := []struct {
		name string
		run  func() error
	}{
		{"Create", func() error { return repo.Create(ctx, n) }},
		{"ListByAccount", func() error { _, err := repo.ListByAccount(ctx, "acc-1", 10); return err }},
		{"MarkRead", func() error { return repo.MarkRead(ctx, "n1", "acc-1") }},
		{"MarkAllRead", func() error { return repo.MarkAllRead(ctx, "acc-1") }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if err := tt.run(); err == nil {
				t.Fatalf("%s with nil db: want error, got nil", tt.name)
			}
		})
	}
}
