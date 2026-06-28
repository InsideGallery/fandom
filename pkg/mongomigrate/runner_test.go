package mongomigrate

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"

	coremongodb "github.com/InsideGallery/core/db/mongodb"
)

const rotationSmokeMongoHostsEnv = "FANDOM_MONGOMIGRATE_SMOKE_HOSTS"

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

func TestLoadMigrations_RepositorySeedCredentialRotationArtifacts(t *testing.T) {
	t.Parallel()

	migrationsDir := filepath.Clean(filepath.Join("..", "..", DefaultMigrationsDir))

	migrations, err := loadMigrations(migrationsDir)
	if err != nil {
		t.Fatalf("load repository migrations: %v", err)
	}

	rotation := findMigration(t, migrations, "202606210004")
	if rotation.fileName != "202606210004_rotate_seeded_admin_credentials.json" {
		t.Fatalf("rotation file = %q, want 202606210004_rotate_seeded_admin_credentials.json", rotation.fileName)
	}

	if len(rotation.Operations) != 1 {
		t.Fatalf("rotation operation count = %d, want 1", len(rotation.Operations))
	}

	operation := rotation.Operations[0]
	if operation.Type != "update_many" {
		t.Fatalf("rotation operation type = %q, want update_many", operation.Type)
	}

	assertRawContains(t, operation.Filter, []byte(`"66f000000000000000000001"`))
	assertRawContains(t, operation.Filter, []byte(`"66f000000000000000000002"`))
	assertRawContains(t, operation.Update, []byte(`"password": null`))
	assertRawContains(t, operation.Update, []byte(`"role_id": "reader"`))
	assertRawContains(t, operation.Update, []byte(`"scopes": ""`))

	for _, name := range []string{
		"202604190002_seed_superadmin_account.json",
		"202606210002_seed_maxim_superadmin_account.json",
	} {
		raw := readRepositoryMigration(t, name)

		assertRawNotContains(t, raw, []byte("admin@"+"inside.gallery"))
		assertRawNotContains(t, raw, []byte("max"+"im@"+"weavers.team"))
		assertRawNotContains(t, raw, []byte(`"password"`))
		assertRawNotContains(t, raw, []byte("$2"+"a$"))
	}

	articleSeed := readRepositoryMigration(t, "202606210001_seed_ackordion_articles.json")
	assertRawContains(t, articleSeed, []byte(`"published_by": "system-author"`))
	assertRawNotContains(t, articleSeed, []byte(`"published_by": "66f000000000000000000001"`))
}

func TestRunnerApply_RepositorySeedCredentialRotationSmoke(t *testing.T) {
	hosts := rotationSmokeMongoHosts()
	if len(hosts) == 0 {
		t.Skipf("set %s to run the Mongo-backed rotation smoke test", rotationSmokeMongoHostsEnv)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	databaseName := "ack051_migration_smoke_" + strconv.FormatInt(time.Now().UnixNano(), 10)
	database, err := coremongodb.NewMongoClient(&coremongodb.ConnectionConfig{
		Hosts:         hosts,
		User:          strings.TrimSpace(os.Getenv("FANDOM_MONGOMIGRATE_SMOKE_USER")),
		Pass:          strings.TrimSpace(os.Getenv("FANDOM_MONGOMIGRATE_SMOKE_PASS")),
		Scheme:        "mongodb",
		Database:      databaseName,
		Args:          strings.TrimSpace(os.Getenv("FANDOM_MONGOMIGRATE_SMOKE_ARGS")),
		Mode:          "primary",
		AuthMechanism: "SCRAM-SHA-256",
		AuthSource:    strings.TrimSpace(os.Getenv("FANDOM_MONGOMIGRATE_SMOKE_AUTH_SOURCE")),
	})
	if err != nil {
		t.Fatalf("create smoke mongo client: %v", err)
	}

	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cleanupCancel()

		if err := database.Database(databaseName).Drop(cleanupCtx); err != nil {
			t.Errorf("drop smoke database: %v", err)
		}

		if err := database.Disconnect(cleanupCtx); err != nil {
			t.Errorf("disconnect smoke mongo client: %v", err)
		}
	})

	accounts := database.Collection("accounts")
	if _, err := accounts.InsertMany(ctx, []any{
		bson.D{
			{Key: "_id", Value: "66f000000000000000000001"},
			{Key: "email", Value: "legacy-admin-one@example.test"},
			{Key: "password", Value: "legacy-hash-one"},
			{Key: "role_id", Value: "superadmin"},
			{Key: "extra_scopes", Value: bson.A{"*"}},
			{Key: "scopes", Value: bson.A{"*"}},
		},
		bson.D{
			{Key: "_id", Value: "66f000000000000000000002"},
			{Key: "email", Value: "legacy-admin-two@example.test"},
			{Key: "password", Value: "legacy-hash-two"},
			{Key: "role_id", Value: "superadmin"},
			{Key: "extra_scopes", Value: bson.A{"*"}},
			{Key: "scopes", Value: bson.A{"*"}},
		},
		bson.D{
			{Key: "_id", Value: "not-a-seeded-admin"},
			{Key: "email", Value: "unrelated@example.test"},
			{Key: "password", Value: "kept-hash"},
			{Key: "role_id", Value: "superadmin"},
			{Key: "extra_scopes", Value: bson.A{"*"}},
			{Key: "scopes", Value: bson.A{"*"}},
		},
	}); err != nil {
		t.Fatalf("seed smoke accounts: %v", err)
	}

	migrationsDir := t.TempDir()
	writeMigrationFile(
		t,
		migrationsDir,
		"202606210004_rotate_seeded_admin_credentials.json",
		string(readRepositoryMigration(t, "202606210004_rotate_seeded_admin_credentials.json")),
	)

	runner := NewRunner(database, Options{
		Directory: migrationsDir,
		Clock: func() time.Time {
			return time.Date(2026, time.June, 21, 0, 0, 0, 0, time.UTC)
		},
	})

	report, err := runner.Apply(ctx)
	if err != nil {
		t.Fatalf("apply rotation migration: %v", err)
	}

	if report.Applied != 1 || report.Skipped != 0 {
		t.Fatalf("rotation report = %+v, want one applied migration", report)
	}

	for _, id := range []string{"66f000000000000000000001", "66f000000000000000000002"} {
		account := loadSmokeAccount(t, accounts, id)
		if account.Password != nil {
			t.Fatalf("account %s password = %q, want nil", id, *account.Password)
		}

		if account.RoleID != "reader" {
			t.Fatalf("account %s role_id = %q, want reader", id, account.RoleID)
		}

		if len(account.ExtraScopes) != 0 {
			t.Fatalf("account %s extra_scopes = %v, want empty", id, account.ExtraScopes)
		}

		if len(account.Scopes) != 0 {
			t.Fatalf("account %s scopes = %v, want unset", id, account.Scopes)
		}
	}

	unrelated := loadSmokeAccount(t, accounts, "not-a-seeded-admin")
	if unrelated.Password == nil || *unrelated.Password != "kept-hash" {
		t.Fatalf("unrelated password = %v, want kept-hash", unrelated.Password)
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

func readRepositoryMigration(t *testing.T, name string) []byte {
	t.Helper()

	path := filepath.Clean(filepath.Join("..", "..", DefaultMigrationsDir, name))

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read repository migration %s: %v", path, err)
	}

	return raw
}

func assertRawContains(t *testing.T, raw, want []byte) {
	t.Helper()

	if !bytes.Contains(raw, want) {
		t.Fatalf("expected migration artifact to contain %q", want)
	}
}

func assertRawNotContains(t *testing.T, raw, forbidden []byte) {
	t.Helper()

	if bytes.Contains(raw, forbidden) {
		t.Fatalf("migration artifact contains forbidden value %q", forbidden)
	}
}

type smokeAccount struct {
	Password    *string  `bson:"password"`
	RoleID      string   `bson:"role_id"`
	ExtraScopes []string `bson:"extra_scopes"`
	Scopes      []string `bson:"scopes"`
}

func loadSmokeAccount(t *testing.T, collection *mongo.Collection, id string) smokeAccount {
	t.Helper()

	var account smokeAccount
	if err := collection.FindOne(context.Background(), bson.D{{Key: "_id", Value: id}}).Decode(&account); err != nil {
		t.Fatalf("load smoke account %s: %v", id, err)
	}

	return account
}

func rotationSmokeMongoHosts() []string {
	rawHosts := strings.TrimSpace(os.Getenv(rotationSmokeMongoHostsEnv))
	if rawHosts == "" {
		return nil
	}

	parts := strings.Split(rawHosts, ",")
	hosts := make([]string, 0, len(parts))

	for _, part := range parts {
		host := strings.TrimSpace(part)
		if host == "" {
			continue
		}

		hosts = append(hosts, host)
	}

	return hosts
}

func writeMigrationFile(t *testing.T, directory, name, body string) {
	t.Helper()

	path := filepath.Join(directory, name)
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}
