package page

import (
	"time"

	"github.com/InsideGallery/fandom/pkg/validate"
)

const (
	MarkdownMaxLength = 1 << 20
	HTMLMaxLength     = 2 << 20
)

// PageRevision is immutable after publish. RenderedHTML is sanitized at publish time.
type PageRevision struct {
	ID             string            `json:"_id,omitempty" bson:"_id" validate:"required,max=128"`
	PageID         string            `json:"page_id" bson:"page_id" validate:"required,max=128"`
	Language       string            `json:"language" bson:"language" validate:"required,max=10"`
	BaseRevision   string            `json:"base_revision,omitempty" bson:"base_revision,omitempty" validate:"omitempty,max=128"`
	Slug           string            `json:"slug" bson:"slug" validate:"required,max=256"`
	Title          string            `json:"title" bson:"title" validate:"required,max=256"`
	Markdown       string            `json:"markdown" bson:"markdown" validate:"required,max=1048576"`
	RenderedHTML   string            `json:"rendered_html" bson:"rendered_html" validate:"max=2097152"`
	MediaURLs      []string          `json:"media_urls,omitempty" bson:"media_urls,omitempty" validate:"dive,max=2048"`
	Categories     []string          `json:"categories,omitempty" bson:"categories,omitempty" validate:"dive,max=128"`
	RedirectTarget string            `json:"redirect_target,omitempty" bson:"redirect_target,omitempty" validate:"omitempty,max=256"`
	Aliases        []string          `json:"aliases,omitempty" bson:"aliases,omitempty" validate:"dive,max=256"`
	Links          []RevisionLink    `bson:"links,omitempty"`
	Headings       []RevisionHeading `bson:"headings,omitempty"`
	Infobox        RevisionInfobox   `bson:"infobox"`
	// SearchText carries the denormalized search blob (title+headings+body plain-text) so that
	// revisionPageUpdate can write it to the pages document atomically in the same transaction.
	SearchText  string    `json:"-" bson:"search_text,omitempty"`
	PublishedBy string    `json:"published_by" bson:"published_by" validate:"required,max=128"`
	PublishedAt time.Time `json:"published_at" bson:"published_at"`
}

func (r *PageRevision) Validate() error {
	return validate.Struct(r)
}
