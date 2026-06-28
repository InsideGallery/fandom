package repository_test

import (
	"context"
	"testing"
	"time"

	domainaudit "github.com/InsideGallery/fandom/internal/domain/audit"
	"github.com/InsideGallery/fandom/internal/repository"
)

// auditMemRepo is an in-memory stand-in used only to verify the Audit repository
// interface contract without a real MongoDB connection.
type auditMemRepo struct {
	entries []*domainaudit.Entry
}

func (r *auditMemRepo) Append(_ context.Context, entry *domainaudit.Entry) error {
	if err := entry.Validate(); err != nil {
		return err
	}

	r.entries = append(r.entries, entry)

	return nil
}

func (r *auditMemRepo) ListBefore(_ context.Context, cursor domainaudit.Cursor) ([]*domainaudit.Entry, error) {
	var result []*domainaudit.Entry

	for i := len(r.entries) - 1; i >= 0; i-- {
		e := r.entries[i]
		if !cursor.Before.IsZero() && !e.At.Before(cursor.Before) {
			continue
		}

		result = append(result, e)

		if cursor.Limit > 0 && len(result) >= cursor.Limit {
			break
		}
	}

	return result, nil
}

// auditRepoInterface asserts *repository.Audit satisfies domainaudit.Repository at compile time.
var _ domainaudit.Repository = (*repository.Audit)(nil)

func TestAuditMemRepo_AppendAndOrder(t *testing.T) {
	t.Parallel()

	now := time.Now().UTC()
	repo := &auditMemRepo{}

	for i := range 3 {
		e := &domainaudit.Entry{
			ID:         "id",
			At:         now.Add(time.Duration(i) * time.Second),
			ActorID:    "actor-1",
			ActorName:  "mod@example.com",
			Action:     domainaudit.ActionProposalApprove,
			TargetType: "proposal",
			TargetID:   "prop-1",
		}
		if err := repo.Append(context.Background(), e); err != nil {
			t.Fatalf("Append() error = %v", err)
		}
	}

	if len(repo.entries) != 3 {
		t.Fatalf("entries count = %d, want 3", len(repo.entries))
	}

	// Newest first from ListBefore
	results, err := repo.ListBefore(context.Background(), domainaudit.Cursor{Limit: 10})
	if err != nil {
		t.Fatalf("ListBefore() error = %v", err)
	}

	if len(results) != 3 {
		t.Fatalf("ListBefore count = %d, want 3", len(results))
	}

	if !results[0].At.After(results[1].At) {
		t.Errorf("entries not in descending order: [0].At=%v [1].At=%v", results[0].At, results[1].At)
	}
}

func TestAuditMemRepo_CursorPagination(t *testing.T) {
	t.Parallel()

	now := time.Now().UTC()
	repo := &auditMemRepo{}

	times := []time.Time{
		now.Add(-2 * time.Hour),
		now.Add(-1 * time.Hour),
		now,
	}

	for i, at := range times {
		e := &domainaudit.Entry{
			ID:         "id",
			At:         at,
			ActorID:    "actor-1",
			ActorName:  "mod@example.com",
			Action:     domainaudit.ActionProposalReject,
			TargetType: "proposal",
			TargetID:   "p" + string(rune('1'+i)),
		}
		_ = repo.Append(context.Background(), e)
	}

	page1, _ := repo.ListBefore(context.Background(), domainaudit.Cursor{Limit: 2})
	if len(page1) != 2 {
		t.Fatalf("page1 count = %d, want 2", len(page1))
	}

	// page1[1] is the oldest of the first batch; use its At as the "before" cursor.
	before := page1[len(page1)-1].At
	page2, _ := repo.ListBefore(context.Background(), domainaudit.Cursor{Before: before, Limit: 2})

	if len(page2) != 1 {
		t.Fatalf("page2 count = %d, want 1", len(page2))
	}
}
