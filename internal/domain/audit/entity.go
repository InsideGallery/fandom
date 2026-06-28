package audit

import (
	"fmt"
	"strings"
	"time"
)

type Action string

const (
	ActionProposalApprove Action = "proposal.approve"
	ActionProposalReject  Action = "proposal.reject"
	ActionUserRoleChange  Action = "user.role_change"
	ActionUserScopeChange Action = "user.scope_change"
)

// Entry is a single append-only audit log record.
type Entry struct {
	ID         string    `json:"_id,omitempty" bson:"_id"`
	At         time.Time `json:"at" bson:"at"`
	ActorID    string    `json:"actor_id" bson:"actor_id"`
	ActorName  string    `json:"actor_name" bson:"actor_name"`
	Action     Action    `json:"action" bson:"action"`
	TargetType string    `json:"target_type" bson:"target_type"`
	TargetID   string    `json:"target_id" bson:"target_id"`
	Summary    string    `json:"summary,omitempty" bson:"summary,omitempty"`
}

func (e *Entry) Validate() error {
	if e == nil {
		return fmt.Errorf("%w: entry is required", ErrInvalidInput)
	}

	e.ActorID = strings.TrimSpace(e.ActorID)
	if e.ActorID == "" {
		return fmt.Errorf("%w: actor_id is required", ErrInvalidInput)
	}

	e.ActorName = strings.TrimSpace(e.ActorName)
	if e.ActorName == "" {
		return fmt.Errorf("%w: actor_name is required", ErrInvalidInput)
	}

	if e.Action == "" {
		return fmt.Errorf("%w: action is required", ErrInvalidInput)
	}

	e.TargetType = strings.TrimSpace(e.TargetType)
	if e.TargetType == "" {
		return fmt.Errorf("%w: target_type is required", ErrInvalidInput)
	}

	e.TargetID = strings.TrimSpace(e.TargetID)
	if e.TargetID == "" {
		return fmt.Errorf("%w: target_id is required", ErrInvalidInput)
	}

	return nil
}
