package repository

import (
	"testing"

	"go.mongodb.org/mongo-driver/bson"
)

// TestWatchIndexModelsContainsUniqueAccountPageIndex verifies that watchIndexModels
// declares the {account_id, page_id} compound index as unique. This uniqueness is the
// real idempotency mechanism for Follow — a duplicate insert is silently swallowed.
func TestWatchIndexModelsContainsUniqueAccountPageIndex(t *testing.T) {
	t.Parallel()

	models := watchIndexModels()

	for _, m := range models {
		if m.Options == nil || m.Options.Name == nil || *m.Options.Name != indexWatchesAccountPageUnq {
			continue
		}

		if m.Options.Unique == nil || !*m.Options.Unique {
			t.Fatal("account+page watch index must be unique (idempotent Follow)")
		}

		keys, ok := m.Keys.(bson.D)
		if !ok || len(keys) != 2 {
			t.Fatalf("unique index keys = %v, want exactly 2 fields", m.Keys)
		}

		if keys[0].Key != watchAccountIDField || keys[1].Key != watchPageIDField {
			t.Fatalf("index fields = [%q, %q], want [%q, %q]",
				keys[0].Key, keys[1].Key, watchAccountIDField, watchPageIDField)
		}

		return
	}

	t.Fatalf("unique account+page watch index (name %q) not found in watchIndexModels()", indexWatchesAccountPageUnq)
}

func TestWatchIndexModelsCount(t *testing.T) {
	t.Parallel()

	models := watchIndexModels()

	if len(models) != 3 {
		t.Fatalf("watchIndexModels len = %d, want 3", len(models))
	}
}
