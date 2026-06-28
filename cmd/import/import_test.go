package main

import (
	"context"
	"errors"
	"io"
	"sort"
	"strings"
	"testing"

	domainpage "github.com/InsideGallery/fandom/internal/domain/page"
)

func TestImportVaultCreatesRevisionStubsInfoboxAndCoverMedia(t *testing.T) {
	t.Parallel()

	pages, revisions, objectStore := newImportTestDependencies()
	importer := NewImporter(domainpage.NewService(pages, revisions), objectStore, "moderator-1")

	result, err := importer.Import(context.Background(), ImportOptions{
		VaultPath: "../../Костя",
		CoverPath: defaultCoverPath,
	})
	if err != nil {
		t.Fatalf("Import() error = %v", err)
	}

	// Костя has 6 .md files: Аккардион + Главная carry content; the other four are
	// empty stubs. Главная also links to existing pages, so it adds no new stubs.
	if result.PagesSeen != 6 {
		t.Fatalf("PagesSeen = %d, want 6", result.PagesSeen)
	}

	if result.PagesCreated != 8 {
		t.Fatalf("PagesCreated = %d, want 8", result.PagesCreated)
	}

	if result.StubPagesCreated != 6 {
		t.Fatalf("StubPagesCreated = %d, want 6", result.StubPagesCreated)
	}

	if result.RevisionsPublished != 2 {
		t.Fatalf("RevisionsPublished = %d, want 2", result.RevisionsPublished)
	}

	if result.MediaUploaded != 1 || result.MediaAttached != 1 {
		t.Fatalf("media uploaded/attached = %d/%d, want 1/1", result.MediaUploaded, result.MediaAttached)
	}

	ackordion := pages.bySlug["Аккардион"]
	if ackordion == nil {
		t.Fatal("expected Аккардион page")
	}

	if ackordion.IsStub() {
		t.Fatal("Аккардион is stub, want published page")
	}

	for _, slug := range []string{"Арктур_Кассий", "Великая_война", "Виренор", "Девятимостье", "Роккара", "Пранская_Конфедерация"} {
		page := pages.bySlug[slug]
		if page == nil {
			t.Fatalf("expected stub page %q", slug)
		}

		if !page.IsStub() {
			t.Fatalf("page %q current_revision = %q, want stub", slug, page.CurrentRevision)
		}
	}

	revision := revisions.byID[ackordion.CurrentRevision]
	if revision == nil {
		t.Fatalf("missing revision %q", ackordion.CurrentRevision)
	}

	if strings.Contains(revision.Markdown, "#### - Полное название") {
		t.Fatalf("revision markdown still contains fact line:\n%s", revision.Markdown)
	}

	if !strings.Contains(revision.Markdown, "facts:") || !strings.Contains(revision.Markdown, "cover-image:") {
		t.Fatalf("revision markdown missing imported frontmatter:\n%s", revision.Markdown)
	}

	if got := infoboxValue(revision, "Полное название"); got != "Аккардионская Империя" {
		t.Fatalf("infobox Полное название = %q, want Аккардионская Империя", got)
	}

	if got := infoboxValue(revision, "Столица"); got != "[[Виренор]]" {
		t.Fatalf("infobox Столица = %q, want [[Виренор]]", got)
	}

	if revision.Infobox.Cover.Image == "" {
		t.Fatal("expected cover image URL in revision infobox")
	}

	if len(ackordion.MediaURLs) != 1 || ackordion.MediaURLs[0] != revision.Infobox.Cover.Image {
		t.Fatalf("page media urls = %#v, want cover URL %q", ackordion.MediaURLs, revision.Infobox.Cover.Image)
	}

	if len(revision.MediaURLs) != 1 || revision.MediaURLs[0] != revision.Infobox.Cover.Image {
		t.Fatalf("revision media urls = %#v, want cover URL %q", revision.MediaURLs, revision.Infobox.Cover.Image)
	}

	if len(objectStore.uploads) != 1 {
		t.Fatalf("uploads = %d, want 1", len(objectStore.uploads))
	}

	if len(revision.Links) != 6 {
		t.Fatalf("links = %#v, want 6", revision.Links)
	}

	for _, link := range revision.Links {
		if !link.Resolved {
			t.Fatalf("link %#v is unresolved, want stub-backed resolved link", link)
		}
	}
}

func TestImportVaultIsIdempotent(t *testing.T) {
	t.Parallel()

	pages, revisions, objectStore := newImportTestDependencies()
	importer := NewImporter(domainpage.NewService(pages, revisions), objectStore, "moderator-1")

	_, err := importer.Import(context.Background(), ImportOptions{
		VaultPath: "../../Костя",
		CoverPath: defaultCoverPath,
	})
	if err != nil {
		t.Fatalf("first Import() error = %v", err)
	}

	result, err := importer.Import(context.Background(), ImportOptions{
		VaultPath: "../../Костя",
		CoverPath: defaultCoverPath,
	})
	if err != nil {
		t.Fatalf("second Import() error = %v", err)
	}

	// Аккардион + Главная were published on the first import; the second run skips
	// both (idempotent) and publishes nothing new.
	if result.RevisionsPublished != 0 || result.RevisionsSkipped != 2 {
		t.Fatalf("second revisions published/skipped = %d/%d, want 0/2", result.RevisionsPublished, result.RevisionsSkipped)
	}

	if revisions.publishCount != 2 || len(revisions.byID) != 2 {
		t.Fatalf("published revisions count/state = %d/%d, want 2/2", revisions.publishCount, len(revisions.byID))
	}

	if len(objectStore.uploads) != 1 {
		t.Fatalf("uploads after second import = %d, want deterministic single object", len(objectStore.uploads))
	}
}

type memoryPageRepository struct {
	byID   map[string]*domainpage.Page
	bySlug map[string]*domainpage.Page
}

type memoryRevisionRepository struct {
	pages        *memoryPageRepository
	byID         map[string]*domainpage.PageRevision
	publishCount int
}

type memoryObjectStore struct {
	uploads map[string]memoryUpload
}

type memoryUpload struct {
	contentType string
	size        int64
}

func newImportTestDependencies() (*memoryPageRepository, *memoryRevisionRepository, *memoryObjectStore) {
	pages := &memoryPageRepository{
		byID:   make(map[string]*domainpage.Page),
		bySlug: make(map[string]*domainpage.Page),
	}

	revisions := &memoryRevisionRepository{
		pages: pages,
		byID:  make(map[string]*domainpage.PageRevision),
	}

	objectStore := &memoryObjectStore{
		uploads: make(map[string]memoryUpload),
	}

	return pages, revisions, objectStore
}

func (r *memoryPageRepository) Create(_ context.Context, page *domainpage.Page) error {
	if page == nil {
		return domainpage.ErrInvalidInput
	}

	if _, exists := r.bySlug[page.Slug]; exists {
		return domainpage.ErrPageAlreadyExists
	}

	r.byID[page.ID] = page
	r.bySlug[page.Slug] = page

	return nil
}

func (r *memoryPageRepository) GetByID(_ context.Context, id string) (*domainpage.Page, error) {
	page := r.byID[id]
	if page == nil {
		return nil, domainpage.ErrPageNotFound
	}

	return page, nil
}

func (r *memoryPageRepository) GetBySlug(_ context.Context, slug string) (*domainpage.Page, error) {
	page := r.bySlug[slug]
	if page == nil {
		return nil, domainpage.ErrPageNotFound
	}

	return page, nil
}

func (r *memoryPageRepository) GetBySlugOrAlias(_ context.Context, slug string) (*domainpage.Page, error) {
	if page := r.bySlug[slug]; page != nil {
		return page, nil
	}

	for _, page := range r.bySlug {
		for _, alias := range page.Aliases {
			if alias == slug {
				return page, nil
			}
		}
	}

	return nil, domainpage.ErrPageNotFound
}

func (r *memoryPageRepository) GetByLangSlug(_ context.Context, _, slug string) (*domainpage.Page, error) {
	page := r.bySlug[slug]
	if page == nil {
		return nil, domainpage.ErrPageNotFound
	}

	return page, nil
}

func (r *memoryPageRepository) GetByLangSlugOrAlias(_ context.Context, _, slug string) (*domainpage.Page, error) {
	if page := r.bySlug[slug]; page != nil {
		return page, nil
	}

	for _, page := range r.bySlug {
		for _, alias := range page.Aliases {
			if alias == slug {
				return page, nil
			}
		}
	}

	return nil, domainpage.ErrPageNotFound
}

func (r *memoryPageRepository) ListByTranslationGroup(_ context.Context, group string) ([]*domainpage.Page, error) {
	pages := make([]*domainpage.Page, 0)
	for _, page := range r.bySlug {
		if page.TranslationGroup == group {
			pages = append(pages, page)
		}
	}

	return pages, nil
}

func (r *memoryPageRepository) List(_ context.Context, cursor domainpage.Cursor) ([]*domainpage.Page, error) {
	pages := make([]*domainpage.Page, 0, len(r.bySlug))
	for _, page := range r.bySlug {
		if cursor.LastID == "" || page.ID > cursor.LastID {
			pages = append(pages, page)
		}
	}

	sort.Slice(pages, func(i, j int) bool {
		return pages[i].Slug < pages[j].Slug
	})

	if len(pages) > cursor.Limit {
		return pages[:cursor.Limit], nil
	}

	return pages, nil
}

func (r *memoryPageRepository) Search(_ context.Context, query string, cursor domainpage.Cursor) ([]*domainpage.Page, error) {
	pages := make([]*domainpage.Page, 0, len(r.bySlug))
	query = strings.ToLower(query)

	for _, page := range r.bySlug {
		if cursor.LastID != "" && page.ID <= cursor.LastID {
			continue
		}

		if strings.Contains(strings.ToLower(page.Title), query) || strings.Contains(strings.ToLower(page.Slug), query) {
			pages = append(pages, page)
		}
	}

	if len(pages) > cursor.Limit {
		return pages[:cursor.Limit], nil
	}

	return pages, nil
}

func (r *memoryPageRepository) AddMediaURL(_ context.Context, pageID, mediaURL string) error {
	page := r.byID[pageID]
	if page == nil {
		return domainpage.ErrPageNotFound
	}

	page.MediaURLs = appendUnique(page.MediaURLs, mediaURL)

	return nil
}

func (r *memoryPageRepository) RemoveMediaURL(_ context.Context, pageID, mediaURL string) error {
	page := r.byID[pageID]
	if page == nil {
		return domainpage.ErrPageNotFound
	}

	page.MediaURLs = removeValue(page.MediaURLs, mediaURL)

	return nil
}

func (r *memoryRevisionRepository) GetByID(_ context.Context, id string) (*domainpage.PageRevision, error) {
	revision := r.byID[id]
	if revision == nil {
		return nil, domainpage.ErrRevisionNotFound
	}

	return revision, nil
}

func (r *memoryRevisionRepository) ListByPage(_ context.Context, pageID string, cursor domainpage.Cursor) ([]*domainpage.PageRevision, error) {
	revisions := make([]*domainpage.PageRevision, 0, len(r.byID))
	for _, revision := range r.byID {
		if revision.PageID == pageID && (cursor.LastID == "" || revision.ID > cursor.LastID) {
			revisions = append(revisions, revision)
		}
	}

	if len(revisions) > cursor.Limit {
		return revisions[:cursor.Limit], nil
	}

	return revisions, nil
}

func (r *memoryRevisionRepository) PublishRevision(
	_ context.Context,
	revision *domainpage.PageRevision,
	expectedCurrentRevision string,
) error {
	if revision == nil {
		return domainpage.ErrInvalidInput
	}

	page := r.pages.byID[revision.PageID]
	if page == nil {
		return domainpage.ErrPageNotFound
	}

	if page.CurrentRevision != expectedCurrentRevision {
		return domainpage.ErrRevisionConflict
	}

	if _, exists := r.byID[revision.ID]; exists {
		return domainpage.ErrRevisionAlreadyExists
	}

	r.byID[revision.ID] = revision
	r.publishCount++

	page.Slug = revision.Slug
	page.Title = revision.Title
	page.CurrentRevision = revision.ID
	page.UpdatedAt = revision.PublishedAt

	return nil
}

func (r *memoryRevisionRepository) AddMediaURL(_ context.Context, revisionID, mediaURL string) error {
	revision := r.byID[revisionID]
	if revision == nil {
		return domainpage.ErrRevisionNotFound
	}

	revision.MediaURLs = appendUnique(revision.MediaURLs, mediaURL)

	return nil
}

func (r *memoryRevisionRepository) RemoveMediaURLByPage(_ context.Context, pageID, mediaURL string) error {
	for _, revision := range r.byID {
		if revision.PageID == pageID {
			revision.MediaURLs = removeValue(revision.MediaURLs, mediaURL)
		}
	}

	return nil
}

func (s *memoryObjectStore) Upload(_ context.Context, key string, reader io.Reader, size int64, contentType string) error {
	if strings.TrimSpace(key) == "" {
		return errors.New("key is required")
	}

	if _, err := io.ReadAll(reader); err != nil {
		return err
	}

	s.uploads[key] = memoryUpload{
		contentType: contentType,
		size:        size,
	}

	return nil
}

func (s *memoryObjectStore) URL(key string) string {
	return "https://cdn.example.test/" + key
}

func appendUnique(values []string, value string) []string {
	for _, existing := range values {
		if existing == value {
			return values
		}
	}

	return append(values, value)
}

func removeValue(values []string, value string) []string {
	result := values[:0]
	for _, existing := range values {
		if existing != value {
			result = append(result, existing)
		}
	}

	return result
}

func infoboxValue(revision *domainpage.PageRevision, key string) string {
	for _, item := range revision.Infobox.Items {
		if item.Key == key {
			return item.Value
		}
	}

	return ""
}
