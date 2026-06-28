package handlers

import (
	"encoding/xml"
	"errors"
	"log/slog"
	"strings"
	"time"

	domainpage "github.com/InsideGallery/fandom/internal/domain/page"
	"github.com/gofiber/fiber/v3"
)

const (
	atomFeedMaxItems = 50
	atomNS           = "http://www.w3.org/2005/Atom"
	atomContentType  = "application/atom+xml; charset=utf-8"
)

type atomFeed struct {
	XMLName xml.Name    `xml:"feed"`
	XMLNS   string      `xml:"xmlns,attr"`
	Title   string      `xml:"title"`
	Links   []atomLink  `xml:"link"`
	ID      string      `xml:"id"`
	Updated string      `xml:"updated"`
	Entries []atomEntry `xml:"entry"`
}

type atomLink struct {
	Href string `xml:"href,attr"`
	Rel  string `xml:"rel,attr,omitempty"`
}

type atomAuthor struct {
	Name string `xml:"name"`
}

type atomEntry struct {
	ID      string     `xml:"id"`
	Title   string     `xml:"title"`
	Link    atomLink   `xml:"link"`
	Updated string     `xml:"updated"`
	Author  atomAuthor `xml:"author"`
	Summary string     `xml:"summary"`
}

// GetAtomFeed serves recent published revisions as an Atom 1.0 feed at GET /feed.atom.
// Supports optional ?lang= filter. Entry count is bounded by atomFeedMaxItems.
func (h *Handler) GetAtomFeed(c fiber.Ctx) error {
	if h == nil || h.pageService == nil {
		slog.Error("atom feed: page service not configured")
		return pageError(c, fiber.StatusInternalServerError, errors.New("feed not available"))
	}

	lang := strings.TrimSpace(c.Query("lang"))

	result, err := h.pageService.RecentRevisions(c.Context(), domainpage.RecentCursor{
		Limit: atomFeedMaxItems,
	})
	if err != nil {
		slog.Error("atom feed: failed to list recent revisions", "err", err)
		return pageError(c, fiber.StatusInternalServerError, errors.New("failed to build feed"))
	}

	ids := distinctPublishedByIDs(result.Revisions)
	authors := h.batchResolveAuthors(c.Context(), ids)

	feedURL := h.publicBaseURL + "/feed.atom"
	entries := make([]atomEntry, 0, len(result.Revisions))

	for _, rev := range result.Revisions {
		if rev == nil {
			continue
		}

		if lang != "" && rev.Language != lang {
			continue
		}

		authorName := rev.PublishedBy
		if a := authorFromMap(authors, rev.PublishedBy); a != nil && a.Name != "" {
			authorName = a.Name
		}

		pageURL := h.publicBaseURL + "/" + rev.Language + "/pages/" + rev.Slug
		entries = append(entries, atomEntry{
			ID:      pageURL + "#" + rev.ID,
			Title:   rev.Title,
			Link:    atomLink{Href: pageURL},
			Updated: rev.PublishedAt.UTC().Format(time.RFC3339),
			Author:  atomAuthor{Name: authorName},
			Summary: rev.Title,
		})
	}

	updated := time.Now().UTC().Format(time.RFC3339)
	if len(entries) > 0 {
		updated = entries[0].Updated
	}

	siteTitle := h.siteTitle
	if siteTitle == "" {
		siteTitle = "Wiki"
	}

	feed := atomFeed{
		XMLNS:   atomNS,
		Title:   siteTitle + " — Recent changes",
		Links:   []atomLink{{Href: feedURL, Rel: "self"}, {Href: h.publicBaseURL + "/"}},
		ID:      feedURL,
		Updated: updated,
		Entries: entries,
	}

	out, err := xml.MarshalIndent(feed, "", "  ")
	if err != nil {
		slog.Error("atom feed: marshal failed", "err", err)
		return pageError(c, fiber.StatusInternalServerError, errors.New("failed to encode feed"))
	}

	c.Status(fiber.StatusOK)
	c.Set(fiber.HeaderContentType, atomContentType)

	return c.Send(append([]byte(xml.Header), out...))
}
