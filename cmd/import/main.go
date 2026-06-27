package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	domainpage "github.com/InsideGallery/fandom/internal/domain/page"
	"github.com/InsideGallery/fandom/internal/repository"
	"github.com/InsideGallery/fandom/pkg/markdown"
	"github.com/InsideGallery/fandom/pkg/objectstore"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"
	yaml "gopkg.in/yaml.v2"

	"github.com/InsideGallery/core/db/mongodb"
)

const (
	defaultVaultPath = "Костя"
	defaultCoverPath = "assets/story-cover.png"
	mediaKeyPrefix   = "media"
)

var (
	factLinePattern          = regexp.MustCompile(`^#{1,6}\s+-\s*([^:]+):\s*(.*)$`)
	wikiImageEmbedPattern    = regexp.MustCompile(`!\[\[([^\]]+)\]\]`)
	markdownImageLinkPattern = regexp.MustCompile(`!\[([^\]]*)\]\(([^)\n]+)\)`)

	ignoredVaultDirectories = map[string]struct{}{
		".git":         {},
		".obsidian":    {},
		"assets":       {},
		"node_modules": {},
	}
)

type importObjectStore interface {
	Upload(ctx context.Context, key string, reader io.Reader, size int64, contentType string) error
	URL(key string) string
}

type ImportOptions struct {
	VaultPath   string
	CoverPath   string
	PublishedBy string
}

type ImportResult struct {
	PagesSeen          int
	PagesCreated       int
	PagesExisting      int
	StubPagesCreated   int
	RevisionsPublished int
	RevisionsSkipped   int
	MediaUploaded      int
	MediaAttached      int
}

type Importer struct {
	pageService *domainpage.Service
	objectStore importObjectStore
	publishedBy string
}

type vaultPage struct {
	Title    string
	Slug     string
	Path     string
	AbsPath  string
	Markdown string
	Page     *domainpage.Page
}

type factItem struct {
	Key   string
	Value string
}

func main() {
	os.Exit(run(context.Background(), os.Stdout, os.Args[1:]))
}

func run(ctx context.Context, out io.Writer, args []string) int {
	flags := flag.NewFlagSet("import", flag.ContinueOnError)
	flags.SetOutput(out)

	vaultPath := flags.String("vault", defaultVaultPath, "Obsidian vault directory")
	coverPath := flags.String("cover", defaultCoverPath, "cover image path relative to the vault; empty disables cover upload")
	publishedBy := flags.String("published-by", "", "account id recorded as page revision publisher (required)")

	if err := flags.Parse(args); err != nil {
		return 2
	}

	if strings.TrimSpace(*publishedBy) == "" {
		fmt.Fprintln(out, "error: -published-by flag is required")
		flags.Usage()

		return 2
	}

	importer, cleanup, err := newImporterFromEnv(ctx, *publishedBy)
	if err != nil {
		slog.Error("failed to initialize importer", "err", err)
		return 1
	}
	defer cleanup()

	result, err := importer.Import(ctx, ImportOptions{
		VaultPath:   *vaultPath,
		CoverPath:   *coverPath,
		PublishedBy: *publishedBy,
	})
	if err != nil {
		slog.Error("vault import failed", "err", err)
		return 1
	}

	writeImportResult(out, result)

	return 0
}

func newImporterFromEnv(
	ctx context.Context,
	publishedBy string,
) (*Importer, func(), error) {
	mongoConfig, err := mongodb.GetConnectionConfigFromEnv()
	if err != nil {
		return nil, nil, fmt.Errorf("parse mongo config: %w", err)
	}

	mongoStore := mongodb.NewClientStore(nil)

	mongoClient, err := mongoStore.GetOrCreate(mongoConfig)
	if err != nil {
		return nil, nil, fmt.Errorf("connect mongodb: %w", err)
	}

	cleanup := func() {
		if closeErr := mongoStore.Close(ctx); closeErr != nil {
			slog.Error("failed to close mongodb", "err", closeErr)
		}
	}

	pages := repository.NewPages(mongoClient)
	revisions := repository.NewRevisions(mongoClient)

	if err = pages.EnsureIndexes(ctx); err != nil {
		cleanup()
		return nil, nil, fmt.Errorf("ensure page indexes: %w", err)
	}

	if err = revisions.EnsureIndexes(ctx); err != nil {
		cleanup()
		return nil, nil, fmt.Errorf("ensure revision indexes: %w", err)
	}

	objectStoreConfig, err := objectstore.GetConfigFromEnv("S3")
	if err != nil {
		cleanup()
		return nil, nil, fmt.Errorf("parse object store config: %w", err)
	}

	mediaStore, err := objectstore.New(ctx, objectStoreConfig)
	if err != nil {
		cleanup()
		return nil, nil, fmt.Errorf("connect object store: %w", err)
	}

	return NewImporter(domainpage.NewService(pages, revisions), mediaStore, publishedBy), cleanup, nil
}

func NewImporter(pageService *domainpage.Service, objectStore importObjectStore, publishedBy string) *Importer {
	return &Importer{
		pageService: pageService,
		objectStore: objectStore,
		publishedBy: strings.TrimSpace(publishedBy),
	}
}

func (i *Importer) Import(ctx context.Context, options ImportOptions) (ImportResult, error) {
	if i == nil || i.pageService == nil {
		return ImportResult{}, fmt.Errorf("%w: page service is required", domainpage.ErrInvalidInput)
	}

	if i.objectStore == nil {
		return ImportResult{}, fmt.Errorf("%w: object store is required", domainpage.ErrInvalidInput)
	}

	if strings.TrimSpace(i.publishedBy) == "" {
		i.publishedBy = strings.TrimSpace(options.PublishedBy)
	}

	if strings.TrimSpace(i.publishedBy) == "" {
		return ImportResult{}, fmt.Errorf("%w: published_by is required", domainpage.ErrInvalidInput)
	}

	vaultPath := strings.TrimSpace(options.VaultPath)
	if vaultPath == "" {
		vaultPath = defaultVaultPath
	}

	vaultRoot, err := filepath.Abs(vaultPath)
	if err != nil {
		return ImportResult{}, fmt.Errorf("resolve vault path: %w", err)
	}

	pages, err := loadVaultPages(vaultRoot)
	if err != nil {
		return ImportResult{}, err
	}

	result := ImportResult{PagesSeen: len(pages)}
	knownPages := make([]markdown.Page, 0, len(pages))
	knownBySlug := make(map[string]markdown.Page, len(pages))

	for index := range pages {
		pageRecord, created, err := i.ensurePage(ctx, pages[index].Slug, pages[index].Title)
		if err != nil {
			return result, fmt.Errorf("ensure page %q: %w", pages[index].Slug, err)
		}

		pages[index].Page = pageRecord

		if created {
			result.PagesCreated++
			if strings.TrimSpace(pages[index].Markdown) == "" {
				result.StubPagesCreated++
			}
		} else {
			result.PagesExisting++
		}

		addKnownPage(knownBySlug, &knownPages, pageRecord)
	}

	for _, page := range pages {
		if strings.TrimSpace(page.Markdown) == "" {
			continue
		}

		_, links, _, _ := markdown.Render(page.Markdown, markdown.WithPages(knownPages))
		for _, link := range links {
			if link.Resolved || isImageTarget(link.Target) {
				continue
			}

			pageRecord, created, err := i.ensurePage(ctx, link.Target, linkTitle(link))
			if err != nil {
				return result, fmt.Errorf("ensure linked stub %q: %w", link.Target, err)
			}

			if created {
				result.PagesCreated++
				result.StubPagesCreated++
			} else {
				result.PagesExisting++
			}

			addKnownPage(knownBySlug, &knownPages, pageRecord)
		}
	}

	sortKnownPages(knownPages)

	coverPageSlug := firstPublishablePageSlug(pages)

	for _, page := range pages {
		if strings.TrimSpace(page.Markdown) == "" {
			continue
		}

		pageRecord, err := i.pageService.GetPageBySlug(ctx, page.Slug)
		if err != nil {
			return result, fmt.Errorf("get page %q before publish: %w", page.Slug, err)
		}

		if !pageRecord.IsStub() {
			result.RevisionsSkipped++
			continue
		}

		mediaURLs := make([]string, 0)

		coverURL := ""
		if options.CoverPath != "" && page.Slug == coverPageSlug {
			coverURL, err = i.uploadOptionalCover(ctx, vaultRoot, options.CoverPath, pageRecord.ID)
			if err != nil {
				return result, fmt.Errorf("upload cover: %w", err)
			}

			if coverURL != "" {
				mediaURLs = append(mediaURLs, coverURL)
				result.MediaUploaded++
			}
		}

		rewrittenMarkdown, uploadedMediaURLs, err := i.uploadReferencedImages(ctx, vaultRoot, page.AbsPath, pageRecord.ID, page.Markdown)
		if err != nil {
			return result, fmt.Errorf("upload referenced images for %q: %w", page.Slug, err)
		}

		result.MediaUploaded += len(uploadedMediaURLs)
		mediaURLs = append(mediaURLs, uploadedMediaURLs...)

		importMarkdown, err := normalizeImportMarkdown(rewrittenMarkdown, coverURL)
		if err != nil {
			return result, fmt.Errorf("normalize markdown %q: %w", page.Slug, err)
		}

		_, err = i.pageService.PublishRevision(ctx, domainpage.PublishRevisionInput{
			PageID:      pageRecord.ID,
			Slug:        page.Slug,
			Title:       page.Title,
			Markdown:    importMarkdown,
			PublishedBy: i.publishedBy,
			KnownPages:  knownPages,
		})
		if err != nil {
			if errors.Is(err, domainpage.ErrRevisionConflict) {
				result.RevisionsSkipped++
				continue
			}

			return result, fmt.Errorf("publish revision for %q: %w", page.Slug, err)
		}

		result.RevisionsPublished++

		for _, mediaURL := range uniqueStrings(mediaURLs) {
			if err = i.pageService.AttachMediaURL(ctx, domainpage.MediaReferenceInput{
				PageID: pageRecord.ID,
				URL:    mediaURL,
			}); err != nil {
				return result, fmt.Errorf("attach media to %q: %w", page.Slug, err)
			}

			result.MediaAttached++
		}
	}

	return result, nil
}

func (i *Importer) ensurePage(ctx context.Context, slug, title string) (*domainpage.Page, bool, error) {
	normalizedSlug := domainpage.NormalizeSlug(slug, title)
	if normalizedSlug == "" {
		return nil, false, fmt.Errorf("%w: slug is required", domainpage.ErrInvalidInput)
	}

	pageRecord, err := i.pageService.GetPageBySlug(ctx, normalizedSlug)
	if err == nil {
		return pageRecord, false, nil
	}

	if !errors.Is(err, domainpage.ErrPageNotFound) {
		return nil, false, err
	}

	pageRecord, err = i.pageService.CreateStub(ctx, domainpage.CreateStubInput{
		Slug:  normalizedSlug,
		Title: title,
	})
	if err == nil {
		return pageRecord, true, nil
	}

	if !errors.Is(err, domainpage.ErrPageAlreadyExists) {
		return nil, false, err
	}

	pageRecord, err = i.pageService.GetPageBySlug(ctx, normalizedSlug)
	if err != nil {
		return nil, false, err
	}

	return pageRecord, false, nil
}

func loadVaultPages(vaultRoot string) ([]vaultPage, error) {
	pages := make([]vaultPage, 0)
	markdownPaths := make([]string, 0)

	err := filepath.WalkDir(vaultRoot, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}

		if entry.IsDir() {
			if shouldIgnoreVaultDirectory(entry.Name()) && path != vaultRoot {
				return filepath.SkipDir
			}

			return nil
		}

		if !entry.Type().IsRegular() || !strings.EqualFold(filepath.Ext(entry.Name()), ".md") {
			return nil
		}

		markdownPaths = append(markdownPaths, path)

		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("walk vault: %w", err)
	}

	for _, path := range markdownPaths {
		relativePath, err := filepath.Rel(vaultRoot, path)
		if err != nil {
			return nil, fmt.Errorf("rel markdown %s: %w", path, err)
		}

		raw, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read markdown %s: %w", path, err)
		}

		slug := strings.TrimSuffix(filepath.ToSlash(relativePath), filepath.Ext(relativePath))
		title := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))

		pages = append(pages, vaultPage{
			Title:    title,
			Slug:     markdown.NormalizeTarget(slug),
			Path:     filepath.ToSlash(relativePath),
			AbsPath:  path,
			Markdown: string(raw),
		})
	}

	russianCollator := collate.New(language.Russian)

	sort.Slice(pages, func(i, j int) bool {
		return russianCollator.CompareString(pages[i].Path, pages[j].Path) < 0
	})

	if len(pages) == 0 {
		return nil, fmt.Errorf("%w: vault contains no markdown files", domainpage.ErrInvalidInput)
	}

	return pages, nil
}

func shouldIgnoreVaultDirectory(name string) bool {
	if _, ok := ignoredVaultDirectories[name]; ok {
		return true
	}

	return strings.HasPrefix(strings.ToLower(name), "mdwiki-")
}

func addKnownPage(index map[string]markdown.Page, pages *[]markdown.Page, pageRecord *domainpage.Page) {
	if pageRecord == nil || strings.TrimSpace(pageRecord.Slug) == "" {
		return
	}

	key := markdown.NormalizeTarget(pageRecord.Slug)
	if _, exists := index[key]; exists {
		return
	}

	page := markdown.Page{
		Slug:  pageRecord.Slug,
		Title: pageRecord.Title,
	}

	index[key] = page
	*pages = append(*pages, page)
}

func sortKnownPages(pages []markdown.Page) {
	russianCollator := collate.New(language.Russian)

	sort.Slice(pages, func(i, j int) bool {
		return russianCollator.CompareString(pages[i].Slug, pages[j].Slug) < 0
	})
}

func firstPublishablePageSlug(pages []vaultPage) string {
	for _, page := range pages {
		if strings.TrimSpace(page.Markdown) != "" {
			return page.Slug
		}
	}

	if len(pages) == 0 {
		return ""
	}

	return pages[0].Slug
}

func linkTitle(link markdown.Link) string {
	if strings.TrimSpace(link.Title) != "" {
		return link.Title
	}

	target := markdown.NormalizeTarget(link.Target)

	parts := strings.Split(target, "/")
	if len(parts) == 0 {
		return target
	}

	return parts[len(parts)-1]
}

func (i *Importer) uploadOptionalCover(ctx context.Context, vaultRoot, coverPath, pageID string) (string, error) {
	if strings.TrimSpace(coverPath) == "" {
		return "", nil
	}

	resolvedPath, err := resolveVaultPath(vaultRoot, vaultRoot, coverPath)
	if err != nil {
		return "", err
	}

	if _, err = os.Stat(resolvedPath); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", nil
		}

		return "", err
	}

	return i.uploadMediaFile(ctx, resolvedPath, pageID)
}

func (i *Importer) uploadReferencedImages(
	ctx context.Context,
	vaultRoot string,
	pagePath string,
	pageID string,
	source string,
) (string, []string, error) {
	pageDirectory := filepath.Dir(pagePath)
	uploadedURLs := make([]string, 0)
	replacements := make(map[string]string)

	rewritten, err := rewriteWikiImageEmbeds(source, func(rawTarget string) (string, error) {
		target := normalizeImageTarget(rawTarget)
		if !isLocalImageTarget(target) {
			return "", nil
		}

		mediaURL, err := i.uploadImageTarget(ctx, vaultRoot, pageDirectory, target, pageID, replacements)
		if err != nil {
			return "", err
		}

		if mediaURL != "" {
			uploadedURLs = append(uploadedURLs, mediaURL)
		}

		return mediaURL, nil
	})
	if err != nil {
		return "", nil, err
	}

	rewritten, err = rewriteMarkdownImages(rewritten, func(rawTarget string) (string, error) {
		target := normalizeImageTarget(rawTarget)
		if !isLocalImageTarget(target) {
			return "", nil
		}

		mediaURL, err := i.uploadImageTarget(ctx, vaultRoot, pageDirectory, target, pageID, replacements)
		if err != nil {
			return "", err
		}

		if mediaURL != "" {
			uploadedURLs = append(uploadedURLs, mediaURL)
		}

		return mediaURL, nil
	})
	if err != nil {
		return "", nil, err
	}

	return rewritten, uniqueStrings(uploadedURLs), nil
}

func (i *Importer) uploadImageTarget(
	ctx context.Context,
	vaultRoot string,
	baseDirectory string,
	target string,
	pageID string,
	replacements map[string]string,
) (string, error) {
	if cached, ok := replacements[target]; ok {
		return cached, nil
	}

	resolvedPath, err := resolveVaultPath(vaultRoot, baseDirectory, target)
	if err != nil {
		return "", err
	}

	mediaURL, err := i.uploadMediaFile(ctx, resolvedPath, pageID)
	if err != nil {
		return "", err
	}

	replacements[target] = mediaURL

	return mediaURL, nil
}

func (i *Importer) uploadMediaFile(ctx context.Context, path, pageID string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read media %s: %w", path, err)
	}

	if len(data) > domainpage.MaxMediaSize {
		return "", fmt.Errorf("%w: %s", domainpage.ErrInvalidInput, domainpage.ErrMediaFileTooLarge)
	}

	contentType, ext, err := mediaContentType(path, data)
	if err != nil {
		return "", err
	}

	sum := sha256.Sum256(data)
	objectKey := fmt.Sprintf("%s/%s/%s%s", mediaKeyPrefix, pageID, hex.EncodeToString(sum[:])[:24], ext)

	if err = i.objectStore.Upload(ctx, objectKey, bytes.NewReader(data), int64(len(data)), contentType); err != nil {
		return "", err
	}

	return i.objectStore.URL(objectKey), nil
}

func mediaContentType(path string, data []byte) (string, string, error) {
	detected := http.DetectContentType(data)
	if ext, ok := domainpage.AllowedMediaContentTypes[detected]; ok {
		return detected, ext, nil
	}

	fileExt := strings.ToLower(filepath.Ext(path))
	if contentType, ok := domainpage.AllowedMediaExtensions[fileExt]; ok {
		return contentType, domainpage.AllowedMediaContentTypes[contentType], nil
	}

	if contentType := mime.TypeByExtension(fileExt); contentType != "" {
		if ext, ok := domainpage.AllowedMediaContentTypes[contentType]; ok {
			return contentType, ext, nil
		}
	}

	return "", "", fmt.Errorf("%w: %s", domainpage.ErrInvalidInput, domainpage.ErrMediaTypeNotAllowed)
}

func rewriteWikiImageEmbeds(source string, upload func(string) (string, error)) (string, error) {
	return rewriteMatches(source, wikiImageEmbedPattern, func(match []string) (string, bool, error) {
		rawTarget := match[1]

		target := normalizeImageTarget(rawTarget)
		if !isLocalImageTarget(target) {
			return "", false, nil
		}

		mediaURL, err := upload(rawTarget)
		if err != nil || mediaURL == "" {
			return "", false, err
		}

		return fmt.Sprintf("![%s](%s)", imageAlt(target), mediaURL), true, nil
	})
}

func rewriteMarkdownImages(source string, upload func(string) (string, error)) (string, error) {
	return rewriteMatches(source, markdownImageLinkPattern, func(match []string) (string, bool, error) {
		rawTarget := strings.TrimSpace(match[2])

		target := markdownImageTarget(rawTarget)
		if !isLocalImageTarget(target) {
			return "", false, nil
		}

		mediaURL, err := upload(target)
		if err != nil || mediaURL == "" {
			return "", false, err
		}

		return fmt.Sprintf("![%s](%s)", match[1], mediaURL), true, nil
	})
}

func rewriteMatches(
	source string,
	pattern *regexp.Regexp,
	replace func([]string) (replacement string, ok bool, err error),
) (string, error) {
	matches := pattern.FindAllStringSubmatchIndex(source, -1)
	if len(matches) == 0 {
		return source, nil
	}

	var builder strings.Builder

	last := 0

	for _, indexes := range matches {
		match := submatches(source, indexes)

		replacement, ok, err := replace(match)
		if err != nil {
			return "", err
		}

		if !ok {
			continue
		}

		builder.WriteString(source[last:indexes[0]])
		builder.WriteString(replacement)

		last = indexes[1]
	}

	if last == 0 {
		return source, nil
	}

	builder.WriteString(source[last:])

	return builder.String(), nil
}

func submatches(source string, indexes []int) []string {
	matches := make([]string, len(indexes)/2)
	for i := 0; i < len(indexes); i += 2 {
		if indexes[i] < 0 || indexes[i+1] < 0 {
			continue
		}

		matches[i/2] = source[indexes[i]:indexes[i+1]]
	}

	return matches
}

func normalizeImportMarkdown(source, coverURL string) (string, error) {
	metadata, body, err := splitFrontmatter(source)
	if err != nil {
		return "", err
	}

	facts := extractFactItems(body)
	cleanBody := stripFactLines(body)

	if len(metadata) == 0 && len(facts) == 0 && strings.TrimSpace(coverURL) == "" {
		return source, nil
	}

	if len(facts) > 0 {
		metadata = append(metadata, yaml.MapItem{
			Key:   "facts",
			Value: factMapSlice(facts),
		})
	}

	if strings.TrimSpace(coverURL) != "" {
		metadata = append(metadata, yaml.MapItem{
			Key:   "cover-image",
			Value: strings.TrimSpace(coverURL),
		})
	}

	var buffer bytes.Buffer
	buffer.WriteString("---\n")

	rawMetadata, err := yaml.Marshal(metadata)
	if err != nil {
		return "", fmt.Errorf("marshal frontmatter: %w", err)
	}

	buffer.Write(rawMetadata)
	buffer.WriteString("---\n")
	buffer.WriteString(strings.TrimLeft(cleanBody, "\n"))

	return buffer.String(), nil
}

func splitFrontmatter(source string) (yaml.MapSlice, string, error) {
	normalized := normalizeLineEndings(source)

	lines := strings.Split(normalized, "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return nil, normalized, nil
	}

	for index := 1; index < len(lines); index++ {
		trimmed := strings.TrimSpace(lines[index])
		if trimmed != "---" && trimmed != "..." {
			continue
		}

		var metadata yaml.MapSlice

		rawMetadata := strings.Join(lines[1:index], "\n")
		if strings.TrimSpace(rawMetadata) != "" {
			if err := yaml.Unmarshal([]byte(rawMetadata), &metadata); err != nil {
				return nil, "", fmt.Errorf("parse frontmatter: %w", err)
			}
		}

		return metadata, strings.Join(lines[index+1:], "\n"), nil
	}

	return nil, "", fmt.Errorf("%w: unterminated frontmatter", domainpage.ErrInvalidInput)
}

func extractFactItems(source string) []factItem {
	lines := strings.Split(normalizeLineEndings(source), "\n")
	items := make([]factItem, 0)

	for _, line := range lines {
		match := factLinePattern.FindStringSubmatch(line)
		if len(match) != 3 {
			continue
		}

		key := strings.TrimSpace(match[1])
		if key == "" {
			continue
		}

		items = append(items, factItem{
			Key:   key,
			Value: strings.TrimSpace(match[2]),
		})
	}

	return items
}

func stripFactLines(source string) string {
	lines := strings.Split(normalizeLineEndings(source), "\n")
	output := make([]string, 0, len(lines))

	for _, line := range lines {
		if factLinePattern.MatchString(line) {
			continue
		}

		output = append(output, line)
	}

	return strings.Join(output, "\n")
}

func factMapSlice(facts []factItem) yaml.MapSlice {
	items := make(yaml.MapSlice, 0, len(facts))
	for _, fact := range facts {
		items = append(items, yaml.MapItem{
			Key:   fact.Key,
			Value: fact.Value,
		})
	}

	return items
}

func normalizeLineEndings(source string) string {
	return strings.ReplaceAll(strings.ReplaceAll(source, "\r\n", "\n"), "\r", "\n")
}

func resolveVaultPath(vaultRoot, baseDirectory, rawTarget string) (string, error) {
	target := normalizeImageTarget(rawTarget)
	if target == "" {
		return "", fmt.Errorf("%w: media path is required", domainpage.ErrInvalidInput)
	}

	target = filepath.FromSlash(target)
	if strings.HasPrefix(target, string(filepath.Separator)) {
		target = strings.TrimLeft(target, string(filepath.Separator))
		baseDirectory = vaultRoot
	}

	candidate := target
	if !filepath.IsAbs(candidate) {
		candidate = filepath.Join(baseDirectory, candidate)
	}

	absolute, err := filepath.Abs(candidate)
	if err != nil {
		return "", fmt.Errorf("resolve media path: %w", err)
	}

	relative, err := filepath.Rel(vaultRoot, absolute)
	if err != nil {
		return "", fmt.Errorf("validate media path: %w", err)
	}

	if relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("%w: media path escapes vault", domainpage.ErrInvalidInput)
	}

	return absolute, nil
}

func markdownImageTarget(rawTarget string) string {
	target := strings.TrimSpace(rawTarget)
	if strings.HasPrefix(target, "<") {
		if end := strings.Index(target, ">"); end > 0 {
			return strings.TrimSpace(target[1:end])
		}
	}

	if before, _, ok := strings.Cut(target, " "); ok {
		if isImageTarget(before) {
			return before
		}
	}

	return target
}

func normalizeImageTarget(rawTarget string) string {
	target := strings.TrimSpace(rawTarget)
	if target == "" {
		return ""
	}

	if before, _, ok := strings.Cut(target, "|"); ok {
		target = before
	}

	if before, _, ok := strings.Cut(target, "#"); ok {
		target = before
	}

	if decoded, err := url.PathUnescape(target); err == nil {
		target = decoded
	}

	return strings.TrimSpace(strings.ReplaceAll(target, "\\", "/"))
}

func isLocalImageTarget(target string) bool {
	if target == "" || isRemoteTarget(target) {
		return false
	}

	return isImageTarget(target)
}

func isImageTarget(target string) bool {
	_, ok := domainpage.AllowedMediaExtensions[strings.ToLower(filepath.Ext(target))]

	return ok
}

func isRemoteTarget(target string) bool {
	parsed, err := url.Parse(strings.TrimSpace(target))
	if err != nil {
		return false
	}

	return parsed.Scheme == "http" || parsed.Scheme == "https" || parsed.Scheme == "data"
}

func imageAlt(target string) string {
	base := filepath.Base(strings.TrimSpace(target))

	ext := filepath.Ext(base)
	if ext != "" {
		base = strings.TrimSuffix(base, ext)
	}

	return base
}

func uniqueStrings(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	result := make([]string, 0, len(values))

	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}

		if _, exists := seen[value]; exists {
			continue
		}

		seen[value] = struct{}{}
		result = append(result, value)
	}

	return result
}

func writeImportResult(out io.Writer, result ImportResult) {
	fmt.Fprintf(out, "pages_seen\t%d\n", result.PagesSeen)
	fmt.Fprintf(out, "pages_created\t%d\n", result.PagesCreated)
	fmt.Fprintf(out, "pages_existing\t%d\n", result.PagesExisting)
	fmt.Fprintf(out, "stub_pages_created\t%d\n", result.StubPagesCreated)
	fmt.Fprintf(out, "revisions_published\t%d\n", result.RevisionsPublished)
	fmt.Fprintf(out, "revisions_skipped\t%d\n", result.RevisionsSkipped)
	fmt.Fprintf(out, "media_uploaded\t%d\n", result.MediaUploaded)
	fmt.Fprintf(out, "media_attached\t%d\n", result.MediaAttached)
}
