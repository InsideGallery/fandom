package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	domainpage "github.com/InsideGallery/fandom/internal/domain/page"
	"github.com/InsideGallery/fandom/pkg/validate"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"github.com/InsideGallery/core/db/mongodb"
)

const (
	collectionPageRevisions             = "page_revisions"
	indexPageRevisionsPageIDID          = "page_id_1__id_1"
	indexPageRevisionsPublished         = "page_id_1_published_at_-1"
	indexPageRevisionsPublishedAtGlobal = "published_at_-1"
	revisionMediaURLsKey                = "media_urls"
)

type Revisions struct {
	db *mongodb.MongoClient
}

func NewRevisions(db *mongodb.MongoClient) *Revisions {
	return &Revisions{db: db}
}

func (s *Revisions) EnsureIndexes(ctx context.Context) error {
	db, err := s.requireDB()
	if err != nil {
		return err
	}

	_, err = db.Collection(collectionPageRevisions).Indexes().CreateMany(ctx, revisionIndexModels())

	return err
}

func (s *Revisions) GetByID(ctx context.Context, id string) (*domainpage.PageRevision, error) {
	revisionID, err := validateRevisionID(id)
	if err != nil {
		return nil, err
	}

	db, err := s.requireDB()
	if err != nil {
		return nil, err
	}

	revision := new(domainpage.PageRevision)

	err = db.FindOne(ctx, collectionPageRevisions, revision, bson.D{{Key: "_id", Value: revisionID}})
	if err == mongo.ErrNoDocuments {
		return nil, domainpage.ErrRevisionNotFound
	}

	if err != nil {
		return nil, fmt.Errorf("get page revision by id: %w", err)
	}

	return revision, nil
}

func (s *Revisions) ListByPage(ctx context.Context, pageID string, cursor domainpage.Cursor) ([]*domainpage.PageRevision, error) {
	normalizedPageID := strings.TrimSpace(pageID)
	if err := validate.MongoID(normalizedPageID); err != nil {
		return nil, fmt.Errorf("%w: page id: %w", domainpage.ErrInvalidInput, err)
	}

	normalizedCursor, err := normalizeRepositoryCursor(cursor)
	if err != nil {
		return nil, err
	}

	db, err := s.requireDB()
	if err != nil {
		return nil, err
	}

	filter := bson.M{"page_id": normalizedPageID}
	if normalizedCursor.LastID != "" {
		filter["_id"] = bson.M{"$gt": normalizedCursor.LastID}
	}

	findOptions := options.Find().
		SetLimit(int64(normalizedCursor.Limit)).
		SetSort(bson.D{{Key: "_id", Value: 1}})

	results, err := db.Find(ctx, collectionPageRevisions, new(domainpage.PageRevision), filter, findOptions)
	if err != nil {
		return nil, fmt.Errorf("list page revisions: %w", err)
	}

	revisions := make([]*domainpage.PageRevision, 0, len(results))
	for _, item := range results {
		revision, ok := item.(domainpage.PageRevision)
		if !ok {
			continue
		}

		revisionCopy := revision
		revisions = append(revisions, &revisionCopy)
	}

	return revisions, nil
}

func (s *Revisions) PublishRevision(
	ctx context.Context,
	revision *domainpage.PageRevision,
	expectedCurrentRevision string,
) error {
	if revision == nil {
		return fmt.Errorf("%w: revision is required", domainpage.ErrInvalidInput)
	}

	expectedCurrentRevision = strings.TrimSpace(expectedCurrentRevision)
	if expectedCurrentRevision != "" {
		if err := validate.MongoID(expectedCurrentRevision); err != nil {
			return fmt.Errorf("%w: expected_current_revision: %w", domainpage.ErrInvalidInput, err)
		}
	}

	if err := normalizeRevisionForPublish(revision); err != nil {
		return err
	}

	if revision.BaseRevision != expectedCurrentRevision {
		return fmt.Errorf("%w: base_revision must match expected current revision", domainpage.ErrInvalidInput)
	}

	if err := revision.Validate(); err != nil {
		return fmt.Errorf("%w: revision: %w", domainpage.ErrInvalidInput, err)
	}

	db, err := s.requireDB()
	if err != nil {
		return err
	}

	// publish performs the two writes (append the revision + compare-and-set the
	// page's current_revision). The page advance is an atomic FindOneAndUpdate, so it
	// is safe with or without an enclosing transaction.
	publish := func(opCtx context.Context) error {
		if insertErr := db.InsertOne(opCtx, collectionPageRevisions, revision); insertErr != nil {
			if mongo.IsDuplicateKeyError(insertErr) {
				return domainpage.ErrRevisionAlreadyExists
			}

			return fmt.Errorf("insert page revision: %w", insertErr)
		}

		update := revisionPageUpdate(revision)
		opts := options.FindOneAndUpdate().SetReturnDocument(options.After)
		updatedPage := new(domainpage.Page)
		pages := db.Collection(collectionPages)

		updateErr := pages.FindOneAndUpdate(
			opCtx,
			revisionPublishFilter(revision.PageID, expectedCurrentRevision),
			update,
			opts,
		).Decode(updatedPage)
		if updateErr == nil {
			return nil
		}

		if !errors.Is(updateErr, mongo.ErrNoDocuments) {
			return fmt.Errorf("advance page current revision: %w", updateErr)
		}

		count, countErr := db.Collection(collectionPages).
			CountDocuments(opCtx, bson.D{{Key: "_id", Value: revision.PageID}})
		if countErr != nil {
			return fmt.Errorf("check page existence after revision conflict: %w", countErr)
		}

		if count == 0 {
			return domainpage.ErrPageNotFound
		}

		return domainpage.ErrRevisionConflict
	}

	session, err := db.StartSession()
	if err != nil {
		return fmt.Errorf("start page revision publish session: %w", err)
	}
	defer session.EndSession(ctx)

	_, txErr := session.WithTransaction(ctx, func(sessionCtx mongo.SessionContext) (interface{}, error) {
		return nil, publish(sessionCtx)
	})
	if txErr == nil {
		return nil
	}

	// A standalone MongoDB (e.g. local Podman dev) rejects multi-document
	// transactions; fall back to a non-transactional publish. Production runs a
	// replica set and takes the transactional path above. Genuine outcomes
	// (conflict/not-found/duplicate) are returned as-is, never retried here.
	if isTransactionsUnsupported(txErr) {
		return publish(ctx)
	}

	return txErr
}

// isTransactionsUnsupported reports whether err is the server's "transactions
// require a replica set" rejection, raised when running against a standalone mongod.
func isTransactionsUnsupported(err error) bool {
	if err == nil {
		return false
	}

	msg := err.Error()

	return strings.Contains(msg, "Transaction numbers are only allowed") ||
		strings.Contains(msg, "replica set member or mongos") ||
		strings.Contains(msg, "Transactions are not supported")
}

func (s *Revisions) ListRecent(ctx context.Context, cursor domainpage.RecentCursor) ([]*domainpage.PageRevision, error) {
	if cursor.Limit <= 0 {
		return nil, fmt.Errorf("%w: limit must be positive", domainpage.ErrInvalidInput)
	}

	db, err := s.requireDB()
	if err != nil {
		return nil, err
	}

	filter := listRecentFilter(cursor)

	findOptions := options.Find().
		SetLimit(int64(cursor.Limit)).
		SetSort(bson.D{{Key: "published_at", Value: -1}})

	results, err := db.Find(ctx, collectionPageRevisions, new(domainpage.PageRevision), filter, findOptions)
	if err != nil {
		return nil, fmt.Errorf("list recent revisions: %w", err)
	}

	revisions := make([]*domainpage.PageRevision, 0, len(results))
	for _, item := range results {
		revision, ok := item.(domainpage.PageRevision)
		if !ok {
			continue
		}

		revisionCopy := revision
		revisions = append(revisions, &revisionCopy)
	}

	return revisions, nil
}

// CountRevisions returns the total number of page revisions.
func (s *Revisions) CountRevisions(ctx context.Context) (int64, error) {
	db, err := s.requireDB()
	if err != nil {
		return 0, err
	}

	count, err := db.CountDocuments(ctx, collectionPageRevisions, bson.D{})
	if err != nil {
		return 0, fmt.Errorf("count revisions: %w", err)
	}

	return count, nil
}

func (s *Revisions) AddMediaURL(ctx context.Context, revisionID, mediaURL string) error {
	normalizedRevisionID, err := validateRevisionID(revisionID)
	if err != nil {
		return err
	}

	normalizedMediaURL, err := validateMediaURL(mediaURL)
	if err != nil {
		return err
	}

	db, err := s.requireDB()
	if err != nil {
		return err
	}

	result, err := db.Collection(collectionPageRevisions).UpdateOne(
		ctx,
		bson.D{{Key: "_id", Value: normalizedRevisionID}},
		bson.D{{Key: "$addToSet", Value: bson.D{{Key: revisionMediaURLsKey, Value: normalizedMediaURL}}}},
	)
	if err != nil {
		return fmt.Errorf("update page revision media urls: %w", err)
	}

	if result.MatchedCount == 0 {
		return domainpage.ErrRevisionNotFound
	}

	return nil
}

func (s *Revisions) RemoveMediaURLByPage(ctx context.Context, pageID, mediaURL string) error {
	normalizedPageID, normalizedMediaURL, err := validateMediaReference(pageID, mediaURL)
	if err != nil {
		return err
	}

	db, err := s.requireDB()
	if err != nil {
		return err
	}

	_, err = db.Collection(collectionPageRevisions).UpdateMany(
		ctx,
		bson.D{{Key: "page_id", Value: normalizedPageID}},
		bson.D{{Key: "$pull", Value: bson.D{{Key: revisionMediaURLsKey, Value: normalizedMediaURL}}}},
	)
	if err != nil {
		return fmt.Errorf("remove page revision media urls: %w", err)
	}

	return nil
}

func revisionIndexModels() []mongo.IndexModel {
	return []mongo.IndexModel{
		{
			Keys: bson.D{
				{Key: "page_id", Value: 1},
				{Key: "_id", Value: 1},
			},
			Options: options.Index().SetName(indexPageRevisionsPageIDID),
		},
		{
			Keys: bson.D{
				{Key: "page_id", Value: 1},
				{Key: "published_at", Value: -1},
			},
			Options: options.Index().SetName(indexPageRevisionsPublished),
		},
		{
			Keys:    bson.D{{Key: "published_at", Value: -1}},
			Options: options.Index().SetName(indexPageRevisionsPublishedAtGlobal),
		},
	}
}

func revisionPublishFilter(pageID, expectedCurrentRevision string) bson.D {
	filter := bson.D{{Key: "_id", Value: pageID}}
	if expectedCurrentRevision != "" {
		return append(filter, bson.E{Key: "current_revision", Value: expectedCurrentRevision})
	}

	return append(filter, bson.E{
		Key: "$or",
		Value: bson.A{
			bson.D{{Key: "current_revision", Value: bson.D{{Key: "$exists", Value: false}}}},
			bson.D{{Key: "current_revision", Value: ""}},
			bson.D{{Key: "current_revision", Value: nil}},
		},
	})
}

func revisionPageUpdate(revision *domainpage.PageRevision) bson.D {
	return bson.D{{Key: "$set", Value: bson.D{
		{Key: "slug", Value: revision.Slug},
		{Key: "title", Value: revision.Title},
		{Key: "current_revision", Value: revision.ID},
		{Key: "updated_at", Value: revision.PublishedAt},
		{Key: "categories", Value: revision.Categories},
		{Key: "redirect_target", Value: revision.RedirectTarget},
		{Key: "aliases", Value: revision.Aliases},
		{Key: "search_text", Value: revision.SearchText},
	}}}
}

// listRecentFilter builds the MongoDB filter for ListRecent from a cursor.
// Exported for unit testing of cursor and language filter logic.
func listRecentFilter(cursor domainpage.RecentCursor) bson.D {
	filter := bson.D{}
	if cursor.Language != "" {
		filter = append(filter, bson.E{Key: "language", Value: cursor.Language})
	}

	if !cursor.Before.IsZero() {
		filter = append(filter, bson.E{Key: "published_at", Value: bson.D{{Key: "$lt", Value: cursor.Before}}})
	}

	return filter
}

func (s *Revisions) requireDB() (*mongodb.MongoClient, error) {
	if s == nil || s.db == nil {
		return nil, fmt.Errorf("%w: mongodb client is required", domainpage.ErrInvalidInput)
	}

	return s.db, nil
}

func validateRevisionID(id string) (string, error) {
	revisionID := strings.TrimSpace(id)
	if err := validate.MongoID(revisionID); err != nil {
		return "", fmt.Errorf("%w: revision id: %w", domainpage.ErrInvalidInput, err)
	}

	return revisionID, nil
}

func normalizeRevisionForPublish(revision *domainpage.PageRevision) error {
	revision.ID = strings.TrimSpace(revision.ID)
	if err := validate.MongoID(revision.ID); err != nil {
		return fmt.Errorf("%w: revision id: %w", domainpage.ErrInvalidInput, err)
	}

	revision.PageID = strings.TrimSpace(revision.PageID)
	if err := validate.MongoID(revision.PageID); err != nil {
		return fmt.Errorf("%w: page id: %w", domainpage.ErrInvalidInput, err)
	}

	revision.BaseRevision = strings.TrimSpace(revision.BaseRevision)
	if revision.BaseRevision != "" {
		if err := validate.MongoID(revision.BaseRevision); err != nil {
			return fmt.Errorf("%w: base_revision: %w", domainpage.ErrInvalidInput, err)
		}
	}

	revision.Slug = domainpage.NormalizeSlug(revision.Slug, revision.Title)
	if revision.Slug == "" {
		return fmt.Errorf("%w: slug is required", domainpage.ErrInvalidInput)
	}

	if err := validate.MongoStringValue(revision.Slug, domainpage.SlugMaxLength); err != nil {
		return fmt.Errorf("%w: slug: %w", domainpage.ErrInvalidInput, err)
	}

	revision.Title = strings.TrimSpace(revision.Title)
	if revision.Title == "" {
		return fmt.Errorf("%w: title is required", domainpage.ErrInvalidInput)
	}

	revision.PublishedBy = strings.TrimSpace(revision.PublishedBy)
	if err := validate.MongoID(revision.PublishedBy); err != nil {
		return fmt.Errorf("%w: published_by: %w", domainpage.ErrInvalidInput, err)
	}

	return nil
}
