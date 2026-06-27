package handlers

import (
	"github.com/InsideGallery/fandom/internal/domain/account"
	domainpage "github.com/InsideGallery/fandom/internal/domain/page"
)

// AuthorDTO is the JSON transport shape of a resolved revision author alongside published_by.
type AuthorDTO struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email,omitempty"`
}

func authorRefToDTO(ref account.AuthorRef) AuthorDTO {
	return AuthorDTO{ID: ref.ID, Name: ref.Name, Email: ref.Email}
}

// authorFromMap looks up an author by id; falls back to {id, name: id} when not resolved.
func authorFromMap(m map[string]*AuthorDTO, id string) *AuthorDTO {
	if id == "" {
		return nil
	}

	if dto, ok := m[id]; ok {
		return dto
	}

	return &AuthorDTO{ID: id, Name: id}
}

// LinkDTO is the JSON transport shape of a wiki link in page responses.
// Field names and omitempty rules match the prior pkg/markdown.Link json tags.
type LinkDTO struct {
	Target   string `json:"target"`
	Label    string `json:"label"`
	Slug     string `json:"slug,omitempty"`
	Title    string `json:"title,omitempty"`
	Href     string `json:"href,omitempty"`
	Heading  string `json:"heading,omitempty"`
	Resolved bool   `json:"resolved"`
}

// HeadingDTO is the JSON transport shape of a markdown heading in page responses.
type HeadingDTO struct {
	Level int    `json:"level"`
	Text  string `json:"text"`
	ID    string `json:"id"`
}

// InfoboxItemDTO is the JSON transport shape of a single infobox key/value pair.
type InfoboxItemDTO struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// CoverHeroDTO is the JSON transport shape of the cover/hero block.
type CoverHeroDTO struct {
	Title  string `json:"title,omitempty"`
	Kicker string `json:"kicker,omitempty"`
	Image  string `json:"image,omitempty"`
}

// InfoboxDTO is the JSON transport shape of a page infobox.
type InfoboxDTO struct {
	Items    []InfoboxItemDTO `json:"items"`
	Cover    CoverHeroDTO     `json:"cover,omitempty"`
	Metadata map[string]any   `json:"metadata,omitempty"`
}

func linksResponse(links []domainpage.RevisionLink) []LinkDTO {
	if links == nil {
		return []LinkDTO{}
	}

	result := make([]LinkDTO, 0, len(links))
	for _, l := range links {
		result = append(result, LinkDTO{
			Target:   l.Target,
			Label:    l.Label,
			Slug:     l.Slug,
			Title:    l.Title,
			Href:     l.Href,
			Heading:  l.Heading,
			Resolved: l.Resolved,
		})
	}

	return result
}

func headingsResponse(headings []domainpage.RevisionHeading) []HeadingDTO {
	if headings == nil {
		return []HeadingDTO{}
	}

	result := make([]HeadingDTO, 0, len(headings))
	for _, h := range headings {
		result = append(result, HeadingDTO{
			Level: h.Level,
			Text:  h.Text,
			ID:    h.ID,
		})
	}

	return result
}

func infoboxResponse(infobox domainpage.RevisionInfobox) InfoboxDTO {
	items := make([]InfoboxItemDTO, 0, len(infobox.Items))
	for _, item := range infobox.Items {
		items = append(items, InfoboxItemDTO{Key: item.Key, Value: item.Value})
	}

	return InfoboxDTO{
		Items:    items,
		Cover:    CoverHeroDTO{Title: infobox.Cover.Title, Kicker: infobox.Cover.Kicker, Image: infobox.Cover.Image},
		Metadata: infobox.Metadata,
	}
}
