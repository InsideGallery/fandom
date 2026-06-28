package audit

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
)

const (
	DefaultListLimit = 25
	MaxListLimit     = 100
)

type Service struct {
	repo Repository
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

type RecordInput struct {
	ActorID    string
	ActorName  string
	Action     Action
	TargetType string
	TargetID   string
	Summary    string
}

type ListResult struct {
	Entries    []*Entry
	NextBefore time.Time // zero when there is no next page
}

func (s *Service) Record(ctx context.Context, input RecordInput) error {
	if s == nil || s.repo == nil {
		return fmt.Errorf("%w: audit repository is required", ErrInvalidInput)
	}

	id, err := generateID()
	if err != nil {
		return fmt.Errorf("generate audit entry id: %w", err)
	}

	entry := &Entry{
		ID:         id,
		At:         time.Now().UTC(),
		ActorID:    strings.TrimSpace(input.ActorID),
		ActorName:  strings.TrimSpace(input.ActorName),
		Action:     input.Action,
		TargetType: strings.TrimSpace(input.TargetType),
		TargetID:   strings.TrimSpace(input.TargetID),
		Summary:    strings.TrimSpace(input.Summary),
	}

	if err = entry.Validate(); err != nil {
		return err
	}

	return s.repo.Append(ctx, entry)
}

func (s *Service) List(ctx context.Context, cursor Cursor) (ListResult, error) {
	if s == nil || s.repo == nil {
		return ListResult{}, fmt.Errorf("%w: audit repository is required", ErrInvalidInput)
	}

	normalized := normalizeCursor(cursor)

	entries, err := s.repo.ListBefore(ctx, normalized)
	if err != nil {
		return ListResult{}, err
	}

	result := ListResult{Entries: entries}
	if len(entries) >= normalized.Limit && len(entries) > 0 {
		result.NextBefore = entries[len(entries)-1].At
	}

	return result, nil
}

func normalizeCursor(cursor Cursor) Cursor {
	limit := cursor.Limit
	if limit <= 0 {
		limit = DefaultListLimit
	}

	if limit > MaxListLimit {
		limit = MaxListLimit
	}

	return Cursor{
		Before: cursor.Before,
		Limit:  limit,
	}
}

func generateID() (string, error) {
	buf := make([]byte, 12)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}

	return hex.EncodeToString(buf), nil
}
