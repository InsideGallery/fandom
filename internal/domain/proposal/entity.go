package proposal

import (
	"fmt"
	"strings"
	"time"

	domainpage "github.com/InsideGallery/fandom/internal/domain/page"
	"github.com/InsideGallery/fandom/pkg/validate"
)

const (
	SummaryMaxLength = 512
)

type Kind string

const (
	KindNew  Kind = "new"
	KindEdit Kind = "edit"
)

type Status string

const (
	StatusPending  Status = "pending"
	StatusApproved Status = "approved"
	StatusRejected Status = "rejected"
)

// Proposal is an untrusted contributor change request awaiting moderation.
type Proposal struct {
	ID               string     `json:"_id,omitempty" bson:"_id" validate:"required,max=128"`
	Kind             Kind       `json:"kind" bson:"kind" validate:"required,oneof=new edit"`
	PageID           string     `json:"page_id,omitempty" bson:"page_id,omitempty" validate:"omitempty,max=128"`
	BaseRevision     string     `json:"base_revision,omitempty" bson:"base_revision,omitempty" validate:"omitempty,max=128"`
	ProposedMarkdown string     `json:"proposed_markdown" bson:"proposed_markdown" validate:"required,max=1048576"`
	Status           Status     `json:"status" bson:"status" validate:"required,oneof=pending approved rejected"`
	AuthorID         string     `json:"author_id" bson:"author_id" validate:"required,max=128"`
	ModeratorID      string     `json:"moderator_id,omitempty" bson:"moderator_id,omitempty" validate:"omitempty,max=128"`
	DecidedAt        *time.Time `json:"decided_at,omitempty" bson:"decided_at,omitempty"`
	Summary          string     `json:"summary,omitempty" bson:"summary,omitempty" validate:"omitempty,max=512"`
	Title            string     `json:"title,omitempty" bson:"title,omitempty" validate:"omitempty,max=256"`
	Slug             string     `json:"slug,omitempty" bson:"slug,omitempty" validate:"omitempty,max=256"`
	// Language is the BCP-47 content language for the target page (new proposals only).
	Language         string    `json:"language,omitempty" bson:"language,omitempty" validate:"omitempty,max=10"`
	TranslationGroup string    `json:"translation_group,omitempty" bson:"translation_group,omitempty" validate:"omitempty,max=128"`
	Categories       []string  `json:"categories,omitempty" bson:"categories,omitempty" validate:"dive,max=128"`
	CreatedAt        time.Time `json:"created_at" bson:"created_at"`
	UpdatedAt        time.Time `json:"updated_at" bson:"updated_at"`
}

func (p *Proposal) Validate() error {
	return validate.Struct(p)
}

func (p *Proposal) NormalizeForCreate() error {
	if p == nil {
		return fmt.Errorf("%w: proposal is required", ErrInvalidInput)
	}

	p.ID = strings.TrimSpace(p.ID)
	if err := validate.MongoID(p.ID); err != nil {
		return fmt.Errorf("%w: proposal id: %w", ErrInvalidInput, err)
	}

	p.Kind = Kind(strings.TrimSpace(string(p.Kind)))
	if p.Kind != KindNew && p.Kind != KindEdit {
		return fmt.Errorf("%w: kind must be new or edit", ErrInvalidInput)
	}

	p.AuthorID = strings.TrimSpace(p.AuthorID)
	if err := validate.MongoID(p.AuthorID); err != nil {
		return fmt.Errorf("%w: author_id: %w", ErrInvalidInput, err)
	}

	if strings.TrimSpace(p.ProposedMarkdown) == "" {
		return fmt.Errorf("%w: proposed_markdown is required", ErrInvalidInput)
	}

	if err := validate.MongoStringValue(p.ProposedMarkdown, domainpage.MarkdownMaxLength); err != nil {
		return fmt.Errorf("%w: proposed_markdown: %w", ErrInvalidInput, err)
	}

	p.Summary = strings.TrimSpace(p.Summary)
	if err := validate.MongoStringValue(p.Summary, SummaryMaxLength); err != nil {
		return fmt.Errorf("%w: summary: %w", ErrInvalidInput, err)
	}

	if err := p.normalizeTarget(); err != nil {
		return err
	}

	p.Status = StatusPending
	p.ModeratorID = ""
	p.DecidedAt = nil

	if err := p.Validate(); err != nil {
		return fmt.Errorf("%w: proposal: %w", ErrInvalidInput, err)
	}

	return nil
}

func (p *Proposal) IsPending() bool {
	return p != nil && p.Status == StatusPending
}

func (p *Proposal) normalizeTarget() error {
	switch p.Kind {
	case KindNew:
		p.PageID = ""
		p.BaseRevision = ""

		p.Title = strings.TrimSpace(p.Title)
		if p.Title == "" {
			return fmt.Errorf("%w: title is required for new proposal", ErrInvalidInput)
		}

		p.Slug = domainpage.NormalizeSlug(p.Slug, p.Title)
		if p.Slug == "" {
			return fmt.Errorf("%w: slug is required for new proposal", ErrInvalidInput)
		}

		if err := validate.MongoStringValue(p.Slug, domainpage.SlugMaxLength); err != nil {
			return fmt.Errorf("%w: slug: %w", ErrInvalidInput, err)
		}

		p.Language = strings.TrimSpace(p.Language)
		if p.Language == "" {
			p.Language = domainpage.DefaultLanguage
		}

		if err := domainpage.ValidateLanguage(p.Language); err != nil {
			return fmt.Errorf("%w: language: %w", ErrInvalidInput, err)
		}

		p.TranslationGroup = strings.TrimSpace(p.TranslationGroup)

	case KindEdit:
		p.Slug = ""
		p.TranslationGroup = ""

		// Title and Language are denormalized from the target page by the caller, so the
		// moderation queue can show the page title and filter by content language.
		p.Title = strings.TrimSpace(p.Title)
		p.Language = strings.TrimSpace(p.Language)

		if p.Language != "" {
			if err := domainpage.ValidateLanguage(p.Language); err != nil {
				return fmt.Errorf("%w: language: %w", ErrInvalidInput, err)
			}
		}

		p.PageID = strings.TrimSpace(p.PageID)
		if err := validate.MongoID(p.PageID); err != nil {
			return fmt.Errorf("%w: page_id: %w", ErrInvalidInput, err)
		}

		p.BaseRevision = strings.TrimSpace(p.BaseRevision)
		if p.BaseRevision != "" {
			if err := validate.MongoID(p.BaseRevision); err != nil {
				return fmt.Errorf("%w: base_revision: %w", ErrInvalidInput, err)
			}
		}
	}

	return nil
}
