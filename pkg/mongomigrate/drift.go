package mongomigrate

import (
	"bytes"
	"context"
	"fmt"
	"sort"
	"strings"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
)

const operationTypeCreateIndex = "create_index"

// IndexKeyContract defines one key in a migration-owned MongoDB index contract.
type IndexKeyContract struct {
	Field string
	Order any
}

// IndexContract describes expected index settings derived from migration artifacts.
type IndexContract struct {
	Collection         string
	Name               string
	Keys               []IndexKeyContract
	Unique             bool
	Sparse             bool
	ExpireAfterSeconds *int32
	// PartialFilterExpression holds the raw BSON of the partial index filter, if any.
	// mongo.IndexSpecification (v1) does not expose this field, so live drift comparison
	// against MongoDB is not possible; this field is used for contract equality checks only.
	PartialFilterExpression bson.Raw
}

// IndexMismatch describes option/key mismatches for an index that exists by name.
type IndexMismatch struct {
	Expected IndexContract
	Problems []string
}

// DriftReport summarizes migration-vs-database index drift state.
type DriftReport struct {
	PendingMigrationIDs []string
	ExpectedIndexes     []IndexContract
	MissingIndexes      []IndexContract
	MismatchedIndexes   []IndexMismatch
}

// HasDrift returns true when pending migrations or index mismatches/missing indexes exist.
func (r DriftReport) HasDrift() bool {
	return len(r.PendingMigrationIDs) > 0 ||
		len(r.MissingIndexes) > 0 ||
		len(r.MismatchedIndexes) > 0
}

// CheckIndexDrift compares migration-owned index contracts against actual MongoDB indexes.
func (r *Runner) CheckIndexDrift(ctx context.Context) (DriftReport, error) {
	migrations, err := loadMigrations(r.migrationsDir)
	if err != nil {
		return DriftReport{}, err
	}

	expectedIndexes, err := buildIndexContracts(migrations)
	if err != nil {
		return DriftReport{}, err
	}

	plan, err := r.Plan(ctx)
	if err != nil {
		return DriftReport{}, err
	}

	report := DriftReport{
		PendingMigrationIDs: pendingMigrationIDs(plan),
		ExpectedIndexes:     expectedIndexes,
	}

	actualByCollection := make(map[string]map[string]*mongo.IndexSpecification)

	for _, expected := range expectedIndexes {
		byName, loaded := actualByCollection[expected.Collection]
		if !loaded {
			byName, err = r.loadIndexesByName(ctx, expected.Collection)
			if err != nil {
				return DriftReport{}, err
			}

			actualByCollection[expected.Collection] = byName
		}

		specification, exists := byName[expected.Name]
		if !exists {
			report.MissingIndexes = append(report.MissingIndexes, expected)
			continue
		}

		problems, err := compareIndexContractAgainstSpecification(expected, specification)
		if err != nil {
			return DriftReport{}, fmt.Errorf("compare index %s.%s: %w", expected.Collection, expected.Name, err)
		}

		if len(problems) == 0 {
			continue
		}

		report.MismatchedIndexes = append(report.MismatchedIndexes, IndexMismatch{
			Expected: expected,
			Problems: problems,
		})
	}

	sort.Strings(report.PendingMigrationIDs)

	return report, nil
}

func (r *Runner) loadIndexesByName(ctx context.Context, collectionName string) (map[string]*mongo.IndexSpecification, error) {
	specifications, err := r.client.Collection(collectionName).Indexes().ListSpecifications(ctx)
	if err != nil {
		return nil, fmt.Errorf("list index specifications for %s: %w", collectionName, err)
	}

	byName := make(map[string]*mongo.IndexSpecification, len(specifications))

	for _, specification := range specifications {
		if specification == nil {
			continue
		}

		byName[specification.Name] = specification
	}

	return byName, nil
}

func buildIndexContracts(migrations []migrationFile) ([]IndexContract, error) {
	type key struct {
		collection string
		name       string
	}

	contracts := make(map[key]IndexContract)

	for _, migration := range migrations {
		for _, operation := range migration.Operations {
			if operation.Type != operationTypeCreateIndex {
				continue
			}

			keys, err := convertIndexKeys(operation.Keys)
			if err != nil {
				return nil, fmt.Errorf("convert index keys for %s.%s: %w", operation.Collection, operation.Name, err)
			}

			contract := IndexContract{
				Collection: operation.Collection,
				Name:       operation.Name,
				Keys:       keys,
				Unique:     operation.Unique,
				Sparse:     operation.Sparse,
			}

			if operation.ExpireAfterSeconds != nil {
				expireAfterSeconds := *operation.ExpireAfterSeconds
				contract.ExpireAfterSeconds = &expireAfterSeconds
			}

			if len(bytes.TrimSpace(operation.PartialFilterExpression)) > 0 {
				partialFilter, err := decodeBSONDocument(operation.PartialFilterExpression)
				if err != nil {
					return nil, fmt.Errorf("decode partial_filter_expression for %s.%s: %w", operation.Collection, operation.Name, err)
				}

				raw, err := bson.Marshal(partialFilter)
				if err != nil {
					return nil, fmt.Errorf("marshal partial_filter_expression for %s.%s: %w", operation.Collection, operation.Name, err)
				}

				contract.PartialFilterExpression = raw
			}

			indexKey := key{
				collection: contract.Collection,
				name:       contract.Name,
			}

			existing, exists := contracts[indexKey]
			if !exists {
				contracts[indexKey] = contract
				continue
			}

			if !indexContractsEqual(existing, contract) {
				return nil, fmt.Errorf(
					"conflicting index contract for %s.%s across migrations",
					contract.Collection,
					contract.Name,
				)
			}
		}
	}

	flattened := make([]IndexContract, 0, len(contracts))

	for _, contract := range contracts {
		flattened = append(flattened, contract)
	}

	sort.Slice(flattened, func(i, j int) bool {
		if flattened[i].Collection == flattened[j].Collection {
			return flattened[i].Name < flattened[j].Name
		}

		return flattened[i].Collection < flattened[j].Collection
	})

	return flattened, nil
}

func convertIndexKeys(keys []indexKeySpec) ([]IndexKeyContract, error) {
	converted := make([]IndexKeyContract, 0, len(keys))

	for _, key := range keys {
		order, err := mongoIndexKeyOrder(key.Order)
		if err != nil {
			return nil, fmt.Errorf("key %q order: %w", key.Field, err)
		}

		converted = append(converted, IndexKeyContract{
			Field: key.Field,
			Order: order,
		})
	}

	return converted, nil
}

func indexContractsEqual(left, right IndexContract) bool {
	if left.Collection != right.Collection || left.Name != right.Name {
		return false
	}

	if left.Unique != right.Unique || left.Sparse != right.Sparse {
		return false
	}

	if !expireAfterEquals(left.ExpireAfterSeconds, right.ExpireAfterSeconds) {
		return false
	}

	if len(left.Keys) != len(right.Keys) {
		return false
	}

	for index := range left.Keys {
		if left.Keys[index] != right.Keys[index] {
			return false
		}
	}

	return bytes.Equal(left.PartialFilterExpression, right.PartialFilterExpression)
}

func compareIndexContractAgainstSpecification(
	expected IndexContract,
	actual *mongo.IndexSpecification,
) ([]string, error) {
	if actual == nil {
		return []string{"index specification is nil"}, nil
	}

	problems := make([]string, 0)

	actualKeys, err := decodeIndexSpecificationKeys(actual.KeysDocument)
	if err != nil {
		return nil, err
	}

	if !indexKeysEqual(expected.Keys, actualKeys) {
		problems = append(problems,
			fmt.Sprintf("keys mismatch (expected %s, got %s)", formatIndexKeys(expected.Keys), formatIndexKeys(actualKeys)))
	}

	actualUnique := valueOrDefault(actual.Unique)
	if expected.Unique != actualUnique {
		problems = append(problems, fmt.Sprintf("unique mismatch (expected %t, got %t)", expected.Unique, actualUnique))
	}

	actualSparse := valueOrDefault(actual.Sparse)
	if expected.Sparse != actualSparse {
		problems = append(problems, fmt.Sprintf("sparse mismatch (expected %t, got %t)", expected.Sparse, actualSparse))
	}

	if !expireAfterEquals(expected.ExpireAfterSeconds, actual.ExpireAfterSeconds) {
		problems = append(problems,
			fmt.Sprintf(
				"expireAfterSeconds mismatch (expected %s, got %s)",
				formatExpireAfter(expected.ExpireAfterSeconds),
				formatExpireAfter(actual.ExpireAfterSeconds),
			))
	}

	return problems, nil
}

func decodeIndexSpecificationKeys(raw bson.Raw) ([]IndexKeyContract, error) {
	var document bson.D

	if err := bson.Unmarshal(raw, &document); err != nil {
		return nil, fmt.Errorf("decode index keys: %w", err)
	}

	keys := make([]IndexKeyContract, 0, len(document))

	for _, field := range document {
		order, err := toIndexOrder(field.Value)
		if err != nil {
			return nil, fmt.Errorf("decode key %q order: %w", field.Key, err)
		}

		keys = append(keys, IndexKeyContract{
			Field: field.Key,
			Order: order,
		})
	}

	return keys, nil
}

func toIndexOrder(value any) (any, error) {
	switch typed := value.(type) {
	case int:
		return mongoIndexKeyOrder(typed)
	case int32:
		return mongoIndexKeyOrder(typed)
	case int64:
		return mongoIndexKeyOrder(typed)
	case float64:
		return mongoIndexKeyOrder(typed)
	case string:
		if typed == "text" {
			return typed, nil
		}

		return nil, fmt.Errorf("expected -1, 1, or text, got %q", typed)
	default:
		return nil, fmt.Errorf("unsupported index order type %T", value)
	}
}

func indexKeysEqual(left, right []IndexKeyContract) bool {
	if len(left) != len(right) {
		return false
	}

	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}

	return true
}

func formatIndexKeys(keys []IndexKeyContract) string {
	if len(keys) == 0 {
		return "<none>"
	}

	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, fmt.Sprintf("%s:%v", key.Field, key.Order))
	}

	return strings.Join(parts, ",")
}

func expireAfterEquals(left, right *int32) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}

	return *left == *right
}

func formatExpireAfter(value *int32) string {
	if value == nil {
		return "none"
	}

	return fmt.Sprintf("%d", *value)
}

func valueOrDefault(value *bool) bool {
	return value != nil && *value
}
