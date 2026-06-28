package repository

import (
	"context"
	"fmt"

	domainaudit "github.com/InsideGallery/fandom/internal/domain/audit"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"github.com/InsideGallery/core/db/mongodb"
)

const (
	collectionAuditLog  = "audit_log"
	indexAuditLogAtDesc = "at_-1"
	auditLogAtField     = "at"
)

type Audit struct {
	db *mongodb.MongoClient
}

func NewAudit(db *mongodb.MongoClient) *Audit {
	return &Audit{db: db}
}

func (a *Audit) EnsureIndexes(ctx context.Context) error {
	db, err := a.requireDB()
	if err != nil {
		return err
	}

	_, err = db.Collection(collectionAuditLog).Indexes().CreateMany(ctx, auditIndexModels())

	return err
}

func (a *Audit) Append(ctx context.Context, entry *domainaudit.Entry) error {
	if err := entry.Validate(); err != nil {
		return err
	}

	db, err := a.requireDB()
	if err != nil {
		return err
	}

	if err := db.InsertOne(ctx, collectionAuditLog, entry); err != nil {
		return fmt.Errorf("append audit entry: %w", err)
	}

	return nil
}

func (a *Audit) ListBefore(ctx context.Context, cursor domainaudit.Cursor) ([]*domainaudit.Entry, error) {
	db, err := a.requireDB()
	if err != nil {
		return nil, err
	}

	filter, findOptions := auditListBeforeQuery(cursor)

	results, err := db.Find(ctx, collectionAuditLog, new(domainaudit.Entry), filter, findOptions)
	if err != nil {
		return nil, fmt.Errorf("list audit log: %w", err)
	}

	return decodeAuditEntries(results), nil
}

func auditListBeforeQuery(cursor domainaudit.Cursor) (bson.M, *options.FindOptions) {
	filter := bson.M{}
	if !cursor.Before.IsZero() {
		filter[auditLogAtField] = bson.M{"$lt": cursor.Before}
	}

	findOptions := options.Find().
		SetLimit(int64(cursor.Limit)).
		SetSort(bson.D{{Key: auditLogAtField, Value: -1}})

	return filter, findOptions
}

func auditIndexModels() []mongo.IndexModel {
	return []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: auditLogAtField, Value: -1}},
			Options: options.Index().SetName(indexAuditLogAtDesc),
		},
	}
}

func decodeAuditEntries(results []interface{}) []*domainaudit.Entry {
	entries := make([]*domainaudit.Entry, 0, len(results))
	for _, item := range results {
		entry, ok := item.(domainaudit.Entry)
		if !ok {
			continue
		}

		c := entry
		entries = append(entries, &c)
	}

	return entries
}

func (a *Audit) requireDB() (*mongodb.MongoClient, error) {
	if a == nil || a.db == nil {
		return nil, fmt.Errorf("%w: mongodb client is required", domainaudit.ErrInvalidInput)
	}

	return a.db, nil
}
