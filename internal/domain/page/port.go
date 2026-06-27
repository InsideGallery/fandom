package page

import "context"

type Cursor struct {
	LastID string
	Limit  int
}

type CategoryCount struct {
	Name  string `json:"name" bson:"_id"`
	Count int    `json:"count" bson:"count"`
}

type PageRepository interface {
	Create(ctx context.Context, page *Page) error
	GetByID(ctx context.Context, id string) (*Page, error)
	GetBySlug(ctx context.Context, slug string) (*Page, error)
	GetBySlugOrAlias(ctx context.Context, slug string) (*Page, error)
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
	ListCategories(ctx context.Context) ([]CategoryCount, error)
}
