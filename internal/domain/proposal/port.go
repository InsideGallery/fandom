package proposal

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/InsideGallery/fandom/pkg/validate"
)

type Cursor struct {
	LastID string
	Limit  int
	// Language, when set, restricts the pending queue to proposals targeting that
	// content language (new proposals by their language; edit proposals by the
	// denormalized page language).
	Language string
}

type Decision struct {
	Status      Status
	ModeratorID string
	DecidedAt   time.Time
}

func (d *Decision) Normalize() error {
	if d == nil {
		return fmt.Errorf("%w: decision is required", ErrInvalidInput)
	}

	d.ModeratorID = strings.TrimSpace(d.ModeratorID)
	if err := validate.MongoID(d.ModeratorID); err != nil {
		return fmt.Errorf("%w: moderator_id: %w", ErrInvalidInput, err)
	}

	d.Status = Status(strings.TrimSpace(string(d.Status)))
	if d.Status != StatusApproved && d.Status != StatusRejected {
		return fmt.Errorf("%w: status must be approved or rejected", ErrInvalidInput)
	}

	if d.DecidedAt.IsZero() {
		return fmt.Errorf("%w: decided_at is required", ErrInvalidInput)
	}

	return nil
}

type ProposalRepository interface {
	Create(ctx context.Context, proposal *Proposal) error
	ListPending(ctx context.Context, cursor Cursor) ([]*Proposal, error)
	GetByID(ctx context.Context, id string) (*Proposal, error)
	Decide(ctx context.Context, id string, decision Decision) (*Proposal, error)
}
