package repository

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	domaingraph "github.com/InsideGallery/fandom/internal/domain/graph"
	domainpage "github.com/InsideGallery/fandom/internal/domain/page"
	"github.com/InsideGallery/fandom/pkg/markdown"
	"github.com/InsideGallery/fandom/pkg/validate"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"github.com/InsideGallery/core/db/mongodb"
)

const (
	collectionPages            = "pages"
	indexPagesSlug             = "slug_1"
	indexPagesLangSlug         = "language_1_slug_1"
	indexPagesTranslationGroup = "translation_group_1_language_1"
	indexPagesText             = "pages_text_search"
	indexPagesCategories       = "categories_1"
	indexPagesRedirectTarget   = "redirect_target_1"
	indexPagesAliases          = "aliases_1"
	pageMediaURLsKey           = "media_urls"
	russianLocale              = "ru"
	textScoreKey               = "score"
	textIndexKeyType           = "text"
)

type Pages struct {
	db *mongodb.MongoClient
}

func NewPages(db *mongodb.MongoClient) *Pages {
	return &Pages{db: db}
}

func (s *Pages) EnsureIndexes(ctx context.Context) error {
	db, err := s.requireDB()
	if err != nil {
		return err
	}

	// Drop the old global slug_1 unique index if it exists (pre-language schema).
	// DropOne errors are intentionally ignored: the index may not exist yet.
	_, _ = db.Collection(collectionPages).Indexes().DropOne(ctx, indexPagesSlug)

	// Drop the old text index before recreating with the expanded search_text field.
	// MongoDB only allows one text index per collection and rejects a redefinition with the same name.
	_, _ = db.Collection(collectionPages).Indexes().DropOne(ctx, indexPagesText)

	_, err = db.Collection(collectionPages).Indexes().CreateMany(ctx, pagesIndexModels())

	return err
}

func (s *Pages) Create(ctx context.Context, page *domainpage.Page) error {
	if err := page.NormalizeForCreate(); err != nil {
		return err
	}

	db, err := s.requireDB()
	if err != nil {
		return err
	}

	err = db.InsertOne(ctx, collectionPages, page)
	if mongo.IsDuplicateKeyError(err) {
		return domainpage.ErrPageAlreadyExists
	}

	if err != nil {
		return fmt.Errorf("create page: %w", err)
	}

	return nil
}

func (s *Pages) GetByID(ctx context.Context, id string) (*domainpage.Page, error) {
	pageID, err := validatePageID(id)
	if err != nil {
		return nil, err
	}

	db, err := s.requireDB()
	if err != nil {
		return nil, err
	}

	page := new(domainpage.Page)

	err = db.FindOne(ctx, collectionPages, page, bson.D{{Key: "_id", Value: pageID}})
	if err == mongo.ErrNoDocuments {
		return nil, domainpage.ErrPageNotFound
	}

	if err != nil {
		return nil, fmt.Errorf("get page by id: %w", err)
	}

	return page, nil
}

func (s *Pages) GetBySlug(ctx context.Context, slug string) (*domainpage.Page, error) {
	normalizedSlug, err := validatePageSlug(slug)
	if err != nil {
		return nil, err
	}

	db, err := s.requireDB()
	if err != nil {
		return nil, err
	}

	page := new(domainpage.Page)

	err = db.FindOne(ctx, collectionPages, page, bson.D{{Key: "slug", Value: normalizedSlug}})
	if err == mongo.ErrNoDocuments {
		return nil, domainpage.ErrPageNotFound
	}

	if err != nil {
		return nil, fmt.Errorf("get page by slug: %w", err)
	}

	return page, nil
}

// GetBySlugOrAlias looks up a page by exact slug first, then by aliases array.
func (s *Pages) GetBySlugOrAlias(ctx context.Context, slug string) (*domainpage.Page, error) {
	normalizedSlug, err := validatePageSlug(slug)
	if err != nil {
		return nil, err
	}

	db, err := s.requireDB()
	if err != nil {
		return nil, err
	}

	page := new(domainpage.Page)

	err = db.FindOne(ctx, collectionPages, page, bson.D{{Key: "slug", Value: normalizedSlug}})
	if err == nil {
		return page, nil
	}

	if err != mongo.ErrNoDocuments {
		return nil, fmt.Errorf("get page by slug: %w", err)
	}

	page = new(domainpage.Page)

	err = db.FindOne(ctx, collectionPages, page, bson.D{{Key: "aliases", Value: normalizedSlug}})
	if err == mongo.ErrNoDocuments {
		return nil, domainpage.ErrPageNotFound
	}

	if err != nil {
		return nil, fmt.Errorf("get page by alias: %w", err)
	}

	return page, nil
}

// GetByLangSlug returns the page with the given language and slug. No cross-language fallback.
func (s *Pages) GetByLangSlug(ctx context.Context, lang, slug string) (*domainpage.Page, error) {
	normalizedSlug, err := validatePageSlug(slug)
	if err != nil {
		return nil, err
	}

	db, err := s.requireDB()
	if err != nil {
		return nil, err
	}

	page := new(domainpage.Page)

	err = db.FindOne(ctx, collectionPages, page, bson.D{
		{Key: "language", Value: lang},
		{Key: "slug", Value: normalizedSlug},
	})
	if err == mongo.ErrNoDocuments {
		return nil, domainpage.ErrPageNotFound
	}

	if err != nil {
		return nil, fmt.Errorf("get page by lang+slug: %w", err)
	}

	return page, nil
}

// GetByLangSlugOrAlias returns a page matching language+slug or language+alias. No cross-language fallback.
func (s *Pages) GetByLangSlugOrAlias(ctx context.Context, lang, slug string) (*domainpage.Page, error) {
	normalizedSlug, err := validatePageSlug(slug)
	if err != nil {
		return nil, err
	}

	db, err := s.requireDB()
	if err != nil {
		return nil, err
	}

	page := new(domainpage.Page)

	err = db.FindOne(ctx, collectionPages, page, bson.D{
		{Key: "language", Value: lang},
		{Key: "slug", Value: normalizedSlug},
	})
	if err == nil {
		return page, nil
	}

	if err != mongo.ErrNoDocuments {
		return nil, fmt.Errorf("get page by lang+slug: %w", err)
	}

	page = new(domainpage.Page)

	err = db.FindOne(ctx, collectionPages, page, bson.D{
		{Key: "language", Value: lang},
		{Key: "aliases", Value: normalizedSlug},
	})
	if err == mongo.ErrNoDocuments {
		return nil, domainpage.ErrPageNotFound
	}

	if err != nil {
		return nil, fmt.Errorf("get page by lang+alias: %w", err)
	}

	return page, nil
}

// ListByTranslationGroup returns all pages sharing a translation group across all languages.
func (s *Pages) ListByTranslationGroup(ctx context.Context, translationGroup string) ([]*domainpage.Page, error) {
	group := strings.TrimSpace(translationGroup)
	if group == "" {
		return nil, fmt.Errorf("%w: translation_group is required", domainpage.ErrInvalidInput)
	}

	db, err := s.requireDB()
	if err != nil {
		return nil, err
	}

	results, err := db.Find(
		ctx,
		collectionPages,
		new(domainpage.Page),
		bson.D{{Key: "translation_group", Value: group}},
		options.Find().SetLimit(int64(len(domainpage.SupportedLanguages)+1)),
	)
	if err != nil {
		return nil, fmt.Errorf("list by translation group: %w", err)
	}

	return decodePages(results), nil
}

func (s *Pages) List(ctx context.Context, cursor domainpage.Cursor) ([]*domainpage.Page, error) {
	filter, findOptions, err := pageListQuery(cursor)
	if err != nil {
		return nil, err
	}

	db, err := s.requireDB()
	if err != nil {
		return nil, err
	}

	results, err := db.Find(ctx, collectionPages, new(domainpage.Page), filter, findOptions)
	if err != nil {
		return nil, fmt.Errorf("list pages: %w", err)
	}

	return decodePages(results), nil
}

func (s *Pages) Search(ctx context.Context, query string, cursor domainpage.Cursor) ([]*domainpage.Page, error) {
	filter, findOptions, err := pageSearchQuery(query, cursor)
	if err != nil {
		return nil, err
	}

	db, err := s.requireDB()
	if err != nil {
		return nil, err
	}

	results, err := db.Find(ctx, collectionPages, new(domainpage.Page), filter, findOptions)
	if err != nil {
		return nil, fmt.Errorf("search pages: %w", err)
	}

	return decodePages(results), nil
}

// pageLinksProjection is the bson-tagged repository-local struct for decoding the outbound links aggregation.
type pageLinksProjection struct {
	ID              string           `bson:"_id"`
	Slug            string           `bson:"slug"`
	Title           string           `bson:"title"`
	CurrentRevision string           `bson:"current_revision,omitempty"`
	Links           []pageLinkRecord `bson:"links"`
	Categories      []string         `bson:"categories,omitempty"`
}

// pageLinkRecord is the bson-tagged shape of a single link sub-document in a page revision.
// Field names match what mongo-driver v1 stored from pkg/markdown.Link (lowercase field names, no omitempty).
type pageLinkRecord struct {
	Target   string `bson:"target"`
	Label    string `bson:"label"`
	Slug     string `bson:"slug"`
	Title    string `bson:"title"`
	Href     string `bson:"href"`
	Heading  string `bson:"heading"`
	Resolved bool   `bson:"resolved"`
}

// ListOutboundLinks returns outbound link data for all pages.
// lang filters to a single content language; an empty string returns all languages.
func (s *Pages) ListOutboundLinks(ctx context.Context, lang string) ([]domaingraph.PageLinks, error) {
	db, err := s.requireDB()
	if err != nil {
		return nil, err
	}

	results, err := db.Aggregate(
		ctx,
		collectionPages,
		new(pageLinksProjection),
		pageOutboundLinksPipeline(lang),
		options.Aggregate().SetCollation(pageRussianCollation()),
	)
	if err != nil {
		return nil, fmt.Errorf("list page outbound links: %w", err)
	}

	return decodePageLinks(results), nil
}

func (s *Pages) AddMediaURL(ctx context.Context, pageID, mediaURL string) error {
	return s.updateMediaURL(ctx, pageID, mediaURL, "$addToSet")
}

func (s *Pages) RemoveMediaURL(ctx context.Context, pageID, mediaURL string) error {
	return s.updateMediaURL(ctx, pageID, mediaURL, "$pull")
}

func pagesIndexModels() []mongo.IndexModel {
	return []mongo.IndexModel{
		pagesLangSlugIndexModel(),
		pagesTranslationGroupIndexModel(),
		pagesTextIndexModel(),
		pagesCategoriesIndexModel(),
		pagesRedirectTargetIndexModel(),
		pagesAliasesIndexModel(),
	}
}

func pagesRedirectTargetIndexModel() mongo.IndexModel {
	return mongo.IndexModel{
		Keys: bson.D{{Key: "redirect_target", Value: 1}},
		Options: options.Index().
			SetName(indexPagesRedirectTarget).
			SetPartialFilterExpression(bson.D{{Key: "redirect_target", Value: bson.D{{Key: "$exists", Value: true}}}}),
	}
}

// pagesAliasesIndexModel creates a sparse multikey index on aliases.
// Intentionally non-unique: duplicate aliases across pages are allowed so that
// concurrent proposals do not fail at the DB layer. GetBySlugOrAlias returns the
// first match, so unique enforcement belongs at the application layer if needed.
func pagesAliasesIndexModel() mongo.IndexModel {
	return mongo.IndexModel{
		Keys:    bson.D{{Key: "aliases", Value: 1}},
		Options: options.Index().SetName(indexPagesAliases).SetSparse(true),
	}
}

// pagesLangSlugIndexModel creates a compound unique index on {language, slug}.
// Slug uniqueness is now scoped per language (ADR-0003).
func pagesLangSlugIndexModel() mongo.IndexModel {
	return mongo.IndexModel{
		Keys: bson.D{
			{Key: "language", Value: 1},
			{Key: "slug", Value: 1},
		},
		Options: options.Index().
			SetName(indexPagesLangSlug).
			SetUnique(true),
	}
}

// pagesTranslationGroupIndexModel creates a sparse compound index on {translation_group, language}.
func pagesTranslationGroupIndexModel() mongo.IndexModel {
	return mongo.IndexModel{
		Keys: bson.D{
			{Key: "translation_group", Value: 1},
			{Key: "language", Value: 1},
		},
		Options: options.Index().
			SetName(indexPagesTranslationGroup).
			SetSparse(true),
	}
}

func pagesTextIndexModel() mongo.IndexModel {
	return mongo.IndexModel{
		Keys: bson.D{
			{Key: "title", Value: textIndexKeyType},
			{Key: "slug", Value: textIndexKeyType},
			{Key: "search_text", Value: textIndexKeyType},
		},
		Options: options.Index().
			SetName(indexPagesText).
			SetWeights(bson.D{
				{Key: "title", Value: 10},
				{Key: "slug", Value: 5},
			}),
	}
}

func pagesCategoriesIndexModel() mongo.IndexModel {
	return mongo.IndexModel{
		Keys:    bson.D{{Key: "categories", Value: 1}},
		Options: options.Index().SetName(indexPagesCategories),
	}
}

func (s *Pages) ListByCategory(ctx context.Context, name string, cursor domainpage.Cursor) ([]*domainpage.Page, error) {
	filter, findOptions, err := pageCategoryQuery(name, cursor)
	if err != nil {
		return nil, err
	}

	db, err := s.requireDB()
	if err != nil {
		return nil, err
	}

	results, err := db.Find(ctx, collectionPages, new(domainpage.Page), filter, findOptions)
	if err != nil {
		return nil, fmt.Errorf("list pages by category: %w", err)
	}

	return decodePages(results), nil
}

func (s *Pages) ListCategories(ctx context.Context, lang string) ([]domainpage.CategoryCount, error) {
	db, err := s.requireDB()
	if err != nil {
		return nil, err
	}

	results, err := db.Aggregate(
		ctx,
		collectionPages,
		new(domainpage.CategoryCount),
		pagesCategoriesAggregationPipeline(lang),
		options.Aggregate().SetCollation(pageRussianCollation()),
	)
	if err != nil {
		return nil, fmt.Errorf("list categories: %w", err)
	}

	return decodeCategoryCounts(results), nil
}

// RandomPage returns one random published page via MongoDB $sample.
// lang filters by content language; category optionally filters by category name.
// Returns ErrPageNotFound when no matching published page exists.
func (s *Pages) RandomPage(ctx context.Context, lang, category string) (*domainpage.Page, error) {
	db, err := s.requireDB()
	if err != nil {
		return nil, err
	}

	results, err := db.Aggregate(
		ctx,
		collectionPages,
		new(domainpage.Page),
		pageRandomPipeline(lang, category),
	)
	if err != nil {
		return nil, fmt.Errorf("random page: %w", err)
	}

	pages := decodePages(results)
	if len(pages) == 0 {
		return nil, domainpage.ErrPageNotFound
	}

	return pages[0], nil
}

func pageRandomPipeline(lang, category string) mongo.Pipeline {
	pipeline := mongo.Pipeline{
		{{Key: "$match", Value: bson.D{
			{Key: "current_revision", Value: bson.D{
				{Key: "$exists", Value: true},
				{Key: "$ne", Value: ""},
			}},
		}}},
	}

	if lang != "" {
		pipeline = append(pipeline, bson.D{{Key: "$match", Value: bson.D{{Key: "language", Value: lang}}}})
	}

	if category != "" {
		pipeline = append(pipeline, bson.D{{Key: "$match", Value: bson.D{{Key: "categories", Value: category}}}})
	}

	pipeline = append(pipeline, bson.D{{Key: "$sample", Value: bson.D{{Key: "size", Value: 1}}}})

	return pipeline
}

func pageListQuery(cursor domainpage.Cursor) (bson.M, *options.FindOptions, error) {
	normalizedCursor, err := normalizeRepositoryCursor(cursor)
	if err != nil {
		return nil, nil, err
	}

	filter := bson.M{}
	if normalizedCursor.LastID != "" {
		filter["_id"] = bson.M{"$gt": normalizedCursor.LastID}
	}

	if normalizedCursor.Language != "" {
		filter["language"] = normalizedCursor.Language
	}

	if normalizedCursor.Prefix != "" {
		filter["title"] = bson.M{
			"$regex":   "^" + regexp.QuoteMeta(normalizedCursor.Prefix),
			"$options": "i",
		}
	}

	return filter, pageFindOptions(normalizedCursor), nil
}

func pageSearchQuery(query string, cursor domainpage.Cursor) (bson.M, *options.FindOptions, error) {
	normalizedQuery := strings.TrimSpace(query)
	if normalizedQuery == "" {
		return nil, nil, fmt.Errorf("%w: query is required", domainpage.ErrInvalidInput)
	}

	if err := validate.MongoStringValue(normalizedQuery, domainpage.SearchMaxLength); err != nil {
		return nil, nil, fmt.Errorf("%w: query: %w", domainpage.ErrInvalidInput, err)
	}

	normalizedCursor, err := normalizeRepositoryCursor(cursor)
	if err != nil {
		return nil, nil, err
	}

	must := bson.A{bson.M{"$text": bson.M{"$search": normalizedQuery}}}

	if normalizedCursor.Language != "" {
		must = append(must, bson.M{"language": normalizedCursor.Language})
	}

	if normalizedCursor.LastID != "" {
		must = append(must, bson.M{"_id": bson.M{"$gt": normalizedCursor.LastID}})
	}

	if len(must) == 1 {
		return bson.M{"$text": bson.M{"$search": normalizedQuery}}, pageTextSearchFindOptions(normalizedCursor), nil
	}

	return bson.M{"$and": must}, pageTextSearchFindOptions(normalizedCursor), nil
}

func pageFindOptions(cursor domainpage.Cursor) *options.FindOptions {
	return options.Find().
		SetLimit(int64(cursor.Limit)).
		SetSort(bson.D{
			{Key: "title", Value: 1},
			{Key: "_id", Value: 1},
		}).
		SetCollation(pageRussianCollation())
}

func pageTextSearchFindOptions(cursor domainpage.Cursor) *options.FindOptions {
	scoreMeta := bson.M{"$meta": "textScore"}

	return options.Find().
		SetLimit(int64(cursor.Limit)).
		SetProjection(bson.M{textScoreKey: scoreMeta}).
		SetSort(bson.D{
			{Key: textScoreKey, Value: scoreMeta},
			{Key: "title", Value: 1},
			{Key: "_id", Value: 1},
		})
}

func pageOutboundLinksPipeline(lang string) mongo.Pipeline {
	pipeline := mongo.Pipeline{}

	if lang != "" {
		pipeline = append(pipeline, bson.D{{Key: "$match", Value: bson.D{{Key: "language", Value: lang}}}})
	}

	pipeline = append(
		pipeline,
		bson.D{{
			Key: "$lookup",
			Value: bson.D{
				{Key: "from", Value: collectionPageRevisions},
				{Key: "localField", Value: "current_revision"},
				{Key: "foreignField", Value: "_id"},
				{Key: "as", Value: "revision"},
			},
		}},
		bson.D{{
			Key: "$unwind",
			Value: bson.D{
				{Key: "path", Value: "$revision"},
				{Key: "preserveNullAndEmptyArrays", Value: true},
			},
		}},
		bson.D{{
			Key: "$project",
			Value: bson.D{
				{Key: "_id", Value: 1},
				{Key: "slug", Value: 1},
				{Key: "title", Value: 1},
				{Key: "current_revision", Value: 1},
				{Key: "categories", Value: 1},
				{Key: "links", Value: bson.D{{Key: "$ifNull", Value: bson.A{"$revision.links", bson.A{}}}}},
			},
		}},
		bson.D{{
			Key: "$sort",
			Value: bson.D{
				{Key: "title", Value: 1},
				{Key: "_id", Value: 1},
			},
		}},
	)

	return pipeline
}

func pageCategoryQuery(name string, cursor domainpage.Cursor) (bson.M, *options.FindOptions, error) {
	normalizedName := strings.TrimSpace(name)
	if normalizedName == "" {
		return nil, nil, fmt.Errorf("%w: category name is required", domainpage.ErrInvalidInput)
	}

	normalizedCursor, err := normalizeRepositoryCursor(cursor)
	if err != nil {
		return nil, nil, err
	}

	filter := bson.M{"categories": normalizedName}
	if normalizedCursor.LastID != "" {
		filter["_id"] = bson.M{"$gt": normalizedCursor.LastID}
	}

	return filter, pageFindOptions(normalizedCursor), nil
}

func pagesCategoriesAggregationPipeline(lang string) mongo.Pipeline {
	pipeline := mongo.Pipeline{}

	if lang != "" {
		pipeline = append(pipeline, bson.D{{Key: "$match", Value: bson.D{{Key: "language", Value: lang}}}})
	}

	pipeline = append(
		pipeline,
		bson.D{{Key: "$unwind", Value: "$categories"}},
		bson.D{{Key: "$group", Value: bson.D{
			{Key: "_id", Value: "$categories"},
			{Key: "count", Value: bson.D{{Key: "$sum", Value: 1}}},
		}}},
		bson.D{{Key: "$sort", Value: bson.D{{Key: "_id", Value: 1}}}},
	)

	return pipeline
}

func decodeCategoryCounts(results []interface{}) []domainpage.CategoryCount {
	counts := make([]domainpage.CategoryCount, 0, len(results))
	for _, item := range results {
		count, ok := item.(domainpage.CategoryCount)
		if !ok {
			continue
		}

		counts = append(counts, count)
	}

	return counts
}

func pageRussianCollation() *options.Collation {
	return &options.Collation{
		Locale:   russianLocale,
		Strength: 2,
	}
}

func decodePages(results []interface{}) []*domainpage.Page {
	pages := make([]*domainpage.Page, 0, len(results))
	for _, item := range results {
		page, ok := item.(domainpage.Page)
		if !ok {
			continue
		}

		pageCopy := page
		pages = append(pages, &pageCopy)
	}

	return pages
}

func decodePageLinks(results []interface{}) []domaingraph.PageLinks {
	pageLinks := make([]domaingraph.PageLinks, 0, len(results))
	for _, item := range results {
		proj, ok := item.(pageLinksProjection)
		if !ok {
			continue
		}

		links := make([]markdown.Link, 0, len(proj.Links))
		for _, l := range proj.Links {
			links = append(links, markdown.Link{
				Target:   l.Target,
				Label:    l.Label,
				Slug:     l.Slug,
				Title:    l.Title,
				Href:     l.Href,
				Heading:  l.Heading,
				Resolved: l.Resolved,
			})
		}

		pageLinks = append(pageLinks, domaingraph.PageLinks{
			ID:              proj.ID,
			Slug:            proj.Slug,
			Title:           proj.Title,
			CurrentRevision: proj.CurrentRevision,
			Links:           links,
			Categories:      proj.Categories,
		})
	}

	return pageLinks
}

func (s *Pages) requireDB() (*mongodb.MongoClient, error) {
	if s == nil || s.db == nil {
		return nil, fmt.Errorf("%w: mongodb client is required", domainpage.ErrInvalidInput)
	}

	return s.db, nil
}

// CountPublished returns the number of pages that have a published revision (current_revision non-empty).
func (s *Pages) CountPublished(ctx context.Context) (int64, error) {
	db, err := s.requireDB()
	if err != nil {
		return 0, err
	}

	count, err := db.CountDocuments(ctx, collectionPages, bson.D{
		{Key: "current_revision", Value: bson.D{{Key: "$exists", Value: true}}},
		{Key: "current_revision", Value: bson.D{{Key: "$ne", Value: ""}}},
	})
	if err != nil {
		return 0, fmt.Errorf("count published pages: %w", err)
	}

	return count, nil
}

// CountStubs returns the number of pages that have no published revision.
func (s *Pages) CountStubs(ctx context.Context) (int64, error) {
	db, err := s.requireDB()
	if err != nil {
		return 0, err
	}

	count, err := db.CountDocuments(ctx, collectionPages, bson.D{
		{Key: "$or", Value: bson.A{
			bson.D{{Key: "current_revision", Value: bson.D{{Key: "$exists", Value: false}}}},
			bson.D{{Key: "current_revision", Value: ""}},
		}},
	})
	if err != nil {
		return 0, fmt.Errorf("count stub pages: %w", err)
	}

	return count, nil
}

// imagesCountProjection is used internally to decode the total image count aggregation.
type imagesCountProjection struct {
	Total int64 `bson:"total"`
}

// CountImages returns the total number of image URLs stored across all pages.
func (s *Pages) CountImages(ctx context.Context) (int64, error) {
	db, err := s.requireDB()
	if err != nil {
		return 0, err
	}

	pipeline := mongo.Pipeline{
		{{Key: "$project", Value: bson.D{
			{Key: "size", Value: bson.D{{Key: "$size", Value: bson.D{{Key: "$ifNull", Value: bson.A{"$media_urls", bson.A{}}}}}}},
		}}},
		{{Key: "$group", Value: bson.D{
			{Key: "_id", Value: nil},
			{Key: "total", Value: bson.D{{Key: "$sum", Value: "$size"}}},
		}}},
	}

	results, err := db.Aggregate(ctx, collectionPages, new(imagesCountProjection), pipeline)
	if err != nil {
		return 0, fmt.Errorf("count images: %w", err)
	}

	if len(results) == 0 {
		return 0, nil
	}

	proj, ok := results[0].(imagesCountProjection)
	if !ok {
		return 0, nil
	}

	return proj.Total, nil
}

func (s *Pages) updateMediaURL(ctx context.Context, pageID, mediaURL, operator string) error {
	normalizedPageID, normalizedMediaURL, err := validateMediaReference(pageID, mediaURL)
	if err != nil {
		return err
	}

	db, err := s.requireDB()
	if err != nil {
		return err
	}

	result, err := db.Collection(collectionPages).UpdateOne(
		ctx,
		bson.D{{Key: "_id", Value: normalizedPageID}},
		bson.D{{Key: operator, Value: bson.D{{Key: pageMediaURLsKey, Value: normalizedMediaURL}}}},
	)
	if err != nil {
		return fmt.Errorf("update page media urls: %w", err)
	}

	if result.MatchedCount == 0 {
		return domainpage.ErrPageNotFound
	}

	return nil
}

func validatePageSlug(slug string) (string, error) {
	normalizedSlug := domainpage.NormalizeSlug(slug, "")
	if normalizedSlug == "" {
		return "", fmt.Errorf("%w: slug is required", domainpage.ErrInvalidInput)
	}

	if err := validate.MongoStringValue(normalizedSlug, domainpage.SlugMaxLength); err != nil {
		return "", fmt.Errorf("%w: slug: %w", domainpage.ErrInvalidInput, err)
	}

	return normalizedSlug, nil
}

func validatePageID(id string) (string, error) {
	pageID := strings.TrimSpace(id)
	if err := validate.MongoID(pageID); err != nil {
		return "", fmt.Errorf("%w: page id: %w", domainpage.ErrInvalidInput, err)
	}

	return pageID, nil
}

func validateMediaReference(pageID, mediaURL string) (string, string, error) {
	normalizedPageID, err := validatePageID(pageID)
	if err != nil {
		return "", "", err
	}

	normalizedMediaURL, err := validateMediaURL(mediaURL)
	if err != nil {
		return "", "", err
	}

	return normalizedPageID, normalizedMediaURL, nil
}

func validateMediaURL(mediaURL string) (string, error) {
	normalizedMediaURL := strings.TrimSpace(mediaURL)
	if normalizedMediaURL == "" {
		return "", fmt.Errorf("%w: media url is required", domainpage.ErrInvalidInput)
	}

	if err := validate.MongoStringValue(normalizedMediaURL, domainpage.MediaURLMaxLength); err != nil {
		return "", fmt.Errorf("%w: media url: %w", domainpage.ErrInvalidInput, err)
	}

	return normalizedMediaURL, nil
}

func normalizeRepositoryCursor(cursor domainpage.Cursor) (domainpage.Cursor, error) {
	limit := cursor.Limit
	if limit <= 0 {
		return domainpage.Cursor{}, fmt.Errorf("%w: limit must be greater than zero", domainpage.ErrInvalidInput)
	}

	if limit > domainpage.MaxListLimit {
		limit = domainpage.MaxListLimit
	}

	lastID := strings.TrimSpace(cursor.LastID)
	if lastID != "" {
		if err := validate.MongoID(lastID); err != nil {
			return domainpage.Cursor{}, fmt.Errorf("%w: last_id: %w", domainpage.ErrInvalidInput, err)
		}
	}

	return domainpage.Cursor{
		LastID:   lastID,
		Limit:    limit,
		Language: cursor.Language,
		Prefix:   strings.TrimSpace(cursor.Prefix),
	}, nil
}
