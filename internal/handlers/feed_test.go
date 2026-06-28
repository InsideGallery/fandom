package handlers

import (
	"encoding/xml"
	"net/http"
	"strings"
	"testing"
	"time"

	domainpage "github.com/InsideGallery/fandom/internal/domain/page"
)

func TestGetAtomFeedReturnsWellFormedAtom(t *testing.T) {
	t.Parallel()

	app, revisions := newActivityHandlerFixture(t)

	base := time.Date(2026, 6, 20, 12, 0, 0, 0, time.UTC)
	revisions.revisions = []*domainpage.PageRevision{
		{ID: "rev-2", PageID: "page-1", Slug: "akkardion", Title: "Аккардион v2", Language: "ru", PublishedBy: "mod-1", PublishedAt: base.Add(time.Hour)},
		{ID: "rev-1", PageID: "page-1", Slug: "akkardion", Title: "Аккардион", Language: "ru", PublishedBy: "mod-1", PublishedAt: base},
	}

	resp, body := pageRequest(t, app, "/feed.atom")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusOK, body)
	}

	var feed atomFeed
	if err := xml.Unmarshal(body, &feed); err != nil {
		t.Fatalf("parse atom XML: %v\nbody: %s", err, body)
	}

	if feed.XMLNS != atomNS {
		t.Fatalf("xmlns = %q, want %q", feed.XMLNS, atomNS)
	}

	if len(feed.Entries) != 2 {
		t.Fatalf("entries = %d, want 2", len(feed.Entries))
	}

	first := feed.Entries[0]
	if first.Title != "Аккардион v2" {
		t.Fatalf("first entry title = %q, want %q", first.Title, "Аккардион v2")
	}

	if first.ID == "" {
		t.Fatal("entry id must be non-empty")
	}

	if first.Link.Href == "" {
		t.Fatal("entry link href must be non-empty")
	}

	if first.Updated == "" {
		t.Fatal("entry updated must be non-empty")
	}
}

func TestGetAtomFeedContentType(t *testing.T) {
	t.Parallel()

	app, _ := newActivityHandlerFixture(t)

	resp, _ := pageRequest(t, app, "/feed.atom")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusOK)
	}

	got := resp.Header.Get("Content-Type")
	if got != atomContentType {
		t.Fatalf("Content-Type = %q, want %q", got, atomContentType)
	}
}

func TestGetAtomFeedRouteReachableNotSPASwallowed(t *testing.T) {
	t.Parallel()

	app, revisions := newActivityHandlerFixture(t)

	revisions.revisions = []*domainpage.PageRevision{
		{ID: "rev-1", PageID: "page-1", Slug: "main", Title: "Main", Language: "en", PublishedBy: "mod-1", PublishedAt: time.Now().UTC()},
	}

	resp, body := pageRequest(t, app, "/feed.atom")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusOK, body)
	}

	// If the SPA swallowed the route it would serve index.html with <div id="root">.
	if strings.Contains(string(body), `<div id="root">`) {
		t.Fatal("response looks like SPA HTML — /feed.atom was swallowed by the SPA catch-all")
	}

	// Must be parseable as valid Atom XML.
	var feed atomFeed
	if err := xml.Unmarshal(body, &feed); err != nil {
		t.Fatalf("expected Atom XML but got parse error: %v\nbody: %s", err, body)
	}
}

func TestGetAtomFeedLangFilterReturnsOnlyMatchingLanguage(t *testing.T) {
	t.Parallel()

	app, revisions := newActivityHandlerFixture(t)

	base := time.Date(2026, 6, 20, 12, 0, 0, 0, time.UTC)
	revisions.revisions = []*domainpage.PageRevision{
		{ID: "rev-ru", PageID: "page-1", Slug: "akkardion", Title: "Аккардион (ru)", Language: "ru", PublishedBy: "mod-1", PublishedAt: base.Add(time.Hour)},
		{ID: "rev-en", PageID: "page-2", Slug: "akkardion", Title: "Akkardion (en)", Language: "en", PublishedBy: "mod-1", PublishedAt: base},
	}

	resp, body := pageRequest(t, app, "/feed.atom?lang=ru")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusOK, body)
	}

	var feed atomFeed
	if err := xml.Unmarshal(body, &feed); err != nil {
		t.Fatalf("parse atom XML: %v\nbody: %s", err, body)
	}

	if len(feed.Entries) != 1 {
		t.Fatalf("entries = %d, want 1 (only ru)", len(feed.Entries))
	}

	if feed.Entries[0].Title != "Аккардион (ru)" {
		t.Fatalf("entry title = %q, want Аккардион (ru)", feed.Entries[0].Title)
	}
}

func TestGetAtomFeedEmptyWhenNoRevisions(t *testing.T) {
	t.Parallel()

	app, _ := newActivityHandlerFixture(t)

	resp, body := pageRequest(t, app, "/feed.atom")
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", resp.StatusCode, http.StatusOK, body)
	}

	var feed atomFeed
	if err := xml.Unmarshal(body, &feed); err != nil {
		t.Fatalf("parse atom XML: %v\nbody: %s", err, body)
	}

	if len(feed.Entries) != 0 {
		t.Fatalf("entries = %d, want 0 for empty repo", len(feed.Entries))
	}

	if feed.Updated == "" {
		t.Fatal("updated must be non-empty even with no entries")
	}
}
