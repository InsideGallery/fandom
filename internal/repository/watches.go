package repository

import (
	"context"
	"fmt"

	domainwatch "github.com/InsideGallery/fandom/internal/domain/watch"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"github.com/InsideGallery/core/db/mongodb"
)

const (
	collectionWatches          = "watches"
	indexWatchesAccountPageUnq = "account_id_1_page_id_1_uniq"
	indexWatchesAccountCreated = "account_id_1_created_at_-1"
	indexWatchesPageID         = "page_id_1"
	watchAccountIDField        = "account_id"
	watchPageIDField           = "page_id"
	watchCreatedAtField        = "created_at"
)

// Watches is the MongoDB repository for the watch domain.
type Watches struct {
	db *mongodb.MongoClient
}

// NewWatches returns a new Watches repository.
func NewWatches(db *mongodb.MongoClient) *Watches {
	return &Watches{db: db}
}

// EnsureIndexes creates the required MongoDB indexes for the watches collection.
func (w *Watches) EnsureIndexes(ctx context.Context) error {
	db, err := w.requireDB()
	if err != nil {
		return err
	}

	_, err = db.Collection(collectionWatches).Indexes().CreateMany(ctx, watchIndexModels())

	return err
}

// Follow inserts a watch record. Idempotent: duplicate account+page is silently ignored.
func (w *Watches) Follow(ctx context.Context, watch *domainwatch.Watch) error {
	db, err := w.requireDB()
	if err != nil {
		return err
	}

	err = db.InsertOne(ctx, collectionWatches, watch)
	if mongo.IsDuplicateKeyError(err) {
		return nil // already watching; unique index enforces idempotency
	}

	if err != nil {
		return fmt.Errorf("follow page: %w", err)
	}

	return nil
}

// Unfollow deletes the watch for the given account+page pair. No-op when not present.
func (w *Watches) Unfollow(ctx context.Context, accountID, pageID string) error {
	db, err := w.requireDB()
	if err != nil {
		return err
	}

	_, err = db.Collection(collectionWatches).DeleteOne(ctx, bson.D{
		{Key: watchAccountIDField, Value: accountID},
		{Key: watchPageIDField, Value: pageID},
	})
	if err != nil {
		return fmt.Errorf("unfollow page: %w", err)
	}

	return nil
}

// ListByAccount returns the caller's watches ordered newest-first.
func (w *Watches) ListByAccount(ctx context.Context, accountID string, limit int) ([]*domainwatch.Watch, error) {
	db, err := w.requireDB()
	if err != nil {
		return nil, err
	}

	filter := bson.D{{Key: watchAccountIDField, Value: accountID}}
	findOptions := options.Find().
		SetLimit(int64(limit)).
		SetSort(bson.D{{Key: watchCreatedAtField, Value: -1}})

	results, err := db.Find(ctx, collectionWatches, new(domainwatch.Watch), filter, findOptions)
	if err != nil {
		return nil, fmt.Errorf("list watches: %w", err)
	}

	return decodeWatches(results), nil
}

// IsWatching reports whether accountID is following pageID.
func (w *Watches) IsWatching(ctx context.Context, accountID, pageID string) (bool, error) {
	db, err := w.requireDB()
	if err != nil {
		return false, err
	}

	watch := new(domainwatch.Watch)
	err = db.FindOne(ctx, collectionWatches, watch, bson.D{
		{Key: watchAccountIDField, Value: accountID},
		{Key: watchPageIDField, Value: pageID},
	})

	if err == mongo.ErrNoDocuments {
		return false, nil
	}

	if err != nil {
		return false, fmt.Errorf("check watch: %w", err)
	}

	return true, nil
}

// ListWatcherIDs returns account IDs watching pageID for notification fan-out.
func (w *Watches) ListWatcherIDs(ctx context.Context, pageID string) ([]string, error) {
	db, err := w.requireDB()
	if err != nil {
		return nil, err
	}

	filter := bson.D{{Key: watchPageIDField, Value: pageID}}

	results, err := db.Find(ctx, collectionWatches, new(domainwatch.Watch), filter, nil)
	if err != nil {
		return nil, fmt.Errorf("list watcher ids: %w", err)
	}

	watches := decodeWatches(results)
	ids := make([]string, 0, len(watches))

	for _, wt := range watches {
		ids = append(ids, wt.AccountID)
	}

	return ids, nil
}

func watchIndexModels() []mongo.IndexModel {
	return []mongo.IndexModel{
		{
			Keys: bson.D{
				{Key: watchAccountIDField, Value: 1},
				{Key: watchPageIDField, Value: 1},
			},
			Options: options.Index().
				SetName(indexWatchesAccountPageUnq).
				SetUnique(true),
		},
		{
			Keys: bson.D{
				{Key: watchAccountIDField, Value: 1},
				{Key: watchCreatedAtField, Value: -1},
			},
			Options: options.Index().SetName(indexWatchesAccountCreated),
		},
		{
			Keys:    bson.D{{Key: watchPageIDField, Value: 1}},
			Options: options.Index().SetName(indexWatchesPageID),
		},
	}
}

func decodeWatches(results []interface{}) []*domainwatch.Watch {
	watches := make([]*domainwatch.Watch, 0, len(results))

	for _, item := range results {
		wt, ok := item.(domainwatch.Watch)
		if !ok {
			continue
		}

		c := wt
		watches = append(watches, &c)
	}

	return watches
}

func (w *Watches) requireDB() (*mongodb.MongoClient, error) {
	if w == nil || w.db == nil {
		return nil, fmt.Errorf("%w: mongodb client is required", domainwatch.ErrInvalidInput)
	}

	return w.db, nil
}
