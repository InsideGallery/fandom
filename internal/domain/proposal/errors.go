package proposal

import "errors"

var (
	ErrInvalidInput             = errors.New("invalid proposal input")
	ErrProposalAlreadyExists    = errors.New("proposal already exists")
	ErrProposalNotFound         = errors.New("proposal not found")
	ErrProposalDecisionConflict = errors.New("proposal decision conflict")
)
