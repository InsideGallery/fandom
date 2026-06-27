package repository

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/InsideGallery/fandom/internal/domain/account"
	"github.com/InsideGallery/fandom/pkg/validate"
)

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
				_, err := store.ListAccounts(ctx, -1, 10)
				return err
			},
		},
		{
			name: "zero list limit",
			run: func() error {
				_, err := store.ListAccounts(ctx, 0, 0)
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
