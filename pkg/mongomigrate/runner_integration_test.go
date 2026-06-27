//go:build integration

package mongomigrate

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	coremongodb "github.com/InsideGallery/core/db/mongodb"
	"github.com/InsideGallery/fandom/internal/testenv"
	"go.mongodb.org/mongo-driver/bson"
)

func TestRunnerApply_Idempotent(t *testing.T) {
	database := setupMongoOrSkip(t)
	migrationsDir := t.TempDir()

	path := filepath.Join(migrationsDir, "202604060001_test_index.json")
	migration := `{
  "id": "202604060001",
  "description": "create test index",
  "operations": [
    {
      "type": "create_index",
      "collection": "migration_runner_test",
      "name": "migration_runner_test_account_idx",
      "keys": [{"field": "account_id", "order": 1}]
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

	firstReport, err := runner.Apply(ctx)
	if err != nil {
		t.Fatalf("first apply: %v", err)
	}

	if firstReport.Applied != 1 || firstReport.Skipped != 0 {
		t.Fatalf("unexpected first report: %+v", firstReport)
	}

	secondReport, err := runner.Apply(ctx)
	if err != nil {
		t.Fatalf("second apply: %v", err)
	}

	if secondReport.Applied != 0 || secondReport.Skipped != 1 {
		t.Fatalf("unexpected second report: %+v", secondReport)
	}

	specs, err := database.Collection("migration_runner_test").Indexes().ListSpecifications(ctx)
	if err != nil {
		t.Fatalf("list specifications: %v", err)
	}

	found := false

	for _, spec := range specs {
		if spec.Name == "migration_runner_test_account_idx" {
			found = true
			break
		}
	}

	if !found {
		t.Fatal("expected created index migration_runner_test_account_idx")
	}

	count, err := database.Collection(DefaultCollection).CountDocuments(ctx, bson.D{})
	if err != nil {
		t.Fatalf("count schema_migrations: %v", err)
	}

	if count != 1 {
		t.Fatalf("expected 1 migration record, got %d", count)
	}
}

func TestRunnerApply_UpdateManyPipeline(t *testing.T) {
	database := setupMongoOrSkip(t)
	migrationsDir := t.TempDir()

	seedCollection := database.Collection("migration_runner_update_many_test")
	if _, err := seedCollection.InsertOne(context.Background(), bson.D{
		{Key: "_id", Value: "doc-1"},
		{Key: "status", Value: "sent"},
	}); err != nil {
		t.Fatalf("seed test document: %v", err)
	}

	path := filepath.Join(migrationsDir, "202604060001_update_many.json")
	migration := `{
  "id": "202604060001",
  "description": "backfill cleanup_at",
  "operations": [
    {
      "type": "update_many",
      "collection": "migration_runner_update_many_test",
      "filter": {"status": "sent"},
      "update": [{"$set": {"cleanup_at": "$$NOW"}}]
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

	if _, err := runner.Apply(context.Background()); err != nil {
		t.Fatalf("apply migration: %v", err)
	}

	var updated bson.M
	if err := seedCollection.FindOne(context.Background(), bson.D{{Key: "_id", Value: "doc-1"}}).Decode(&updated); err != nil {
		t.Fatalf("load updated test document: %v", err)
	}

	if _, ok := updated["cleanup_at"]; !ok {
		t.Fatal("expected cleanup_at to be backfilled by update_many pipeline")
	}
}

func TestRunnerApply_UpdateOneUpsert(t *testing.T) {
	database := setupMongoOrSkip(t)
	migrationsDir := t.TempDir()

	path := filepath.Join(migrationsDir, "202604060001_update_one.json")
	migration := `{
  "id": "202604060001",
  "description": "seed owner role",
  "operations": [
    {
      "type": "update_one",
      "collection": "migration_runner_update_one_test",
      "upsert": true,
      "filter": {"_id": "owner"},
      "update": {
        "$set": {
          "name": "owner",
          "is_system": true
        },
        "$setOnInsert": {
          "created_at": {"$date": "2026-04-19T00:00:00Z"}
        }
      }
    }
  ]
}`

	if err := os.WriteFile(path, []byte(migration), 0o600); err != nil {
		t.Fatalf("write migration file: %v", err)
	}

	runner := NewRunner(database, Options{
		Directory: migrationsDir,
		Clock: func() time.Time {
			return time.Date(2026, time.April, 19, 0, 0, 0, 0, time.UTC)
		},
	})

	if _, err := runner.Apply(context.Background()); err != nil {
		t.Fatalf("apply migration: %v", err)
	}

	var seeded bson.M
	if err := database.Collection("migration_runner_update_one_test").
		FindOne(context.Background(), bson.D{{Key: "_id", Value: "owner"}}).
		Decode(&seeded); err != nil {
		t.Fatalf("load seeded document: %v", err)
	}

	if seeded["name"] != "owner" {
		t.Fatalf("name = %v, want owner", seeded["name"])
	}

	if seeded["is_system"] != true {
		t.Fatalf("is_system = %v, want true", seeded["is_system"])
	}
}

func setupMongoOrSkip(t *testing.T) (database *coremongodb.MongoClient) {
	t.Helper()

	defer func() {
		if recovered := recover(); recovered != nil {
			t.Skipf("skipping integration test: container runtime unavailable: %v", recovered)
		}
	}()

	return testenv.SetupMongo(t)
}
