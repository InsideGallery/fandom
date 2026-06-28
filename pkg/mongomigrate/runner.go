package mongomigrate

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	coremongodb "github.com/InsideGallery/core/db/mongodb"
)

const (
	// DefaultMigrationsDir is the canonical directory for MongoDB migration files.
	DefaultMigrationsDir = "migrations/mongodb"

	// DefaultCollection is the migration tracking collection name.
	DefaultCollection = "schema_migrations"
)

// Options controls runner behavior.
type Options struct {
	Directory  string
	Collection string
	Clock      func() time.Time
}

// Runner applies forward-only MongoDB migrations from JSON artifacts.
type Runner struct {
	client         *coremongodb.MongoClient
	migrationsDir  string
	collectionName string
	clock          func() time.Time
}

// PlanEntry represents a single migration and whether it is already applied.
type PlanEntry struct {
	ID          string
	Description string
	File        string
	Applied     bool
}

// Plan is a migration plan resolved against current applied state.
type Plan struct {
	Migrations []PlanEntry
}

// PendingCount returns how many migrations are not yet applied.
func (p Plan) PendingCount() int {
	pending := 0

	for _, migration := range p.Migrations {
		if !migration.Applied {
			pending++
		}
	}

	return pending
}

// ApplyReport summarizes an apply run.
type ApplyReport struct {
	Total      int
	Applied    int
	Skipped    int
	AppliedIDs []string
}

type migrationSpec struct {
	ID          string          `json:"id"`
	Description string          `json:"description"`
	Operations  []operationSpec `json:"operations"`
}

type operationSpec struct {
	Type                    string          `json:"type"`
	Collection              string          `json:"collection"`
	Name                    string          `json:"name"`
	Keys                    []indexKeySpec  `json:"keys"`
	Unique                  bool            `json:"unique,omitempty"`
	Sparse                  bool            `json:"sparse,omitempty"`
	Upsert                  bool            `json:"upsert,omitempty"`
	ExpireAfterSeconds      *int32          `json:"expire_after_seconds,omitempty"`
	PartialFilterExpression json.RawMessage `json:"partial_filter_expression,omitempty"`
	Filter                  json.RawMessage `json:"filter,omitempty"`
	Update                  json.RawMessage `json:"update,omitempty"`
}

type indexKeySpec struct {
	Field string `json:"field"`
	Order any    `json:"order"`
}

type migrationFile struct {
	migrationSpec
	filePath string
	fileName string
	checksum string
}

type appliedMigration struct {
	ID          string    `bson:"_id"`
	Description string    `bson:"description"`
	File        string    `bson:"file"`
	Checksum    string    `bson:"checksum"`
	AppliedAt   time.Time `bson:"applied_at"`
}

// NewRunner creates a migration runner with sane defaults.
func NewRunner(client *coremongodb.MongoClient, opts Options) *Runner {
	migrationsDir := opts.Directory
	if strings.TrimSpace(migrationsDir) == "" {
		migrationsDir = DefaultMigrationsDir
	}

	collectionName := opts.Collection
	if strings.TrimSpace(collectionName) == "" {
		collectionName = DefaultCollection
	}

	clock := opts.Clock
	if clock == nil {
		clock = time.Now
	}

	return &Runner{
		client:         client,
		migrationsDir:  migrationsDir,
		collectionName: collectionName,
		clock:          clock,
	}
}

// Plan loads migration artifacts and marks them as applied/pending.
func (r *Runner) Plan(ctx context.Context) (Plan, error) {
	migrations, err := loadMigrations(r.migrationsDir)
	if err != nil {
		return Plan{}, err
	}

	applied, err := r.loadAppliedMigrations(ctx)
	if err != nil {
		return Plan{}, err
	}

	plan := Plan{
		Migrations: make([]PlanEntry, 0, len(migrations)),
	}

	for _, migration := range migrations {
		_, alreadyApplied := applied[migration.ID]
		plan.Migrations = append(plan.Migrations, PlanEntry{
			ID:          migration.ID,
			Description: migration.Description,
			File:        migration.fileName,
			Applied:     alreadyApplied,
		})
	}

	return plan, nil
}

// Apply runs all pending migrations and records applied state.
func (r *Runner) Apply(ctx context.Context) (ApplyReport, error) {
	migrations, err := loadMigrations(r.migrationsDir)
	if err != nil {
		return ApplyReport{}, err
	}

	applied, err := r.loadAppliedMigrations(ctx)
	if err != nil {
		return ApplyReport{}, err
	}

	report := ApplyReport{
		Total: len(migrations),
	}

	trackingCollection := r.client.Collection(r.collectionName)

	for _, migration := range migrations {
		if _, alreadyApplied := applied[migration.ID]; alreadyApplied {
			report.Skipped++
			continue
		}

		if err := r.applyMigration(ctx, migration); err != nil {
			return report, fmt.Errorf("apply migration %s: %w", migration.ID, err)
		}

		doc := appliedMigration{
			ID:          migration.ID,
			Description: migration.Description,
			File:        migration.fileName,
			Checksum:    migration.checksum,
			AppliedAt:   r.clock().UTC(),
		}

		if _, err := trackingCollection.InsertOne(ctx, doc); err != nil {
			if mongo.IsDuplicateKeyError(err) {
				report.Skipped++
				continue
			}

			return report, fmt.Errorf("insert migration state %s: %w", migration.ID, err)
		}

		report.Applied++
		report.AppliedIDs = append(report.AppliedIDs, migration.ID)
	}

	return report, nil
}

func (r *Runner) loadAppliedMigrations(ctx context.Context) (map[string]appliedMigration, error) {
	collection := r.client.Collection(r.collectionName)

	cursor, err := collection.Find(ctx, bson.D{})
	if err != nil {
		return nil, fmt.Errorf("load applied migrations: %w", err)
	}

	defer cursor.Close(ctx)

	applied := make(map[string]appliedMigration)

	for cursor.Next(ctx) {
		var item appliedMigration
		if err := cursor.Decode(&item); err != nil {
			return nil, fmt.Errorf("decode applied migration: %w", err)
		}

		applied[item.ID] = item
	}

	if err := cursor.Err(); err != nil {
		return nil, fmt.Errorf("iterate applied migrations: %w", err)
	}

	return applied, nil
}

func (r *Runner) applyMigration(ctx context.Context, migration migrationFile) error {
	for _, operation := range migration.Operations {
		if err := r.applyOperation(ctx, operation); err != nil {
			return err
		}
	}

	return nil
}

func (r *Runner) applyOperation(ctx context.Context, operation operationSpec) error {
	switch operation.Type {
	case "create_index":
		return r.createIndex(ctx, operation)
	case "drop_index":
		return r.dropIndex(ctx, operation)
	case "update_many":
		return r.updateMany(ctx, operation)
	case "update_one":
		return r.updateOne(ctx, operation)
	default:
		return fmt.Errorf("unsupported operation type %q", operation.Type)
	}
}

func (r *Runner) createIndex(ctx context.Context, operation operationSpec) error {
	keys := make(bson.D, 0, len(operation.Keys))

	for _, key := range operation.Keys {
		order, err := mongoIndexKeyOrder(key.Order)
		if err != nil {
			return fmt.Errorf("normalize key %q order: %w", key.Field, err)
		}

		keys = append(keys, bson.E{Key: key.Field, Value: order})
	}

	indexOptions := options.Index().SetName(operation.Name)
	indexOptions.SetUnique(operation.Unique)
	indexOptions.SetSparse(operation.Sparse)

	if operation.ExpireAfterSeconds != nil {
		indexOptions.SetExpireAfterSeconds(*operation.ExpireAfterSeconds)
	}

	if len(bytes.TrimSpace(operation.PartialFilterExpression)) > 0 {
		partialFilter, err := decodeBSONDocument(operation.PartialFilterExpression)
		if err != nil {
			return fmt.Errorf("decode partial_filter_expression for index %q: %w", operation.Name, err)
		}

		indexOptions.SetPartialFilterExpression(partialFilter)
	}

	collection := r.client.Collection(operation.Collection)

	_, err := collection.Indexes().CreateOne(ctx, mongo.IndexModel{
		Keys:    keys,
		Options: indexOptions,
	})
	if err != nil {
		return fmt.Errorf("create index %q on %s: %w", operation.Name, operation.Collection, err)
	}

	return nil
}

func (r *Runner) dropIndex(ctx context.Context, operation operationSpec) error {
	collection := r.client.Collection(operation.Collection)

	if _, err := collection.Indexes().DropOne(ctx, operation.Name); err != nil {
		// Treat "index not found" as a no-op so the operation is idempotent.
		if strings.Contains(err.Error(), "index not found") {
			return nil
		}

		return fmt.Errorf("drop index %q on %s: %w", operation.Name, operation.Collection, err)
	}

	return nil
}

func (r *Runner) updateMany(ctx context.Context, operation operationSpec) error {
	filter, err := decodeBSONDocument(operation.Filter)
	if err != nil {
		return fmt.Errorf("decode filter for %s: %w", operation.Collection, err)
	}

	collection := r.client.Collection(operation.Collection)
	updateBytes := bytes.TrimSpace(operation.Update)

	if len(updateBytes) == 0 {
		return fmt.Errorf("update is required")
	}

	if updateBytes[0] == '[' {
		var pipeline mongo.Pipeline

		if err := bson.UnmarshalExtJSON(updateBytes, false, &pipeline); err != nil {
			return fmt.Errorf("decode update pipeline for %s: %w", operation.Collection, err)
		}

		if _, err := collection.UpdateMany(ctx, filter, pipeline); err != nil {
			return fmt.Errorf("update many %s: %w", operation.Collection, err)
		}

		return nil
	}

	update, err := decodeBSONDocument(updateBytes)
	if err != nil {
		return fmt.Errorf("decode update document for %s: %w", operation.Collection, err)
	}

	if _, err := collection.UpdateMany(ctx, filter, update); err != nil {
		return fmt.Errorf("update many %s: %w", operation.Collection, err)
	}

	return nil
}

func (r *Runner) updateOne(ctx context.Context, operation operationSpec) error {
	filter, err := decodeBSONDocument(operation.Filter)
	if err != nil {
		return fmt.Errorf("decode filter for %s: %w", operation.Collection, err)
	}

	collection := r.client.Collection(operation.Collection)
	updateBytes := bytes.TrimSpace(operation.Update)

	if len(updateBytes) == 0 {
		return fmt.Errorf("update is required")
	}

	opts := options.Update().SetUpsert(operation.Upsert)

	if updateBytes[0] == '[' {
		var pipeline mongo.Pipeline

		if err := bson.UnmarshalExtJSON(updateBytes, false, &pipeline); err != nil {
			return fmt.Errorf("decode update pipeline for %s: %w", operation.Collection, err)
		}

		if _, err := collection.UpdateOne(ctx, filter, pipeline, opts); err != nil {
			return fmt.Errorf("update one %s: %w", operation.Collection, err)
		}

		return nil
	}

	update, err := decodeBSONDocument(updateBytes)
	if err != nil {
		return fmt.Errorf("decode update document for %s: %w", operation.Collection, err)
	}

	if _, err := collection.UpdateOne(ctx, filter, update, opts); err != nil {
		return fmt.Errorf("update one %s: %w", operation.Collection, err)
	}

	return nil
}

func decodeBSONDocument(raw json.RawMessage) (bson.D, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil, fmt.Errorf("document is required")
	}

	var document bson.D

	if err := bson.UnmarshalExtJSON(trimmed, false, &document); err != nil {
		return nil, err
	}

	return document, nil
}

func loadMigrations(directory string) ([]migrationFile, error) {
	entries, err := os.ReadDir(directory)
	if err != nil {
		return nil, fmt.Errorf("read migrations directory %s: %w", directory, err)
	}

	fileEntries := make([]os.DirEntry, 0, len(entries))

	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}

		fileEntries = append(fileEntries, entry)
	}

	sort.Slice(fileEntries, func(i, j int) bool {
		return fileEntries[i].Name() < fileEntries[j].Name()
	})

	migrations := make([]migrationFile, 0, len(fileEntries))
	ids := make(map[string]string)

	for _, entry := range fileEntries {
		filePath := filepath.Join(directory, entry.Name())

		raw, err := os.ReadFile(filePath)
		if err != nil {
			return nil, fmt.Errorf("read migration file %s: %w", filePath, err)
		}

		spec, err := decodeMigrationSpec(raw)
		if err != nil {
			return nil, fmt.Errorf("decode migration file %s: %w", filePath, err)
		}

		if err := validateMigrationSpec(spec); err != nil {
			return nil, fmt.Errorf("validate migration file %s: %w", filePath, err)
		}

		if existingFile, exists := ids[spec.ID]; exists {
			return nil, fmt.Errorf("duplicate migration id %q in %s and %s", spec.ID, existingFile, filePath)
		}

		ids[spec.ID] = filePath

		checksumBytes := sha256.Sum256(raw)

		migrations = append(migrations, migrationFile{
			migrationSpec: spec,
			filePath:      filePath,
			fileName:      entry.Name(),
			checksum:      hex.EncodeToString(checksumBytes[:]),
		})
	}

	return migrations, nil
}

func decodeMigrationSpec(raw []byte) (migrationSpec, error) {
	var spec migrationSpec

	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(&spec); err != nil {
		return migrationSpec{}, err
	}

	var trailing json.RawMessage

	err := decoder.Decode(&trailing)
	if err != io.EOF {
		if err == nil {
			return migrationSpec{}, fmt.Errorf("unexpected trailing content in migration file")
		}

		return migrationSpec{}, err
	}

	return spec, nil
}

func validateMigrationSpec(spec migrationSpec) error {
	if strings.TrimSpace(spec.ID) == "" {
		return fmt.Errorf("id is required")
	}

	if strings.TrimSpace(spec.Description) == "" {
		return fmt.Errorf("description is required")
	}

	if len(spec.Operations) == 0 {
		return fmt.Errorf("at least one operation is required")
	}

	for index, operation := range spec.Operations {
		if err := validateOperation(operation); err != nil {
			return fmt.Errorf("operation[%d]: %w", index, err)
		}
	}

	return nil
}

func validateOperation(operation operationSpec) error {
	if strings.TrimSpace(operation.Type) == "" {
		return fmt.Errorf("type is required")
	}

	switch operation.Type {
	case "create_index":
		return validateCreateIndexOperation(operation)
	case "drop_index":
		return validateDropIndexOperation(operation)
	case "update_many":
		return validateUpdateManyOperation(operation)
	case "update_one":
		return validateUpdateOneOperation(operation)
	default:
		return fmt.Errorf("unsupported operation type %q", operation.Type)
	}
}

func validateCreateIndexOperation(operation operationSpec) error {
	if strings.TrimSpace(operation.Collection) == "" {
		return fmt.Errorf("collection is required")
	}

	if strings.TrimSpace(operation.Name) == "" {
		return fmt.Errorf("name is required")
	}

	if len(operation.Keys) == 0 {
		return fmt.Errorf("keys are required")
	}

	for index, key := range operation.Keys {
		if strings.TrimSpace(key.Field) == "" {
			return fmt.Errorf("keys[%d].field is required", index)
		}

		if _, err := mongoIndexKeyOrder(key.Order); err != nil {
			return fmt.Errorf("keys[%d].order: %w", index, err)
		}
	}

	return nil
}

func mongoIndexKeyOrder(value any) (any, error) {
	switch typed := value.(type) {
	case int:
		return validateNumericIndexOrder(typed)
	case int32:
		return validateNumericIndexOrder(int(typed))
	case int64:
		return validateNumericIndexOrder(int(typed))
	case float64:
		if typed == 1 || typed == -1 {
			return int(typed), nil
		}

		return nil, fmt.Errorf("must be 1, -1, or text")
	case string:
		if typed == "text" {
			return typed, nil
		}

		return nil, fmt.Errorf("must be 1, -1, or text")
	default:
		return nil, fmt.Errorf("unsupported type %T", value)
	}
}

func validateNumericIndexOrder(value int) (int, error) {
	if value == -1 || value == 1 {
		return value, nil
	}

	return 0, fmt.Errorf("must be 1, -1, or text")
}

func validateDropIndexOperation(operation operationSpec) error {
	if strings.TrimSpace(operation.Collection) == "" {
		return fmt.Errorf("collection is required")
	}

	if strings.TrimSpace(operation.Name) == "" {
		return fmt.Errorf("name is required")
	}

	return nil
}

func validateUpdateManyOperation(operation operationSpec) error {
	if strings.TrimSpace(operation.Collection) == "" {
		return fmt.Errorf("collection is required")
	}

	if len(bytes.TrimSpace(operation.Filter)) == 0 {
		return fmt.Errorf("filter is required")
	}

	if len(bytes.TrimSpace(operation.Update)) == 0 {
		return fmt.Errorf("update is required")
	}

	return nil
}

func validateUpdateOneOperation(operation operationSpec) error {
	if strings.TrimSpace(operation.Collection) == "" {
		return fmt.Errorf("collection is required")
	}

	if len(bytes.TrimSpace(operation.Filter)) == 0 {
		return fmt.Errorf("filter is required")
	}

	if len(bytes.TrimSpace(operation.Update)) == 0 {
		return fmt.Errorf("update is required")
	}

	return nil
}
