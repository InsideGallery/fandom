//go:build integration

package mongomigrate

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func TestRunnerCheckIndexDrift_DetectsOptionMismatch(t *testing.T) {
	database := setupMongoOrSkip(t)
	migrationsDir := t.TempDir()

	path := filepath.Join(migrationsDir, "202604060001_test_ttl_index.json")
	migration := `{
  "id": "202604060001",
  "description": "create ttl index",
  "operations": [
    {
      "type": "create_index",
      "collection": "drift_check_test",
      "name": "expires_at_1",
      "keys": [{"field": "expires_at", "order": 1}],
      "expire_after_seconds": 0
    }
  ]
}`

	if err := os.WriteFile(path, []byte(migration), 0o600); err != nil {
		t.Fatalf("write migration file: %v", err)
	}

	runner := NewRunner(database, Options{
		Directory: migrationsDir,
		Clock: func() time.Time {
			return time.Date(2026, time.April, 6, 0, 0, 0, 0, time.UTC)
		},
	})

	ctx := context.Background()

	if _, err := runner.Apply(ctx); err != nil {
		t.Fatalf("apply migration: %v", err)
	}

	collection := database.Collection("drift_check_test")

	if _, err := collection.InsertOne(ctx, bson.D{
		{Key: "_id", Value: "doc-1"},
		{Key: "expires_at", Value: time.Now().UTC().Add(5 * time.Minute)},
	}); err != nil {
		t.Fatalf("seed test document: %v", err)
	}

	if _, err := collection.Indexes().DropOne(ctx, "expires_at_1"); err != nil {
		t.Fatalf("drop index: %v", err)
	}

	if _, err := collection.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys: bson.D{{Key: "expires_at", Value: 1}},
		Options: options.Index().
			SetName("expires_at_1").
			SetExpireAfterSeconds(60),
	}); err != nil {
		t.Fatalf("create mismatched index: %v", err)
	}

	report, err := runner.CheckIndexDrift(ctx)
	if err != nil {
		t.Fatalf("CheckIndexDrift() error = %v", err)
	}

	if len(report.PendingMigrationIDs) != 0 {
		t.Fatalf("expected no pending migrations, got %v", report.PendingMigrationIDs)
	}

	if len(report.MismatchedIndexes) != 1 {
		t.Fatalf("expected one mismatched index, got %d", len(report.MismatchedIndexes))
	}

	mismatch := report.MismatchedIndexes[0]
	if mismatch.Expected.Collection != "drift_check_test" || mismatch.Expected.Name != "expires_at_1" {
		t.Fatalf("unexpected mismatch target: %+v", mismatch.Expected)
	}

	if len(mismatch.Problems) == 0 {
		t.Fatal("expected mismatch details for ttl setting")
	}
}
