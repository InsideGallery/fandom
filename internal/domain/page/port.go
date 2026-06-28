package page

import (
	"context"
	"time"
)

type Cursor struct {
	LastID   string
	Limit    int
	Language string // optional; empty = all languages
	Prefix   string // optional; filters titles whose prefix matches (case-insensitive)
}

type CategoryCount struct {
	Name  string `json:"name" bson:"_id"`
	Count int    `json:"count" bson:"count"`
}

type PageRepository interface {
	Create(ctx context.Context, page *Page) error
	GetByID(ctx context.Context, id string) (*Page, error)
	// GetBySlug returns any page with the given slug (language-agnostic). Used by internal/proposal flows.
	GetBySlug(ctx context.Context, slug string) (*Page, error)
	// GetBySlugOrAlias returns any page matching the slug or alias (language-agnostic).
	GetBySlugOrAlias(ctx context.Context, slug string) (*Page, error)
	// GetByLangSlug returns a page with the given language and slug (no cross-language fallback).
	GetByLangSlug(ctx context.Context, lang, slug string) (*Page, error)
	// GetByLangSlugOrAlias returns a page matching the language+slug or language+alias.
	GetByLangSlugOrAlias(ctx context.Context, lang, slug string) (*Page, error)
	// ListByTranslationGroup returns all pages sharing a translation_group (any language).
	ListByTranslationGroup(ctx context.Context, translationGroup string) ([]*Page, error)
	List(ctx context.Context, cursor Cursor) ([]*Page, error)
	Search(ctx context.Context, query string, cursor Cursor) ([]*Page, error)
}

type RevisionRepository interface {
	GetByID(ctx context.Context, id string) (*PageRevision, error)
	ListByPage(ctx context.Context, pageID string, cursor Cursor) ([]*PageRevision, error)
	PublishRevision(ctx context.Context, revision *PageRevision, expectedCurrentRevision string) error
}

type MediaPageRepository interface {
	AddMediaURL(ctx context.Context, pageID, mediaURL string) error
	RemoveMediaURL(ctx context.Context, pageID, mediaURL string) error
}

type MediaRevisionRepository interface {
	AddMediaURL(ctx context.Context, revisionID, mediaURL string) error
	RemoveMediaURLByPage(ctx context.Context, pageID, mediaURL string) error
}

type CategoryPageRepository interface {
	ListByCategory(ctx context.Context, name string, cursor Cursor) ([]*Page, error)
	ListCategories(ctx context.Context, lang string) ([]CategoryCount, error)
}

// RecentCursor is the pagination input for the recent-changes feed.
// Before is exclusive: return revisions with published_at strictly before this time.
// Zero Before means "start from the newest".
type RecentCursor struct {
	Before time.Time
	Limit  int
	// Language, when set, restricts the feed to a single content language.
	Language string
}

// RecentRevisionRepository is the optional capability for listing all published
// revisions across pages in reverse-chronological order (recent-changes feed).
type RecentRevisionRepository interface {
	ListRecent(ctx context.Context, cursor RecentCursor) ([]*PageRevision, error)
}

// RandomPageRepository is the optional capability for returning one random
// published page via MongoDB $sample. Implemented by the pages repository.
type RandomPageRepository interface {
	RandomPage(ctx context.Context, lang, category string) (*Page, error)
}

// StatsPageRepository is the optional capability for read-only site statistics counts.
type StatsPageRepository interface {
	CountPublished(ctx context.Context) (int64, error)
	CountStubs(ctx context.Context) (int64, error)
	CountImages(ctx context.Context) (int64, error)
}

// StatsRevisionRepository is the optional capability for counting all revisions.
type StatsRevisionRepository interface {
	CountRevisions(ctx context.Context) (int64, error)
}
