package notification

import "time"

// Kind classifies what triggered a notification.
type Kind string

const (
	KindProposalApproved Kind = "proposal.approved"
	KindProposalRejected Kind = "proposal.rejected"
	KindPagePublished    Kind = "page.published"
)

// Notification is a single in-app inbox entry for an account.
type Notification struct {
	ID         string    `json:"_id,omitempty" bson:"_id"`
	AccountID  string    `json:"account_id" bson:"account_id"`
	Kind       Kind      `json:"kind" bson:"kind"`
	TargetType string    `json:"target_type" bson:"target_type"`
	TargetID   string    `json:"target_id" bson:"target_id"`
	Summary    string    `json:"summary" bson:"summary"`
	Read       bool      `json:"read" bson:"read"`
	CreatedAt  time.Time `json:"created_at" bson:"created_at"`
}
