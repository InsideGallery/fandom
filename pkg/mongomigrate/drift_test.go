package mongomigrate

import (
	"path/filepath"
	"testing"

	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
)

func TestBuildIndexContracts_DeduplicatesEquivalentDefinitions(t *testing.T) {
	t.Parallel()

	migrations := []migrationFile{
		{
			migrationSpec: migrationSpec{
				ID:          "202604060001",
				Description: "first",
				Operations: []operationSpec{
					{
						Type:       "create_index",
						Collection: "accounts",
						Name:       "email_1",
						Keys: []indexKeySpec{
							{Field: "email", Order: 1},
						},
						Unique: true,
					},
				},
			},
		},
		{
			migrationSpec: migrationSpec{
				ID:          "202604060002",
				Description: "second duplicate definition",
				Operations: []operationSpec{
					{
						Type:       "create_index",
						Collection: "accounts",
						Name:       "email_1",
						Keys: []indexKeySpec{
							{Field: "email", Order: 1},
						},
						Unique: true,
					},
				},
			},
		},
	}

	contracts, err := buildIndexContracts(migrations)
	if err != nil {
		t.Fatalf("buildIndexContracts() error = %v", err)
	}

	if len(contracts) != 1 {
		t.Fatalf("expected 1 index contract, got %d", len(contracts))
	}
}

func TestBuildIndexContracts_ConflictingDefinitionsFail(t *testing.T) {
	t.Parallel()

	migrations := []migrationFile{
		{
			migrationSpec: migrationSpec{
				ID:          "202604060001",
				Description: "first",
				Operations: []operationSpec{
					{
						Type:       "create_index",
						Collection: "accounts",
						Name:       "email_1",
						Keys: []indexKeySpec{
							{Field: "email", Order: 1},
						},
						Unique: true,
					},
				},
			},
		},
		{
			migrationSpec: migrationSpec{
				ID:          "202604060002",
				Description: "conflicting unique setting",
				Operations: []operationSpec{
					{
						Type:       "create_index",
						Collection: "accounts",
						Name:       "email_1",
						Keys: []indexKeySpec{
							{Field: "email", Order: 1},
						},
						Unique: false,
					},
				},
			},
		},
	}

	if _, err := buildIndexContracts(migrations); err == nil {
		t.Fatal("expected conflict error for duplicate index with different options")
	}
}

func TestCompareIndexContractAgainstSpecification_TTLMismatch(t *testing.T) {
	t.Parallel()

	expected := IndexContract{
		Collection: "challenge_sessions",
		Name:       "expires_at_1",
		Keys: []IndexKeyContract{
			{Field: "expires_at", Order: 1},
		},
		ExpireAfterSeconds: int32Pointer(0),
	}

	actual := &mongo.IndexSpecification{
		Name:               "expires_at_1",
		KeysDocument:       mustMarshalIndexKeys(t, bson.D{{Key: "expires_at", Value: 1}}),
		ExpireAfterSeconds: int32Pointer(60),
	}

	problems, err := compareIndexContractAgainstSpecification(expected, actual)
	if err != nil {
		t.Fatalf("compareIndexContractAgainstSpecification() error = %v", err)
	}

	if len(problems) != 1 {
		t.Fatalf("expected one mismatch, got %d (%v)", len(problems), problems)
	}
}

func TestLoadRepositoryIndexContracts_ContainTTLAndOptionBaseline(t *testing.T) {
	t.Parallel()

	migrationsDir := filepath.Clean(filepath.Join("..", "..", DefaultMigrationsDir))
	migrations, err := loadMigrations(migrationsDir)
	if err != nil {
		t.Fatalf("loadMigrations() error = %v", err)
	}

	contracts, err := buildIndexContracts(migrations)
	if err != nil {
		t.Fatalf("buildIndexContracts() error = %v", err)
	}

	byCollectionAndName := make(map[string]IndexContract, len(contracts))
	for _, contract := range contracts {
		byCollectionAndName[contract.Collection+"."+contract.Name] = contract
	}

	assertIndexContract(t, byCollectionAndName, IndexContract{
		Collection:         "challenge_sessions",
		Name:               "expires_at_1",
		Keys:               []IndexKeyContract{{Field: "expires_at", Order: 1}},
		ExpireAfterSeconds: int32Pointer(0),
	})

	assertIndexContract(t, byCollectionAndName, IndexContract{
		Collection:         "provisioning_sessions",
		Name:               "cleanup_at_1",
		Keys:               []IndexKeyContract{{Field: "cleanup_at", Order: 1}},
		ExpireAfterSeconds: int32Pointer(0),
	})

	assertIndexContract(t, byCollectionAndName, IndexContract{
		Collection: "accounts",
		Name:       "email_1",
		Keys:       []IndexKeyContract{{Field: "email", Order: 1}},
		Unique:     true,
	})

	assertIndexContract(t, byCollectionAndName, IndexContract{
		Collection: "mfa_challenges",
		Name:       "challenge_token_1",
		Keys:       []IndexKeyContract{{Field: "challenge_token", Order: 1}},
		Unique:     true,
	})

	assertIndexContract(t, byCollectionAndName, IndexContract{
		Collection: "notifications",
		Name:       "idx_user_status_created_at",
		Keys: []IndexKeyContract{
			{Field: "user_id", Order: 1},
			{Field: "status", Order: 1},
			{Field: "created_at", Order: 1},
		},
	})

	assertIndexContract(t, byCollectionAndName, IndexContract{
		Collection: "notifications",
		Name:       "idx_status_created_at",
		Keys: []IndexKeyContract{
			{Field: "status", Order: 1},
			{Field: "created_at", Order: 1},
		},
	})

	assertIndexContract(t, byCollectionAndName, IndexContract{
		Collection: "notifications",
		Name:       "idx_dedup_key",
		Keys:       []IndexKeyContract{{Field: "dedup_key", Order: 1}},
		Unique:     true,
		Sparse:     true,
	})

	assertIndexContract(t, byCollectionAndName, IndexContract{
		Collection:         "notifications",
		Name:               "idx_created_at_ttl_180d",
		Keys:               []IndexKeyContract{{Field: "created_at", Order: 1}},
		ExpireAfterSeconds: int32Pointer(15552000),
	})

	assertIndexContract(t, byCollectionAndName, IndexContract{
		Collection: "pages",
		Name:       "pages_text_search",
		Keys: []IndexKeyContract{
			{Field: "title", Order: "text"},
			{Field: "slug", Order: "text"},
		},
	})
}

func assertIndexContract(t *testing.T, contracts map[string]IndexContract, expected IndexContract) {
	t.Helper()

	key := expected.Collection + "." + expected.Name
	actual, found := contracts[key]
	if !found {
		t.Fatalf("missing index contract %s", key)
	}

	if !indexContractsEqual(expected, actual) {
		t.Fatalf("index contract %s mismatch\nexpected: %+v\nactual:   %+v", key, expected, actual)
	}
}

func mustMarshalIndexKeys(t *testing.T, keys bson.D) bson.Raw {
	t.Helper()

	raw, err := bson.Marshal(keys)
	if err != nil {
		t.Fatalf("marshal index keys: %v", err)
	}

	return raw
}

func int32Pointer(value int32) *int32 {
	return &value
}
