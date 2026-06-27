package repository

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/InsideGallery/fandom/internal/domain/account"
	"github.com/InsideGallery/fandom/pkg/validate"
)

func TestRolesNameIndexModelIsUnique(t *testing.T) {
	t.Parallel()

	model := rolesNameIndexModel()

	if *model.Options.Name != indexRolesName {
		t.Fatalf("index name = %q, want %q", *model.Options.Name, indexRolesName)
	}

	if model.Options.Unique == nil || !*model.Options.Unique {
		t.Fatal("expected unique role name index")
	}
}

func TestRolesValidationRejectsInvalidInputsBeforeDB(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store := NewRoles(nil)

	tests := []struct {
		name string
		run  func() error
	}{
		{
			name: "empty id lookup",
			run: func() error {
				_, err := store.GetByID(ctx, "")
				return err
			},
		},
		{
			name: "too long id lookup",
			run: func() error {
				_, err := store.GetByID(ctx, strings.Repeat("x", validate.MaxIDLength+1))
				return err
			},
		},
		{
			name: "empty name lookup",
			run: func() error {
				_, err := store.GetByName(ctx, "")
				return err
			},
		},
		{
			name: "too long name lookup",
			run: func() error {
				_, err := store.GetByName(ctx, strings.Repeat("x", validate.MaxIDLength+1))
				return err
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
