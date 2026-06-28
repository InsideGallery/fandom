package mongomigrate

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func TestLoadMigrations_RepositoryArtifactsIncludeOperationalAndNotificationBaselines(t *testing.T) {
	t.Parallel()

	migrationsDir := filepath.Clean(filepath.Join("..", "..", DefaultMigrationsDir))

	migrations, err := loadMigrations(migrationsDir)
	if err != nil {
		t.Fatalf("load repository migrations: %v", err)
	}

	foundCoreOperationalBaseline := false
	foundNotificationBaseline := false

	for _, migration := range migrations {
		if migration.ID == "202604060004" {
			foundCoreOperationalBaseline = true
		}

		if migration.ID == "202604080001" {
			foundNotificationBaseline = true
		}
	}

	if !foundCoreOperationalBaseline {
		t.Fatal("expected migration id 202604060004 to be present in repository artifacts")
	}

	if !foundNotificationBaseline {
		t.Fatal("expected migration id 202604080001 to be present in repository artifacts")
	}
}

func TestLoadMigrations_SortedByFileName(t *testing.T) {
	t.Parallel()

	directory := t.TempDir()

	writeMigrationFile(t, directory, "202604060002_second.json", `{
  "id": "202604060002",
  "description": "second",
  "operations": [
    {
      "type": "create_index",
      "collection": "roles",
      "name": "roles_name_unique_idx",
      "keys": [{"field": "name", "order": 1}],
      "unique": true
    }
  ]
}`)

	writeMigrationFile(t, directory, "202604060001_first.json", `{
  "id": "202604060001",
  "description": "first",
  "operations": [
    {
      "type": "create_index",
      "collection": "accounts",
      "name": "accounts_email_idx",
      "keys": [{"field": "email", "order": 1}]
    }
  ]
}`)

	migrations, err := loadMigrations(directory)
	if err != nil {
		t.Fatalf("load migrations: %v", err)
	}

	if len(migrations) != 2 {
		t.Fatalf("expected 2 migrations, got %d", len(migrations))
	}

	if migrations[0].ID != "202604060001" {
		t.Fatalf("expected first migration id 202604060001, got %s", migrations[0].ID)
	}

	if migrations[1].ID != "202604060002" {
		t.Fatalf("expected second migration id 202604060002, got %s", migrations[1].ID)
	}
}

func TestLoadMigrations_DuplicateIDs(t *testing.T) {
	t.Parallel()

	directory := t.TempDir()

	writeMigrationFile(t, directory, "202604060001_first.json", `{
  "id": "202604060001",
  "description": "first",
  "operations": [
    {
      "type": "create_index",
      "collection": "accounts",
      "name": "accounts_email_idx",
      "keys": [{"field": "email", "order": 1}]
    }
  ]
}`)

	writeMigrationFile(t, directory, "202604060002_duplicate.json", `{
  "id": "202604060001",
  "description": "duplicate",
  "operations": [
    {
      "type": "create_index",
      "collection": "roles",
      "name": "roles_name_idx",
      "keys": [{"field": "name", "order": 1}]
    }
  ]
}`)

	if _, err := loadMigrations(directory); err == nil {
		t.Fatal("expected duplicate migration id error")
	}
}

func TestLoadMigrations_InvalidOperation(t *testing.T) {
	t.Parallel()

	directory := t.TempDir()

	writeMigrationFile(t, directory, "202604060001_invalid.json", `{
  "id": "202604060001",
  "description": "invalid operation",
  "operations": [
    {
      "type": "drop_collection",
      "collection": "accounts",
      "name": "not_allowed",
      "keys": [{"field": "email", "order": 1}]
    }
  ]
}`)

	if _, err := loadMigrations(directory); err == nil {
		t.Fatal("expected unsupported operation error")
	}
}

func TestLoadMigrations_UpdateManyRequiresFilterAndUpdate(t *testing.T) {
	t.Parallel()

	directory := t.TempDir()

	writeMigrationFile(t, directory, "202604060001_missing_filter.json", `{
  "id": "202604060001",
  "description": "missing filter",
  "operations": [
    {
      "type": "update_many",
      "collection": "provisioning_sessions",
      "update": {"$set": {"cleanup_at": null}}
    }
  ]
}`)

	if _, err := loadMigrations(directory); err == nil {
		t.Fatal("expected missing filter validation error")
	}
}

func TestLoadMigrations_UpdateManyValid(t *testing.T) {
	t.Parallel()

	directory := t.TempDir()

	writeMigrationFile(t, directory, "202604060001_update_many.json", `{
  "id": "202604060001",
  "description": "valid update many",
  "operations": [
    {
      "type": "update_many",
      "collection": "async_event_logs",
      "filter": {"status": "sent"},
      "update": [{"$set": {"cleanup_at": "$$NOW"}}]
    }
  ]
}`)

	if _, err := loadMigrations(directory); err != nil {
		t.Fatalf("expected valid update_many migration, got error: %v", err)
	}
}

func TestLoadMigrations_UpdateOneRequiresFilterAndUpdate(t *testing.T) {
	t.Parallel()

	directory := t.TempDir()

	writeMigrationFile(t, directory, "202604060001_missing_filter.json", `{
  "id": "202604060001",
  "description": "missing filter",
  "operations": [
    {
      "type": "update_one",
      "collection": "roles",
      "update": {"$set": {"name": "owner"}}
    }
  ]
}`)

	if _, err := loadMigrations(directory); err == nil {
		t.Fatal("expected missing filter validation error")
	}
}

func TestLoadMigrations_UpdateOneValid(t *testing.T) {
	t.Parallel()

	directory := t.TempDir()

	writeMigrationFile(t, directory, "202604060001_update_one.json", `{
  "id": "202604060001",
  "description": "valid update one",
  "operations": [
    {
      "type": "update_one",
      "collection": "roles",
      "upsert": true,
      "filter": {"_id": "owner"},
      "update": {
        "$set": {"name": "owner", "is_system": true},
        "$setOnInsert": {"created_at": {"$date": "2026-04-19T00:00:00Z"}}
      }
    }
  ]
}`)

	if _, err := loadMigrations(directory); err != nil {
		t.Fatalf("expected valid update_one migration, got error: %v", err)
	}
}

func TestLoadMigrations_TextIndexValid(t *testing.T) {
	t.Parallel()

	directory := t.TempDir()

	writeMigrationFile(t, directory, "202606200001_pages_text_index.json", `{
  "id": "202606200001",
  "description": "add pages text search index",
  "operations": [
    {
      "type": "create_index",
      "collection": "pages",
      "name": "pages_text_search",
      "keys": [
        {"field": "title", "order": "text"},
        {"field": "slug", "order": "text"}
      ]
    }
  ]
}`)

	if _, err := loadMigrations(directory); err != nil {
		t.Fatalf("expected valid text index migration, got error: %v", err)
	}
}

func TestLoadMigrations_PartialFilterExpressionValid(t *testing.T) {
	t.Parallel()

	directory := t.TempDir()

	writeMigrationFile(t, directory, "202606300004_redirect_target.json", `{
  "id": "202606300004",
  "description": "add pages redirect_target partial index",
  "operations": [
    {
      "type": "create_index",
      "collection": "pages",
      "name": "redirect_target_1",
      "keys": [{"field": "redirect_target", "order": 1}],
      "partial_filter_expression": {"redirect_target": {"$exists": true}}
    }
  ]
}`)

	migrations, err := loadMigrations(directory)
	if err != nil {
		t.Fatalf("expected valid partial index migration, got error: %v", err)
	}

	if len(migrations) != 1 {
		t.Fatalf("expected 1 migration, got %d", len(migrations))
	}

	op := migrations[0].Operations[0]

	if len(op.PartialFilterExpression) == 0 {
		t.Fatal("expected partial_filter_expression to be populated")
	}
}

func TestLoadMigrations_RepositoryRedirectTargetIndexMigration(t *testing.T) {
	t.Parallel()

	migrationsDir := filepath.Clean(filepath.Join("..", "..", DefaultMigrationsDir))

	migrations, err := loadMigrations(migrationsDir)
	if err != nil {
		t.Fatalf("load repository migrations: %v", err)
	}

	m := findMigration(t, migrations, "202606300004")

	if m.fileName != "202606300004_pages_redirect_target_index.json" {
		t.Fatalf("redirect target migration file = %q, want 202606300004_pages_redirect_target_index.json", m.fileName)
	}

	if len(m.Operations) != 1 {
		t.Fatalf("operation count = %d, want 1", len(m.Operations))
	}

	op := m.Operations[0]

	if op.Type != "create_index" {
		t.Fatalf("operation type = %q, want create_index", op.Type)
	}

	if op.Collection != "pages" {
		t.Fatalf("collection = %q, want pages", op.Collection)
	}

	if op.Name != "redirect_target_1" {
		t.Fatalf("index name = %q, want redirect_target_1", op.Name)
	}

	if len(op.Keys) != 1 || op.Keys[0].Field != "redirect_target" {
		t.Fatalf("keys = %v, want [{redirect_target 1}]", op.Keys)
	}

	if len(op.PartialFilterExpression) == 0 {
		t.Fatal("expected partial_filter_expression to be set")
	}

	assertRawContains(t, op.PartialFilterExpression, []byte("redirect_target"))
	assertRawContains(t, op.PartialFilterExpression, []byte("$exists"))
}

func findMigration(t *testing.T, migrations []migrationFile, id string) migrationFile {
	t.Helper()

	for _, migration := range migrations {
		if migration.ID == id {
			return migration
		}
	}

	t.Fatalf("expected migration id %s to be present in repository artifacts", id)

	return migrationFile{}
}

func assertRawContains(t *testing.T, raw, want []byte) {
	t.Helper()

	if !bytes.Contains(raw, want) {
		t.Fatalf("expected migration artifact to contain %q", want)
	}
}

func writeMigrationFile(t *testing.T, directory, name, body string) {
	t.Helper()

	path := filepath.Join(directory, name)
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}
