package page

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/InsideGallery/fandom/pkg/markdown"
	"github.com/InsideGallery/fandom/pkg/validate"
)

const (
	DefaultListLimit = 25
	MaxListLimit     = 100
	SearchMaxLength  = 256
)

type Service struct {
	pages     PageRepository
	revisions RevisionRepository
	registry  markdown.Registry
}

type PublishRevisionInput struct {
	PageID       string
	BaseRevision string
	Slug         string
	Title        string
	Markdown     string
	PublishedBy  string
	KnownPages   []markdown.Page
	Language     string // defaults to DefaultLanguage if empty
	// Categories are explicit categories supplied by the proposer (the propose form).
	// They are merged with any categories declared in the markdown frontmatter.
	Categories []string
}

type MediaReferenceInput struct {
	PageID string
	URL    string
}

type CreateStubInput struct {
	Slug             string
	Title            string
	Language         string // defaults to DefaultLanguage if empty
	TranslationGroup string
}

type PageRead struct {
	Page           *Page
	Revision       *PageRevision
	Translations   []TranslationLink
	RedirectedFrom string
	RedirectLoop   bool
}

type ListResult struct {
	Pages      []*Page
	NextCursor string
}

type RevisionListResult struct {
	Revisions  []*PageRevision
	NextCursor string
}

type RecentRevisionListResult struct {
	Revisions  []*PageRevision
	NextBefore string // ISO-8601 published_at of the last item when more exist; empty when this is the final page
}

// SiteStats contains read-only aggregate counts for the public stats endpoint.
type SiteStats struct {
	PublishedPages int64
	StubPages      int64
	TotalRevisions int64
	Images         int64
	Categories     int64
}

func NewService(pages PageRepository, revisions RevisionRepository) *Service {
	return &Service{
		pages:     pages,
		revisions: revisions,
		registry:  markdown.DefaultRegistry,
	}
}

// WithRegistry replaces the template registry used during PublishRevision.
// Call on the freshly created service to inject a test registry or a custom one.
func (s *Service) WithRegistry(r markdown.Registry) *Service {
	s.registry = r

	return s
}

func (s *Service) CreateStub(ctx context.Context, input CreateStubInput) (*Page, error) {
	if s == nil || s.pages == nil {
		return nil, fmt.Errorf("%w: page repository is required", ErrInvalidInput)
	}

	id, err := generateID()
	if err != nil {
		return nil, fmt.Errorf("generate page id: %w", err)
	}

	lang := strings.TrimSpace(input.Language)
	if lang == "" {
		lang = DefaultLanguage
	}

	now := time.Now().UTC()
	page := &Page{
		ID:               id,
		Slug:             input.Slug,
		Title:            input.Title,
		Language:         lang,
		TranslationGroup: strings.TrimSpace(input.TranslationGroup),
		CreatedAt:        now,
		UpdatedAt:        now,
	}

	if err = page.NormalizeForCreate(); err != nil {
		return nil, err
	}

	if err = s.pages.Create(ctx, page); err != nil {
		return nil, err
	}

	return page, nil
}

func (s *Service) EnsureStubBySlug(ctx context.Context, input CreateStubInput) (*Page, error) {
	if s == nil || s.pages == nil {
		return nil, fmt.Errorf("%w: page repository is required", ErrInvalidInput)
	}

	lang := strings.TrimSpace(input.Language)
	if lang == "" {
		lang = DefaultLanguage
	}

	slug := NormalizeSlug(input.Slug, input.Title)
	if slug == "" {
		return nil, fmt.Errorf("%w: slug is required", ErrInvalidInput)
	}

	page, err := s.GetPageBySlug(ctx, slug)
	if err == nil {
		if !page.IsStub() {
			return nil, ErrRevisionConflict
		}

		return page, nil
	}

	if !errors.Is(err, ErrPageNotFound) {
		return nil, err
	}

	page, err = s.CreateStub(ctx, CreateStubInput{
		Slug:             slug,
		Title:            input.Title,
		Language:         lang,
		TranslationGroup: input.TranslationGroup,
	})
	if err == nil {
		return page, nil
	}

	if !errors.Is(err, ErrPageAlreadyExists) {
		return nil, err
	}

	page, err = s.GetPageBySlug(ctx, slug)
	if err != nil {
		return nil, err
	}

	if !page.IsStub() {
		return nil, ErrRevisionConflict
	}

	return page, nil
}

func (s *Service) GetPageByID(ctx context.Context, id string) (*Page, error) {
	if s == nil || s.pages == nil {
		return nil, fmt.Errorf("%w: page repository is required", ErrInvalidInput)
	}

	pageID := strings.TrimSpace(id)
	if err := validate.MongoID(pageID); err != nil {
		return nil, fmt.Errorf("%w: page id: %w", ErrInvalidInput, err)
	}

	return s.pages.GetByID(ctx, pageID)
}

func (s *Service) GetPageBySlug(ctx context.Context, slug string) (*Page, error) {
	if s == nil || s.pages == nil {
		return nil, fmt.Errorf("%w: page repository is required", ErrInvalidInput)
	}

	normalizedSlug := NormalizeSlug(slug, "")
	if normalizedSlug == "" {
		return nil, fmt.Errorf("%w: slug is required", ErrInvalidInput)
	}

	return s.pages.GetBySlug(ctx, normalizedSlug)
}

// GetLangPageBySlug returns the page document for the given language+slug (no redirect following).
// Returns ErrPageNotFound when the exact language+slug combination has no page.
func (s *Service) GetLangPageBySlug(ctx context.Context, lang, slug string) (*Page, error) {
	if s == nil || s.pages == nil {
		return nil, fmt.Errorf("%w: page repository is required", ErrInvalidInput)
	}

	if err := ValidateLanguage(lang); err != nil {
		return nil, err
	}

	normalizedSlug := NormalizeSlug(slug, "")
	if normalizedSlug == "" {
		return nil, fmt.Errorf("%w: slug is required", ErrInvalidInput)
	}

	return s.pages.GetByLangSlug(ctx, lang, normalizedSlug)
}

// GetBySlug looks up a page by slug or alias, then follows at most one redirect hop.
// If the redirect target itself has a redirect (loop or double-redirect), the source
// page is returned with RedirectLoop=true. Use GetBySlugDirect to skip resolution.
func (s *Service) GetBySlug(ctx context.Context, slug string) (*PageRead, error) {
	if s == nil || s.pages == nil {
		return nil, fmt.Errorf("%w: page repository is required", ErrInvalidInput)
	}

	normalizedSlug := NormalizeSlug(slug, "")
	if normalizedSlug == "" {
		return nil, fmt.Errorf("%w: slug is required", ErrInvalidInput)
	}

	page, err := s.pages.GetBySlugOrAlias(ctx, normalizedSlug)
	if err != nil {
		return nil, err
	}

	if page.RedirectTarget == "" {
		return s.loadPageRead(ctx, page)
	}

	target, err := s.pages.GetBySlugOrAlias(ctx, page.RedirectTarget)
	if err != nil {
		if errors.Is(err, ErrPageNotFound) {
			return s.loadPageRead(ctx, page)
		}

		return nil, err
	}

	if target.RedirectTarget != "" {
		result, err := s.loadPageRead(ctx, page)
		if err != nil {
			return nil, err
		}

		result.RedirectLoop = true

		return result, nil
	}

	result, err := s.loadPageRead(ctx, target)
	if err != nil {
		return nil, err
	}

	result.RedirectedFrom = normalizedSlug

	return result, nil
}

// GetBySlugDirect returns the page at exactly the given slug or alias without following redirects.
// Used for ?redirect=no to serve the redirect page itself (e.g. for editing).
func (s *Service) GetBySlugDirect(ctx context.Context, slug string) (*PageRead, error) {
	if s == nil || s.pages == nil {
		return nil, fmt.Errorf("%w: page repository is required", ErrInvalidInput)
	}

	normalizedSlug := NormalizeSlug(slug, "")
	if normalizedSlug == "" {
		return nil, fmt.Errorf("%w: slug is required", ErrInvalidInput)
	}

	page, err := s.pages.GetBySlugOrAlias(ctx, normalizedSlug)
	if err != nil {
		return nil, err
	}

	return s.loadPageRead(ctx, page)
}

// GetByLangSlug looks up a page by language+slug, follows at most one redirect hop within
// the same language. No cross-language fallback: a missing language/slug returns ErrPageNotFound.
func (s *Service) GetByLangSlug(ctx context.Context, lang, slug string) (*PageRead, error) {
	if s == nil || s.pages == nil {
		return nil, fmt.Errorf("%w: page repository is required", ErrInvalidInput)
	}

	if err := ValidateLanguage(lang); err != nil {
		return nil, err
	}

	normalizedSlug := NormalizeSlug(slug, "")
	if normalizedSlug == "" {
		return nil, fmt.Errorf("%w: slug is required", ErrInvalidInput)
	}

	page, err := s.pages.GetByLangSlugOrAlias(ctx, lang, normalizedSlug)
	if err != nil {
		return nil, err
	}

	if page.RedirectTarget == "" {
		return s.loadPageReadWithTranslations(ctx, page)
	}

	target, err := s.pages.GetByLangSlugOrAlias(ctx, lang, page.RedirectTarget)
	if err != nil {
		if errors.Is(err, ErrPageNotFound) {
			return s.loadPageReadWithTranslations(ctx, page)
		}

		return nil, err
	}

	if target.RedirectTarget != "" {
		result, err := s.loadPageReadWithTranslations(ctx, page)
		if err != nil {
			return nil, err
		}

		result.RedirectLoop = true

		return result, nil
	}

	result, err := s.loadPageReadWithTranslations(ctx, target)
	if err != nil {
		return nil, err
	}

	result.RedirectedFrom = normalizedSlug

	return result, nil
}

// GetByLangSlugDirect returns the page at exactly the given language+slug without following redirects.
func (s *Service) GetByLangSlugDirect(ctx context.Context, lang, slug string) (*PageRead, error) {
	if s == nil || s.pages == nil {
		return nil, fmt.Errorf("%w: page repository is required", ErrInvalidInput)
	}

	if err := ValidateLanguage(lang); err != nil {
		return nil, err
	}

	normalizedSlug := NormalizeSlug(slug, "")
	if normalizedSlug == "" {
		return nil, fmt.Errorf("%w: slug is required", ErrInvalidInput)
	}

	page, err := s.pages.GetByLangSlugOrAlias(ctx, lang, normalizedSlug)
	if err != nil {
		return nil, err
	}

	return s.loadPageReadWithTranslations(ctx, page)
}

// GetTranslations returns a TranslationLink for each published page in the same
// translation_group. Pages without a current revision (stubs) are excluded.
// An empty translationGroup returns an empty slice.
func (s *Service) GetTranslations(ctx context.Context, translationGroup string) ([]TranslationLink, error) {
	if s == nil || s.pages == nil {
		return nil, fmt.Errorf("%w: page repository is required", ErrInvalidInput)
	}

	group := strings.TrimSpace(translationGroup)
	if group == "" {
		return []TranslationLink{}, nil
	}

	pages, err := s.pages.ListByTranslationGroup(ctx, group)
	if err != nil {
		return nil, err
	}

	links := make([]TranslationLink, 0, len(pages))
	for _, p := range pages {
		if p == nil || p.IsStub() {
			continue
		}

		links = append(links, TranslationLink{
			Language: p.Language,
			PageID:   p.ID,
			Slug:     p.Slug,
			Title:    p.Title,
		})
	}

	return links, nil
}

func (s *Service) loadPageRead(ctx context.Context, page *Page) (*PageRead, error) {
	result := &PageRead{Page: page}
	if page == nil || page.IsStub() {
		return result, nil
	}

	if s.revisions == nil {
		return nil, fmt.Errorf("%w: revision repository is required", ErrInvalidInput)
	}

	revision, err := s.revisions.GetByID(ctx, page.CurrentRevision)
	if err != nil {
		return nil, err
	}

	result.Revision = revision

	return result, nil
}

func (s *Service) loadPageReadWithTranslations(ctx context.Context, page *Page) (*PageRead, error) {
	result, err := s.loadPageRead(ctx, page)
	if err != nil {
		return nil, err
	}

	if page != nil && strings.TrimSpace(page.TranslationGroup) != "" {
		translations, err := s.GetTranslations(ctx, page.TranslationGroup)
		if err != nil {
			return nil, err
		}

		result.Translations = translations
	}

	return result, nil
}

func (s *Service) List(ctx context.Context, cursor Cursor) (ListResult, error) {
	if s == nil || s.pages == nil {
		return ListResult{}, fmt.Errorf("%w: page repository is required", ErrInvalidInput)
	}

	normalized, err := normalizeCursor(cursor)
	if err != nil {
		return ListResult{}, err
	}

	pages, err := s.pages.List(ctx, normalized)
	if err != nil {
		return ListResult{}, err
	}

	return ListResult{
		Pages:      pages,
		NextCursor: nextCursorFromPages(pages, normalized.Limit),
	}, nil
}

func (s *Service) Search(ctx context.Context, query string, cursor Cursor) (ListResult, error) {
	if s == nil || s.pages == nil {
		return ListResult{}, fmt.Errorf("%w: page repository is required", ErrInvalidInput)
	}

	normalizedQuery, err := normalizeSearchQuery(query)
	if err != nil {
		return ListResult{}, err
	}

	normalizedCursor, err := normalizeCursor(cursor)
	if err != nil {
		return ListResult{}, err
	}

	pages, err := s.pages.Search(ctx, normalizedQuery, normalizedCursor)
	if err != nil {
		return ListResult{}, err
	}

	return ListResult{
		Pages:      pages,
		NextCursor: nextCursorFromPages(pages, normalizedCursor.Limit),
	}, nil
}

func (s *Service) ListRevisions(ctx context.Context, pageID string, cursor Cursor) (RevisionListResult, error) {
	if s == nil || s.revisions == nil {
		return RevisionListResult{}, fmt.Errorf("%w: revision repository is required", ErrInvalidInput)
	}

	normalizedPageID := strings.TrimSpace(pageID)
	if err := validate.MongoID(normalizedPageID); err != nil {
		return RevisionListResult{}, fmt.Errorf("%w: page id: %w", ErrInvalidInput, err)
	}

	normalizedCursor, err := normalizeCursor(cursor)
	if err != nil {
		return RevisionListResult{}, err
	}

	revisions, err := s.revisions.ListByPage(ctx, normalizedPageID, normalizedCursor)
	if err != nil {
		return RevisionListResult{}, err
	}

	return RevisionListResult{
		Revisions:  revisions,
		NextCursor: nextCursorFromRevisions(revisions, normalizedCursor.Limit),
	}, nil
}

func (s *Service) GetRevision(ctx context.Context, id string) (*PageRevision, error) {
	if s == nil || s.revisions == nil {
		return nil, fmt.Errorf("%w: revision repository is required", ErrInvalidInput)
	}

	revisionID := strings.TrimSpace(id)
	if err := validate.MongoID(revisionID); err != nil {
		return nil, fmt.Errorf("%w: revision id: %w", ErrInvalidInput, err)
	}

	return s.revisions.GetByID(ctx, revisionID)
}

func (s *Service) AttachMediaURL(ctx context.Context, input MediaReferenceInput) error {
	pageID, mediaURL, err := normalizeMediaReference(input)
	if err != nil {
		return err
	}

	if s == nil || s.pages == nil {
		return fmt.Errorf("%w: page repository is required", ErrInvalidInput)
	}

	mediaPages, ok := s.pages.(MediaPageRepository)
	if !ok {
		return fmt.Errorf("%w: page media repository is required", ErrInvalidInput)
	}

	page, err := s.pages.GetByID(ctx, pageID)
	if err != nil {
		return err
	}

	if err = mediaPages.AddMediaURL(ctx, page.ID, mediaURL); err != nil {
		return err
	}

	if strings.TrimSpace(page.CurrentRevision) == "" {
		return nil
	}

	mediaRevisions, ok := s.revisions.(MediaRevisionRepository)
	if !ok {
		return fmt.Errorf("%w: revision media repository is required", ErrInvalidInput)
	}

	return mediaRevisions.AddMediaURL(ctx, page.CurrentRevision, mediaURL)
}

func (s *Service) DetachMediaURL(ctx context.Context, input MediaReferenceInput) error {
	pageID, mediaURL, err := normalizeMediaReference(input)
	if err != nil {
		return err
	}

	if s == nil || s.pages == nil {
		return fmt.Errorf("%w: page repository is required", ErrInvalidInput)
	}

	mediaPages, ok := s.pages.(MediaPageRepository)
	if !ok {
		return fmt.Errorf("%w: page media repository is required", ErrInvalidInput)
	}

	if err = mediaPages.RemoveMediaURL(ctx, pageID, mediaURL); err != nil {
		return err
	}

	if s.revisions == nil {
		return nil
	}

	mediaRevisions, ok := s.revisions.(MediaRevisionRepository)
	if !ok {
		return fmt.Errorf("%w: revision media repository is required", ErrInvalidInput)
	}

	return mediaRevisions.RemoveMediaURLByPage(ctx, pageID, mediaURL)
}

func (s *Service) PublishRevision(ctx context.Context, input PublishRevisionInput) (*PageRevision, error) {
	if s == nil || s.revisions == nil {
		return nil, fmt.Errorf("%w: revision repository is required", ErrInvalidInput)
	}

	pageID := strings.TrimSpace(input.PageID)
	if err := validate.MongoID(pageID); err != nil {
		return nil, fmt.Errorf("%w: page id: %w", ErrInvalidInput, err)
	}

	title := strings.TrimSpace(input.Title)
	if title == "" {
		return nil, fmt.Errorf("%w: title is required", ErrInvalidInput)
	}

	slug := NormalizeSlug(input.Slug, title)
	if slug == "" {
		return nil, fmt.Errorf("%w: slug is required", ErrInvalidInput)
	}

	markdownSource := strings.TrimSpace(input.Markdown)
	if markdownSource == "" {
		return nil, fmt.Errorf("%w: markdown is required", ErrInvalidInput)
	}

	publishedBy := strings.TrimSpace(input.PublishedBy)
	if err := validate.MongoID(publishedBy); err != nil {
		return nil, fmt.Errorf("%w: published_by: %w", ErrInvalidInput, err)
	}

	baseRevision := strings.TrimSpace(input.BaseRevision)
	if baseRevision != "" {
		if err := validate.MongoID(baseRevision); err != nil {
			return nil, fmt.Errorf("%w: base_revision: %w", ErrInvalidInput, err)
		}
	}

	lang := strings.TrimSpace(input.Language)
	if lang == "" {
		lang = DefaultLanguage
	}

	if err := ValidateLanguage(lang); err != nil {
		return nil, err
	}

	expanded, err := markdown.ExpandTemplates(input.Markdown, s.registry)
	if err != nil {
		return nil, fmt.Errorf("expand templates: %w", err)
	}

	html, links, headings, infobox := markdown.Render(expanded, markdown.WithPages(input.KnownPages))
	redirect, aliases := markdown.ExtractRouting(infobox.Metadata)
	categories := mergeCategories(markdown.ExtractCategories(infobox.Metadata), input.Categories)

	revisionID, err := generateID()
	if err != nil {
		return nil, fmt.Errorf("generate revision id: %w", err)
	}

	revision := &PageRevision{
		ID:             revisionID,
		PageID:         pageID,
		Language:       lang,
		BaseRevision:   baseRevision,
		Slug:           slug,
		Title:          title,
		Markdown:       input.Markdown,
		RenderedHTML:   html,
		Categories:     categories,
		RedirectTarget: redirect,
		Aliases:        aliases,
		Links:          toRevisionLinks(links),
		Headings:       toRevisionHeadings(headings),
		Infobox:        toRevisionInfobox(infobox),
		SearchText:     buildPageSearchText(title, headings, html),
		PublishedBy:    publishedBy,
		PublishedAt:    time.Now().UTC(),
	}

	if err = revision.Validate(); err != nil {
		return nil, fmt.Errorf("%w: revision: %w", ErrInvalidInput, err)
	}

	if err = s.revisions.PublishRevision(ctx, revision, baseRevision); err != nil {
		return nil, err
	}

	return revision, nil
}

func (s *Service) ListByCategory(ctx context.Context, name string, cursor Cursor) (ListResult, error) {
	if s == nil || s.pages == nil {
		return ListResult{}, fmt.Errorf("%w: page repository is required", ErrInvalidInput)
	}

	catRepo, ok := s.pages.(CategoryPageRepository)
	if !ok {
		return ListResult{}, fmt.Errorf("%w: category repository is required", ErrInvalidInput)
	}

	normalizedName := strings.TrimSpace(name)
	if normalizedName == "" {
		return ListResult{}, fmt.Errorf("%w: category name is required", ErrInvalidInput)
	}

	normalized, err := normalizeCursor(cursor)
	if err != nil {
		return ListResult{}, err
	}

	pages, err := catRepo.ListByCategory(ctx, normalizedName, normalized)
	if err != nil {
		return ListResult{}, err
	}

	return ListResult{
		Pages:      pages,
		NextCursor: nextCursorFromPages(pages, normalized.Limit),
	}, nil
}

func (s *Service) ListCategories(ctx context.Context, lang string) ([]CategoryCount, error) {
	if s == nil || s.pages == nil {
		return nil, fmt.Errorf("%w: page repository is required", ErrInvalidInput)
	}

	catRepo, ok := s.pages.(CategoryPageRepository)
	if !ok {
		return nil, fmt.Errorf("%w: category repository is required", ErrInvalidInput)
	}

	normalizedLang := strings.TrimSpace(lang)
	if normalizedLang != "" {
		if err := ValidateLanguage(normalizedLang); err != nil {
			return nil, err
		}
	}

	return catRepo.ListCategories(ctx, normalizedLang)
}

func (s *Service) RecentRevisions(ctx context.Context, cursor RecentCursor) (RecentRevisionListResult, error) {
	if s == nil || s.revisions == nil {
		return RecentRevisionListResult{}, fmt.Errorf("%w: revision repository is required", ErrInvalidInput)
	}

	limit := cursor.Limit
	if limit <= 0 {
		limit = DefaultListLimit
	}

	if limit > MaxListLimit {
		limit = MaxListLimit
	}

	recentRepo, ok := s.revisions.(RecentRevisionRepository)
	if !ok {
		return RecentRevisionListResult{}, fmt.Errorf("%w: recent revision repository is required", ErrInvalidInput)
	}

	revisions, err := recentRepo.ListRecent(ctx, RecentCursor{
		Before:   cursor.Before,
		Limit:    limit,
		Language: strings.TrimSpace(cursor.Language),
	})
	if err != nil {
		return RecentRevisionListResult{}, err
	}

	var nextBefore string

	if len(revisions) == limit {
		last := revisions[len(revisions)-1]
		if last != nil && !last.PublishedAt.IsZero() {
			nextBefore = last.PublishedAt.UTC().Format(time.RFC3339Nano)
		}
	}

	return RecentRevisionListResult{Revisions: revisions, NextBefore: nextBefore}, nil
}

// RandomPage returns one random published page for the given language via $sample.
// category is optional; empty string means no category filter.
func (s *Service) RandomPage(ctx context.Context, lang, category string) (*Page, error) {
	if s == nil || s.pages == nil {
		return nil, fmt.Errorf("%w: page repository is required", ErrInvalidInput)
	}

	randRepo, ok := s.pages.(RandomPageRepository)
	if !ok {
		return nil, fmt.Errorf("%w: random page repository is required", ErrInvalidInput)
	}

	normalizedLang := strings.TrimSpace(lang)
	if normalizedLang != "" {
		if err := ValidateLanguage(normalizedLang); err != nil {
			return nil, err
		}
	}

	return randRepo.RandomPage(ctx, normalizedLang, strings.TrimSpace(category))
}

// Stats returns aggregate read-only counts for the site stats endpoint.
// Repositories that do not implement the optional stats interfaces contribute zero values.
func (s *Service) Stats(ctx context.Context) (SiteStats, error) {
	var stats SiteStats

	if statsPages, ok := s.pages.(StatsPageRepository); ok {
		published, err := statsPages.CountPublished(ctx)
		if err != nil {
			return SiteStats{}, fmt.Errorf("count published pages: %w", err)
		}

		stubs, err := statsPages.CountStubs(ctx)
		if err != nil {
			return SiteStats{}, fmt.Errorf("count stub pages: %w", err)
		}

		images, err := statsPages.CountImages(ctx)
		if err != nil {
			return SiteStats{}, fmt.Errorf("count images: %w", err)
		}

		stats.PublishedPages = published
		stats.StubPages = stubs
		stats.Images = images
	}

	if statsRevisions, ok := s.revisions.(StatsRevisionRepository); ok {
		revisions, err := statsRevisions.CountRevisions(ctx)
		if err != nil {
			return SiteStats{}, fmt.Errorf("count revisions: %w", err)
		}

		stats.TotalRevisions = revisions
	}

	if catRepo, ok := s.pages.(CategoryPageRepository); ok {
		cats, err := catRepo.ListCategories(ctx, "")
		if err != nil {
			return SiteStats{}, fmt.Errorf("list categories: %w", err)
		}

		stats.Categories = int64(len(cats))
	}

	return stats, nil
}

func normalizeCursor(cursor Cursor) (Cursor, error) {
	limit := cursor.Limit
	if limit <= 0 {
		limit = DefaultListLimit
	}

	if limit > MaxListLimit {
		limit = MaxListLimit
	}

	lastID := strings.TrimSpace(cursor.LastID)
	if lastID != "" {
		if err := validate.MongoID(lastID); err != nil {
			return Cursor{}, fmt.Errorf("%w: last_id: %w", ErrInvalidInput, err)
		}
	}

	return Cursor{
		LastID:   lastID,
		Limit:    limit,
		Language: strings.TrimSpace(cursor.Language),
		Prefix:   strings.TrimSpace(cursor.Prefix),
	}, nil
}

func normalizeSearchQuery(query string) (string, error) {
	normalized := strings.TrimSpace(query)
	if normalized == "" {
		return "", fmt.Errorf("%w: query is required", ErrInvalidInput)
	}

	if err := validate.MongoStringValue(normalized, SearchMaxLength); err != nil {
		return "", fmt.Errorf("%w: query: %w", ErrInvalidInput, err)
	}

	return normalized, nil
}

func normalizeMediaReference(input MediaReferenceInput) (string, string, error) {
	pageID := strings.TrimSpace(input.PageID)
	if err := validate.MongoID(pageID); err != nil {
		return "", "", fmt.Errorf("%w: page id: %w", ErrInvalidInput, err)
	}

	mediaURL := strings.TrimSpace(input.URL)
	if mediaURL == "" {
		return "", "", fmt.Errorf("%w: media url is required", ErrInvalidInput)
	}

	if err := validate.MongoStringValue(mediaURL, MediaURLMaxLength); err != nil {
		return "", "", fmt.Errorf("%w: media url: %w", ErrInvalidInput, err)
	}

	parsed, err := url.Parse(mediaURL)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		return "", "", fmt.Errorf("%w: media url must be absolute", ErrInvalidInput)
	}

	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return "", "", fmt.Errorf("%w: media url must use http or https", ErrInvalidInput)
	}

	return pageID, mediaURL, nil
}

func nextCursorFromPages(pages []*Page, limit int) string {
	if limit <= 0 || len(pages) < limit {
		return ""
	}

	last := pages[len(pages)-1]
	if last == nil {
		return ""
	}

	return last.ID
}

func nextCursorFromRevisions(revisions []*PageRevision, limit int) string {
	if limit <= 0 || len(revisions) < limit {
		return ""
	}

	last := revisions[len(revisions)-1]
	if last == nil {
		return ""
	}

	return last.ID
}

func generateID() (string, error) {
	buffer := make([]byte, 12)
	if _, err := rand.Read(buffer); err != nil {
		return "", err
	}

	return hex.EncodeToString(buffer), nil
}

// mergeCategories combines frontmatter-extracted categories with explicit ones from
// the proposal, trimming and de-duplicating while preserving first-seen order.
func mergeCategories(fromMarkdown, explicit []string) []string {
	seen := make(map[string]struct{})
	result := make([]string, 0, len(fromMarkdown)+len(explicit))

	for _, group := range [][]string{fromMarkdown, explicit} {
		for _, raw := range group {
			name := strings.TrimSpace(raw)
			if name == "" {
				continue
			}

			if _, ok := seen[name]; ok {
				continue
			}

			seen[name] = struct{}{}
			result = append(result, name)
		}
	}

	return result
}

func toRevisionLinks(links []markdown.Link) []RevisionLink {
	result := make([]RevisionLink, 0, len(links))
	for _, l := range links {
		result = append(result, RevisionLink{
			Target:   l.Target,
			Slug:     l.Slug,
			Label:    l.Label,
			Resolved: l.Resolved,
		})
	}

	return result
}

func toRevisionHeadings(headings []markdown.Heading) []RevisionHeading {
	result := make([]RevisionHeading, 0, len(headings))
	for _, h := range headings {
		result = append(result, RevisionHeading{
			Level: h.Level,
			Text:  h.Text,
			ID:    h.ID,
		})
	}

	return result
}

// buildPageSearchText assembles the denormalized search blob stored in search_text.
// It concatenates title, all heading texts, and the plain-text of the rendered HTML body.
// NOTE: Elasticsearch is the planned future upgrade for full-content search at scale.
func buildPageSearchText(title string, headings []markdown.Heading, html string) string {
	parts := make([]string, 0, 2+len(headings))
	parts = append(parts, title)

	for _, h := range headings {
		if h.Text != "" {
			parts = append(parts, h.Text)
		}
	}

	parts = append(parts, markdown.PlainText(html))

	return strings.Join(parts, " ")
}

func toRevisionInfobox(ib markdown.Infobox) RevisionInfobox {
	items := make([]RevisionInfoboxItem, 0, len(ib.Items))
	for _, item := range ib.Items {
		items = append(items, RevisionInfoboxItem{Key: item.Key, Value: item.Value})
	}

	return RevisionInfobox{
		Items:    items,
		Cover:    RevisionCoverHero{Title: ib.Cover.Title, Kicker: ib.Cover.Kicker, Image: ib.Cover.Image},
		Metadata: ib.Metadata,
	}
}
