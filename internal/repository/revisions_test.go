package repository

import (
	"context"
	"errors"
	"testing"
	"time"

	domainpage "github.com/InsideGallery/fandom/internal/domain/page"
	"go.mongodb.org/mongo-driver/bson"
)

func TestRevisionIndexModels(t *testing.T) {
	t.Parallel()

	models := revisionIndexModels()
	if len(models) != 3 {
		t.Fatalf("len(models) = %d, want 3", len(models))
	}

	if *models[0].Options.Name != indexPageRevisionsPageIDID {
		t.Fatalf("first index name = %q, want %q", *models[0].Options.Name, indexPageRevisionsPageIDID)
	}

	if *models[1].Options.Name != indexPageRevisionsPublished {
		t.Fatalf("second index name = %q, want %q", *models[1].Options.Name, indexPageRevisionsPublished)
	}

	if *models[2].Options.Name != indexPageRevisionsPublishedAtGlobal {
		t.Fatalf("third index name = %q, want %q", *models[2].Options.Name, indexPageRevisionsPublishedAtGlobal)
	}
}

func TestListRecentRejectsZeroLimit(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store := NewRevisions(nil)

	_, err := store.ListRecent(ctx, domainpage.RecentCursor{Limit: 0})
	if !errors.Is(err, domainpage.ErrInvalidInput) {
		t.Fatalf("error = %v, want %v", err, domainpage.ErrInvalidInput)
	}
}

func TestListRecentRejectsNilDB(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store := NewRevisions(nil)

	_, err := store.ListRecent(ctx, domainpage.RecentCursor{Limit: 10})
	if err == nil {
		t.Fatal("expected error when db is nil")
	}
}

func TestRevisionPublishFilterUsesExpectedCurrentRevision(t *testing.T) {
	t.Parallel()

	filter := revisionPublishFilter("page-1", "revision-1")

	if len(filter) != 2 {
		t.Fatalf("filter = %#v, want two conditions", filter)
	}

	if filter[0].Key != "_id" || filter[0].Value != "page-1" {
		t.Fatalf("filter[0] = %#v, want page id condition", filter[0])
	}

	if filter[1].Key != "current_revision" || filter[1].Value != "revision-1" {
		t.Fatalf("filter[1] = %#v, want current revision precondition", filter[1])
	}
}

func TestRevisionPublishFilterAllowsStubPage(t *testing.T) {
	t.Parallel()

	filter := revisionPublishFilter("page-1", "")

	if filter[0].Key != "_id" || filter[0].Value != "page-1" {
		t.Fatalf("filter[0] = %#v, want page id condition", filter[0])
	}

	if filter[1].Key != "$or" {
		t.Fatalf("filter[1] = %#v, want stub current_revision alternatives", filter[1])
	}

	alternatives, ok := filter[1].Value.(bson.A)
	if !ok {
		t.Fatalf("$or value = %#v, want bson.A", filter[1].Value)
	}

	if len(alternatives) != 3 {
		t.Fatalf("len(alternatives) = %d, want missing/empty/null current_revision checks", len(alternatives))
	}
}

func TestRevisionsValidationRejectsInvalidInputsBeforeDB(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store := NewRevisions(nil)

	tests := []struct {
		name string
		run  func() error
	}{
		{
			name: "empty revision lookup",
			run: func() error {
				_, err := store.GetByID(ctx, "")
				return err
			},
		},
		{
			name: "empty page revision list page id",
			run: func() error {
				_, err := store.ListByPage(ctx, "", domainpage.Cursor{Limit: 10})
				return err
			},
		},
		{
			name: "zero page revision list limit",
			run: func() error {
				_, err := store.ListByPage(ctx, "page-1", domainpage.Cursor{Limit: 0})
				return err
			},
		},
		{
			name: "nil revision publish",
			run: func() error {
				return store.PublishRevision(ctx, nil, "")
			},
		},
		{
			name: "base revision mismatch",
			run: func() error {
				return store.PublishRevision(ctx, validRepositoryRevision(), "revision-2")
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := tt.run()
			if !errors.Is(err, domainpage.ErrInvalidInput) {
				t.Fatalf("error = %v, want %v", err, domainpage.ErrInvalidInput)
			}
		})
	}
}

func TestRevisionPageUpdateStoresCurrentRevisionOnlyOnPage(t *testing.T) {
	t.Parallel()

	revision := validRepositoryRevision()
	update := revisionPageUpdate(revision)

	if update[0].Key != "$set" {
		t.Fatalf("update = %#v, want $set", update)
	}

	fields := update[0].Value.(bson.D)
	values := make(map[string]any, len(fields))
	for _, field := range fields {
		values[field.Key] = field.Value
	}

	if values["current_revision"] != revision.ID {
		t.Fatalf("current_revision = %v, want %s", values["current_revision"], revision.ID)
	}

	if _, exists := values["rendered_html"]; exists {
		t.Fatal("page update must not denormalize rendered HTML out of immutable revision")
	}
}

func TestListRecentFilterNoCursorIsEmpty(t *testing.T) {
	t.Parallel()

	filter := listRecentFilter(domainpage.RecentCursor{Limit: 10})

	if len(filter) != 0 {
		t.Fatalf("filter = %v, want empty when no language and zero Before", filter)
	}
}

func TestListRecentFilterWithBeforeUsesLt(t *testing.T) {
	t.Parallel()

	before := time.Date(2026, 6, 20, 12, 0, 0, 0, time.UTC)
	filter := listRecentFilter(domainpage.RecentCursor{Limit: 10, Before: before})

	var found bool

	for _, e := range filter {
		if e.Key != "published_at" {
			continue
		}

		found = true

		cond, ok := e.Value.(bson.D)
		if !ok || len(cond) != 1 || cond[0].Key != "$lt" {
			t.Fatalf("published_at filter value = %v, want bson.D with $lt", e.Value)
		}

		if cond[0].Value != before {
			t.Fatalf("$lt value = %v, want %v", cond[0].Value, before)
		}
	}

	if !found {
		t.Fatal("published_at filter not found when Before is set")
	}
}

func TestListRecentFilterWithLanguage(t *testing.T) {
	t.Parallel()

	filter := listRecentFilter(domainpage.RecentCursor{Limit: 10, Language: "ru"})

	if len(filter) != 1 || filter[0].Key != "language" || filter[0].Value != "ru" {
		t.Fatalf("filter = %v, want [{language: ru}]", filter)
	}
}

func TestRevisionGlobalIndexDescendingPublishedAt(t *testing.T) {
	t.Parallel()

	models := revisionIndexModels()
	globalIndex := models[2]

	keys, ok := globalIndex.Keys.(bson.D)
	if !ok || len(keys) != 1 {
		t.Fatalf("global index keys = %v, want single field", globalIndex.Keys)
	}

	if keys[0].Key != "published_at" || keys[0].Value != -1 {
		t.Fatalf("global index = {%v: %v}, want {published_at: -1}", keys[0].Key, keys[0].Value)
	}
}

func validRepositoryRevision() *domainpage.PageRevision {
	return &domainpage.PageRevision{
		ID:           "revision-1",
		PageID:       "page-1",
		BaseRevision: "revision-1",
		Slug:         "Аккардион",
		Title:        "Аккардион",
		Markdown:     "content",
		RenderedHTML: "<p>content</p>",
		PublishedBy:  "moderator-1",
		PublishedAt:  time.Now().UTC(),
	}
}
