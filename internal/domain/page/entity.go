package page

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/InsideGallery/fandom/pkg/markdown"
	"github.com/InsideGallery/fandom/pkg/validate"
)

const (
	SlugMaxLength             = 256
	TitleMaxLength            = 256
	MediaURLMaxLength         = 2048
	TranslationGroupMaxLength = 128

	// DefaultLanguage is applied when no language is specified on creation.
	DefaultLanguage = "ru"
)

// SupportedLanguages is the set of valid BCP-47 content language codes.
var SupportedLanguages = map[string]struct{}{
	"en": {},
	"uk": {},
	"ru": {},
}

// Page is the public wiki page record. A page with no CurrentRevision is a stub.
type Page struct {
	ID               string   `json:"_id,omitempty" bson:"_id" validate:"required,max=128"`
	Slug             string   `json:"slug" bson:"slug" validate:"required,max=256"`
	Title            string   `json:"title" bson:"title" validate:"required,max=256"`
	Language         string   `json:"language" bson:"language" validate:"required,max=10"`
	TranslationGroup string   `json:"translation_group,omitempty" bson:"translation_group,omitempty" validate:"omitempty,max=128"`
	CurrentRevision  string   `json:"current_revision,omitempty" bson:"current_revision,omitempty" validate:"omitempty,max=128"`
	MediaURLs        []string `json:"media_urls,omitempty" bson:"media_urls,omitempty" validate:"dive,max=2048"`
	Categories       []string `json:"categories,omitempty" bson:"categories,omitempty" validate:"dive,max=128"`
	RedirectTarget   string   `json:"redirect_target,omitempty" bson:"redirect_target,omitempty" validate:"omitempty,max=256"`
	Aliases          []string `json:"aliases,omitempty" bson:"aliases,omitempty" validate:"dive,max=256"`
	// SearchText is a denormalized field: title + heading texts + plain-text body, written on every publish.
	// It powers the MongoDB $text index for full-content search. Elasticsearch is the planned future upgrade.
	SearchText string    `json:"search_text,omitempty" bson:"search_text,omitempty"`
	CreatedAt  time.Time `json:"created_at" bson:"created_at"`
	UpdatedAt  time.Time `json:"updated_at" bson:"updated_at"`
}

// TranslationLink carries minimal info about a translated version of the same concept.
type TranslationLink struct {
	Language string `json:"language"`
	PageID   string `json:"page_id"`
	Slug     string `json:"slug"`
	Title    string `json:"title"`
}

func (p *Page) Validate() error {
	return validate.Struct(p)
}

func (p *Page) NormalizeForCreate() error {
	if p == nil {
		return fmt.Errorf("%w: page is required", ErrInvalidInput)
	}

	p.ID = strings.TrimSpace(p.ID)
	if err := validate.MongoID(p.ID); err != nil {
		return fmt.Errorf("%w: page id: %w", ErrInvalidInput, err)
	}

	p.Title = strings.TrimSpace(p.Title)
	if p.Title == "" {
		return fmt.Errorf("%w: title is required", ErrInvalidInput)
	}

	if err := validate.MongoStringValue(p.Title, TitleMaxLength); err != nil {
		return fmt.Errorf("%w: title: %w", ErrInvalidInput, err)
	}

	p.Slug = NormalizeSlug(p.Slug, p.Title)
	if p.Slug == "" {
		return fmt.Errorf("%w: slug is required", ErrInvalidInput)
	}

	if err := validate.MongoStringValue(p.Slug, SlugMaxLength); err != nil {
		return fmt.Errorf("%w: slug: %w", ErrInvalidInput, err)
	}

	if p.Language == "" {
		p.Language = DefaultLanguage
	}

	if err := ValidateLanguage(p.Language); err != nil {
		return err
	}

	p.TranslationGroup = NormalizeTranslationKey(p.TranslationGroup)
	if err := ValidateTranslationKey(p.TranslationGroup); err != nil {
		return err
	}

	p.CurrentRevision = strings.TrimSpace(p.CurrentRevision)
	if p.CurrentRevision != "" {
		if err := validate.MongoID(p.CurrentRevision); err != nil {
			return fmt.Errorf("%w: current_revision: %w", ErrInvalidInput, err)
		}
	}

	if err := p.Validate(); err != nil {
		return fmt.Errorf("%w: page: %w", ErrInvalidInput, err)
	}

	return nil
}

// ValidateLanguage reports an error if lang is not in SupportedLanguages.
func ValidateLanguage(lang string) error {
	if _, ok := SupportedLanguages[lang]; !ok {
		return fmt.Errorf("%w: language %q is not supported (must be one of en, uk, ru)", ErrInvalidInput, lang)
	}

	return nil
}

func (p *Page) IsStub() bool {
	return p == nil || strings.TrimSpace(p.CurrentRevision) == ""
}

// NormalizeSlug derives the stored page identifier (the URL form) from the page
// title, MediaWiki-style: the title is the single source of truth and the slug is
// just its URL rendering (whitespace→underscores, unsafe characters dropped), with
// the native script preserved (no transliteration). The explicit slug argument is
// only a fallback for lookup paths that carry the URL form but no title (title="").
func NormalizeSlug(slug, title string) string {
	if fromTitle := markdown.NativeSlug(title); fromTitle != "" {
		return fromTitle
	}

	return markdown.NativeSlug(markdown.NormalizeTarget(slug))
}

// translationKeyPattern is the allowed shape of a typed cross-language translation
// key: a lowercase ASCII slug. The key links a page's translations across
// languages (the "Languages" links + same-page highlight); it is NOT used in the
// route, only as the shared identifier of a translation group.
var translationKeyPattern = regexp.MustCompile(`^[a-z0-9]+(?:[-_][a-z0-9]+)*$`)

// NormalizeTranslationKey lower-cases and trims a typed translation key.
func NormalizeTranslationKey(key string) string {
	return strings.ToLower(strings.TrimSpace(key))
}

// ValidateTranslationKey reports an error if a non-empty key is not a valid
// lowercase ASCII slug. An empty key is allowed (the page has no translations yet).
func ValidateTranslationKey(key string) error {
	if key == "" {
		return nil
	}

	if len(key) > TranslationGroupMaxLength {
		return fmt.Errorf("%w: translation key is too long (max %d)", ErrInvalidInput, TranslationGroupMaxLength)
	}

	if !translationKeyPattern.MatchString(key) {
		return fmt.Errorf("%w: translation key %q must be a lowercase slug (a-z, 0-9, -, _)", ErrInvalidInput, key)
	}

	return nil
}
