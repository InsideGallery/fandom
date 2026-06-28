package repository

import (
	"context"
	"fmt"

	domainnotification "github.com/InsideGallery/fandom/internal/domain/notification"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"github.com/InsideGallery/core/db/mongodb"
)

const (
	collectionNotifications      = "notifications"
	indexNotifAccountReadCreated = "account_id_1_read_1_created_at_-1"
	notifAccountIDField          = "account_id"
	notifReadField               = "read"
	notifCreatedAtField          = "created_at"
)

// Notifications is the MongoDB repository for the notification domain.
type Notifications struct {
	db *mongodb.MongoClient
}

// NewNotifications returns a new Notifications repository.
func NewNotifications(db *mongodb.MongoClient) *Notifications {
	return &Notifications{db: db}
}

// EnsureIndexes creates the required MongoDB indexes for the notifications collection.
func (r *Notifications) EnsureIndexes(ctx context.Context) error {
	db, err := r.requireDB()
	if err != nil {
		return err
	}

	_, err = db.Collection(collectionNotifications).Indexes().CreateMany(ctx, notificationIndexModels())

	return err
}

// Create inserts a notification record.
func (r *Notifications) Create(ctx context.Context, n *domainnotification.Notification) error {
	db, err := r.requireDB()
	if err != nil {
		return err
	}

	if err := db.InsertOne(ctx, collectionNotifications, n); err != nil {
		return fmt.Errorf("create notification: %w", err)
	}

	return nil
}

// ListByAccount returns the account's notifications sorted unread-first, then newest-first.
func (r *Notifications) ListByAccount(ctx context.Context, accountID string, limit int) ([]*domainnotification.Notification, error) {
	db, err := r.requireDB()
	if err != nil {
		return nil, err
	}

	filter := bson.D{{Key: notifAccountIDField, Value: accountID}}
	findOptions := options.Find().
		SetLimit(int64(limit)).
		SetSort(bson.D{
			{Key: notifReadField, Value: 1},       // unread (false=0) before read (true=1)
			{Key: notifCreatedAtField, Value: -1}, // newest first within each group
		})

	results, err := db.Find(ctx, collectionNotifications, new(domainnotification.Notification), filter, findOptions)
	if err != nil {
		return nil, fmt.Errorf("list notifications: %w", err)
	}

	return decodeNotifications(results), nil
}

// MarkRead marks a single notification as read. Returns ErrNotificationNotFound when the
// notification does not exist or belongs to a different account.
func (r *Notifications) MarkRead(ctx context.Context, id, accountID string) error {
	db, err := r.requireDB()
	if err != nil {
		return err
	}

	filter := bson.D{
		{Key: "_id", Value: id},
		{Key: notifAccountIDField, Value: accountID},
	}
	update := bson.D{{Key: "$set", Value: bson.D{{Key: notifReadField, Value: true}}}}

	result, err := db.Collection(collectionNotifications).UpdateOne(ctx, filter, update)
	if err != nil {
		return fmt.Errorf("mark notification read: %w", err)
	}

	if result.MatchedCount == 0 {
		return domainnotification.ErrNotificationNotFound
	}

	return nil
}

// MarkAllRead marks all of accountID's notifications as read.
func (r *Notifications) MarkAllRead(ctx context.Context, accountID string) error {
	db, err := r.requireDB()
	if err != nil {
		return err
	}

	filter := bson.D{{Key: notifAccountIDField, Value: accountID}}
	update := bson.D{{Key: "$set", Value: bson.D{{Key: notifReadField, Value: true}}}}

	if _, err := db.Collection(collectionNotifications).UpdateMany(ctx, filter, update); err != nil {
		return fmt.Errorf("mark all notifications read: %w", err)
	}

	return nil
}

func notificationIndexModels() []mongo.IndexModel {
	return []mongo.IndexModel{
		{
			Keys: bson.D{
				{Key: notifAccountIDField, Value: 1},
				{Key: notifReadField, Value: 1},
				{Key: notifCreatedAtField, Value: -1},
			},
			Options: options.Index().SetName(indexNotifAccountReadCreated),
		},
	}
}

func decodeNotifications(results []interface{}) []*domainnotification.Notification {
	notifs := make([]*domainnotification.Notification, 0, len(results))

	for _, item := range results {
		n, ok := item.(domainnotification.Notification)
		if !ok {
			continue
		}

		cp := n
		notifs = append(notifs, &cp)
	}

	return notifs
}

func (r *Notifications) requireDB() (*mongodb.MongoClient, error) {
	if r == nil || r.db == nil {
		return nil, fmt.Errorf("%w: mongodb client is required", domainnotification.ErrInvalidInput)
	}

	return r.db, nil
}
