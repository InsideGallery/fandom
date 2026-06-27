package repository

import (
	"context"
	"errors"
	"testing"
	"time"

	domainproposal "github.com/InsideGallery/fandom/internal/domain/proposal"
	"go.mongodb.org/mongo-driver/bson"
)

func TestProposalsStatusIDIndexModel(t *testing.T) {
	t.Parallel()

	model := proposalsStatusIDIndexModel()

	if *model.Options.Name != indexProposalsStatusID {
		t.Fatalf("index name = %q, want %q", *model.Options.Name, indexProposalsStatusID)
	}

	keys, ok := model.Keys.(bson.D)
	if !ok {
		t.Fatalf("keys = %#v, want bson.D", model.Keys)
	}

	if len(keys) != 2 {
		t.Fatalf("keys length = %d, want 2", len(keys))
	}

	if keys[0].Key != proposalStatusField || keys[0].Value != 1 {
		t.Fatalf("first key = %#v, want status ascending", keys[0])
	}

	if keys[1].Key != "_id" || keys[1].Value != 1 {
		t.Fatalf("second key = %#v, want _id ascending", keys[1])
	}
}

func TestProposalsValidationRejectsInvalidInputsBeforeDB(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	store := NewProposals(nil)

	tests := []struct {
		name string
		run  func() error
	}{
		{
			name: "nil create",
			run: func() error {
				return store.Create(ctx, nil)
			},
		},
		{
			name: "missing new page title",
			run: func() error {
				proposal := validRepositoryProposal()
				proposal.Title = ""

				return store.Create(ctx, proposal)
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
			name: "zero pending list limit",
			run: func() error {
				_, err := store.ListPending(ctx, domainproposal.Cursor{Limit: 0})
				return err
			},
		},
		{
			name: "invalid pending list cursor",
			run: func() error {
				_, err := store.ListPending(ctx, domainproposal.Cursor{LastID: "\n", Limit: 10})
				return err
			},
		},
		{
			name: "empty decision id",
			run: func() error {
				_, err := store.Decide(ctx, "", validRepositoryDecision())
				return err
			},
		},
		{
			name: "pending decision status",
			run: func() error {
				decision := validRepositoryDecision()
				decision.Status = domainproposal.StatusPending

				_, err := store.Decide(ctx, "proposal-1", decision)
				return err
			},
		},
		{
			name: "missing moderator",
			run: func() error {
				decision := validRepositoryDecision()
				decision.ModeratorID = ""

				_, err := store.Decide(ctx, "proposal-1", decision)
				return err
			},
		},
		{
			name: "missing decision time",
			run: func() error {
				decision := validRepositoryDecision()
				decision.DecidedAt = time.Time{}

				_, err := store.Decide(ctx, "proposal-1", decision)
				return err
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := tt.run()
			if !errors.Is(err, domainproposal.ErrInvalidInput) {
				t.Fatalf("error = %v, want %v", err, domainproposal.ErrInvalidInput)
			}
		})
	}
}

func TestProposalListPendingQueryUsesPendingStatusAndCursor(t *testing.T) {
	t.Parallel()

	filter, findOptions, err := proposalListPendingQuery(domainproposal.Cursor{
		LastID: "proposal-1",
		Limit:  25,
	})
	if err != nil {
		t.Fatalf("proposalListPendingQuery() error = %v", err)
	}

	if filter[proposalStatusField] != proposalPendingStatus {
		t.Fatalf("filter status = %#v, want pending", filter[proposalStatusField])
	}

	if filter["_id"].(bson.M)["$gt"] != "proposal-1" {
		t.Fatalf("filter = %#v, want _id > proposal-1", filter)
	}

	if findOptions.Limit == nil || *findOptions.Limit != 25 {
		t.Fatalf("limit = %v, want 25", findOptions.Limit)
	}
}

func TestProposalDecisionFilterRequiresPendingStatus(t *testing.T) {
	t.Parallel()

	filter := proposalDecisionFilter("proposal-1")

	if len(filter) != 2 {
		t.Fatalf("filter = %#v, want two conditions", filter)
	}

	if filter[0].Key != "_id" || filter[0].Value != "proposal-1" {
		t.Fatalf("filter[0] = %#v, want proposal id condition", filter[0])
	}

	if filter[1].Key != proposalStatusField || filter[1].Value != proposalPendingStatus {
		t.Fatalf("filter[1] = %#v, want pending status precondition", filter[1])
	}
}

func TestProposalDecisionUpdateStoresDecisionMetadata(t *testing.T) {
	t.Parallel()

	decidedAt := time.Date(2026, 6, 20, 12, 0, 0, 0, time.UTC)
	update := proposalDecisionUpdate(domainproposal.Decision{
		Status:      domainproposal.StatusRejected,
		ModeratorID: "moderator-1",
		DecidedAt:   decidedAt,
	})

	if update[0].Key != "$set" {
		t.Fatalf("update = %#v, want $set", update)
	}

	fields := update[0].Value.(bson.D)
	values := make(map[string]any, len(fields))
	for _, field := range fields {
		values[field.Key] = field.Value
	}

	if values[proposalStatusField] != proposalRejectedStatus {
		t.Fatalf("status = %v, want rejected", values[proposalStatusField])
	}

	if values[proposalModeratorField] != "moderator-1" {
		t.Fatalf("moderator_id = %v, want moderator-1", values[proposalModeratorField])
	}

	if values[proposalDecidedAtField] != decidedAt {
		t.Fatalf("decided_at = %v, want %v", values[proposalDecidedAtField], decidedAt)
	}

	if values[proposalUpdatedAtField] != decidedAt {
		t.Fatalf("updated_at = %v, want decision time", values[proposalUpdatedAtField])
	}
}

func validRepositoryProposal() *domainproposal.Proposal {
	now := time.Now().UTC()

	return &domainproposal.Proposal{
		ID:               "proposal-1",
		Kind:             domainproposal.KindNew,
		ProposedMarkdown: "content",
		Status:           domainproposal.StatusPending,
		AuthorID:         "author-1",
		Summary:          "summary",
		Title:            "Аккардион",
		Slug:             "Аккардион",
		CreatedAt:        now,
		UpdatedAt:        now,
	}
}

func validRepositoryDecision() domainproposal.Decision {
	return domainproposal.Decision{
		Status:      domainproposal.StatusApproved,
		ModeratorID: "moderator-1",
		DecidedAt:   time.Now().UTC(),
	}
}
