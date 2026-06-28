package repository

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/InsideGallery/fandom/internal/domain/account"
	"github.com/InsideGallery/fandom/pkg/validate"
	"go.mongodb.org/mongo-driver/bson"
)

func TestListAccountsFilterRoleMatch(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		role    string
		wantLen int
		wantKey string
		wantVal string
	}{
		{name: "empty role returns empty filter", role: "", wantLen: 0},
		{name: "moderator role returns role_id match", role: "moderator", wantLen: 1, wantKey: "role_id", wantVal: "moderator"},
		{name: "contributor role returns role_id match", role: "contributor", wantLen: 1, wantKey: "role_id", wantVal: "contributor"},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			filter := listAccountsFilter(tt.role)

			if len(filter) != tt.wantLen {
				t.Fatalf("filter len = %d, want %d", len(filter), tt.wantLen)
			}

			if tt.wantLen > 0 {
				if filter[0].Key != tt.wantKey {
					t.Fatalf("filter key = %q, want %q", filter[0].Key, tt.wantKey)
				}

				if filter[0].Value != tt.wantVal {
					t.Fatalf("filter value = %v, want %q", filter[0].Value, tt.wantVal)
				}
			}
		})
	}
}

func TestAccountsNamesByIDsEmptyInputReturnsEmptyMap(t *testing.T) {
	t.Parallel()

	store := NewAccounts(nil)
	result, err := store.NamesByIDs(context.Background(), []string{})
	if err != nil {
		t.Fatalf("unexpected error for empty ids: %v", err)
	}

	if len(result) != 0 {
		t.Fatalf("expected empty result, got %d entries", len(result))
	}
}

func TestAccountsNamesByIDsNilDBReturnsError(t *testing.T) {
	t.Parallel()

	store := NewAccounts(nil)
	_, err := store.NamesByIDs(context.Background(), []string{"some-id"})
	if err == nil {
		t.Fatal("expected error when db is nil, got nil")
	}
}

func TestAccountsEmailIndexModelIsUnique(t *testing.T) {
	t.Parallel()

	model := accountsEmailIndexModel()

	if *model.Options.Name != indexAccountsEmail {
		t.Fatalf("index name = %q, want %q", *model.Options.Name, indexAccountsEmail)
	}

	if model.Options.Unique == nil || !*model.Options.Unique {
		t.Fatal("expected unique email index")
	}
}

func TestDeduplicateIDsRemovesDuplicates(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		input []string
		wantN int
	}{
		{name: "no duplicates", input: []string{"a", "b", "c"}, wantN: 3},
		{name: "all same", input: []string{"x", "x", "x"}, wantN: 1},
		{name: "mixed", input: []string{"a", "b", "a", "c", "b"}, wantN: 3},
		{name: "empty", input: []string{}, wantN: 0},
	}

	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := deduplicateIDs(tt.input)

			if len(got) != tt.wantN {
				t.Fatalf("deduplicateIDs(%v) len = %d, want %d", tt.input, len(got), tt.wantN)
			}

			seen := make(map[string]struct{})
			for _, id := range got {
				if _, dup := seen[id]; dup {
					t.Fatalf("deduplicateIDs returned duplicate %q", id)
				}
				seen[id] = struct{}{}
			}
		})
	}
}

func TestNamesByIDsFilterBatchesAllIDs(t *testing.T) {
	t.Parallel()

	ids := []string{"id-1", "id-2", "id-3"}
	filter := namesByIDsFilter(ids)

	if len(filter) != 1 || filter[0].Key != "_id" {
		t.Fatalf("filter = %v, want {_id: {$in: [...]}}", filter)
	}

	cond, ok := filter[0].Value.(bson.D)
	if !ok || len(cond) != 1 || cond[0].Key != "$in" {
		t.Fatalf("filter._id = %v, want {$in: [...]}", filter[0].Value)
	}

	inList, ok := cond[0].Value.([]string)
	if !ok {
		t.Fatalf("$in value type = %T, want []string", cond[0].Value)
	}

	if len(inList) != len(ids) {
		t.Fatalf("$in list len = %d, want %d", len(inList), len(ids))
	}
}

func TestAccountsValidationRejectsInvalidInputsBeforeDB(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store := NewAccounts(nil)

	tests := []struct {
		name string
		run  func() error
	}{
		{
			name: "nil account",
			run: func() error {
				return store.CreateAccount(ctx, nil)
			},
		},
		{
			name: "empty email lookup",
			run: func() error {
				_, err := store.GetByEmail(ctx, "")
				return err
			},
		},
		{
			name: "too long email lookup",
			run: func() error {
				_, err := store.GetByEmail(ctx, strings.Repeat("a", validate.MaxEmailLength)+"@example.com")
				return err
			},
		},
		{
			name: "empty id lookup",
			run: func() error {
				_, err := store.GetByID(ctx, "")
				return err
			},
		},
		{
			name: "negative list offset",
			run: func() error {
				_, err := store.ListAccounts(ctx, -1, 10, "")
				return err
			},
		},
		{
			name: "zero list limit",
			run: func() error {
				_, err := store.ListAccounts(ctx, 0, 0, "")
				return err
			},
		},
		{
			name: "empty role id update",
			run: func() error {
				return store.UpdateRole(ctx, "account-1", "")
			},
		},
		{
			name: "empty extra scope",
			run: func() error {
				return store.SetExtraScopes(ctx, "account-1", []string{""})
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := tt.run()
			if !errors.Is(err, account.ErrInvalidInput) {
				t.Fatalf("error = %v, want %v", err, account.ErrInvalidInput)
			}
		})
	}
}
