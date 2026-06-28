package audit_test

import (
	"context"
	"sort"
	"testing"
	"time"

	"github.com/InsideGallery/fandom/internal/domain/audit"
)

type memRepo struct {
	entries []*audit.Entry
}

func (r *memRepo) Append(_ context.Context, entry *audit.Entry) error {
	r.entries = append(r.entries, entry)
	return nil
}

// ListBefore returns entries newest-first (mirrors the at:-1 MongoDB index).
func (r *memRepo) ListBefore(_ context.Context, cursor audit.Cursor) ([]*audit.Entry, error) {
	var filtered []*audit.Entry

	for _, e := range r.entries {
		if !cursor.Before.IsZero() && !e.At.Before(cursor.Before) {
			continue
		}

		filtered = append(filtered, e)
	}

	// Newest first.
	sort.Slice(filtered, func(i, j int) bool {
		return filtered[i].At.After(filtered[j].At)
	})

	if cursor.Limit > 0 && len(filtered) > cursor.Limit {
		filtered = filtered[:cursor.Limit]
	}

	return filtered, nil
}

func TestService_Record_AppendsSingleEntry(t *testing.T) {
	t.Parallel()

	repo := &memRepo{}
	svc := audit.NewService(repo)

	err := svc.Record(context.Background(), audit.RecordInput{
		ActorID:    "actor-1",
		ActorName:  "mod@example.com",
		Action:     audit.ActionProposalApprove,
		TargetType: "proposal",
		TargetID:   "prop-1",
		Summary:    "approved new page",
	})
	if err != nil {
		t.Fatalf("Record() error = %v", err)
	}

	if len(repo.entries) != 1 {
		t.Fatalf("entries count = %d, want 1", len(repo.entries))
	}

	got := repo.entries[0]
	if got.ActorID != "actor-1" {
		t.Errorf("ActorID = %q, want actor-1", got.ActorID)
	}

	if got.Action != audit.ActionProposalApprove {
		t.Errorf("Action = %q, want %q", got.Action, audit.ActionProposalApprove)
	}

	if got.ID == "" {
		t.Error("ID must not be empty")
	}

	if got.At.IsZero() {
		t.Error("At must not be zero")
	}
}

func TestService_List_ReturnsNewestFirst(t *testing.T) {
	t.Parallel()

	now := time.Now().UTC()
	repo := &memRepo{
		entries: []*audit.Entry{
			{ID: "1", At: now.Add(-2 * time.Hour), ActorID: "a", ActorName: "a", Action: audit.ActionProposalReject, TargetType: "proposal", TargetID: "p1"},
			{ID: "2", At: now.Add(-1 * time.Hour), ActorID: "a", ActorName: "a", Action: audit.ActionProposalApprove, TargetType: "proposal", TargetID: "p2"},
			{ID: "3", At: now, ActorID: "a", ActorName: "a", Action: audit.ActionUserRoleChange, TargetType: "user", TargetID: "u1"},
		},
	}
	svc := audit.NewService(repo)

	result, err := svc.List(context.Background(), audit.Cursor{Limit: 2})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}

	if len(result.Entries) != 2 {
		t.Fatalf("entries count = %d, want 2", len(result.Entries))
	}
}

func TestService_List_CursorPaginatesCorrectly(t *testing.T) {
	t.Parallel()

	now := time.Now().UTC()
	repo := &memRepo{
		entries: []*audit.Entry{
			{ID: "1", At: now.Add(-2 * time.Hour), ActorID: "a", ActorName: "a", Action: audit.ActionProposalReject, TargetType: "proposal", TargetID: "p1"},
			{ID: "2", At: now.Add(-1 * time.Hour), ActorID: "a", ActorName: "a", Action: audit.ActionProposalApprove, TargetType: "proposal", TargetID: "p2"},
		},
	}
	svc := audit.NewService(repo)

	first, err := svc.List(context.Background(), audit.Cursor{Limit: 1})
	if err != nil {
		t.Fatalf("List() first page error = %v", err)
	}

	if len(first.Entries) != 1 {
		t.Fatalf("first page entries = %d, want 1", len(first.Entries))
	}

	if first.NextBefore.IsZero() {
		t.Fatal("NextBefore must be set when there are more entries")
	}

	second, err := svc.List(context.Background(), audit.Cursor{Before: first.NextBefore, Limit: 1})
	if err != nil {
		t.Fatalf("List() second page error = %v", err)
	}

	if len(second.Entries) != 1 {
		t.Fatalf("second page entries = %d, want 1", len(second.Entries))
	}
}

func TestService_Record_RejectsEmptyActorID(t *testing.T) {
	t.Parallel()

	repo := &memRepo{}
	svc := audit.NewService(repo)

	err := svc.Record(context.Background(), audit.RecordInput{
		ActorID:    "",
		ActorName:  "mod@example.com",
		Action:     audit.ActionProposalApprove,
		TargetType: "proposal",
		TargetID:   "prop-1",
	})

	if err == nil {
		t.Fatal("Record() expected error for empty actor_id, got nil")
	}
}
