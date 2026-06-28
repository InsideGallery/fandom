package graph

import (
	"context"
	"errors"
	"slices"
	"testing"

	domainpage "github.com/InsideGallery/fandom/internal/domain/page"
	"github.com/InsideGallery/fandom/pkg/markdown"
)

type graphTestRepository struct {
	pages []PageLinks
	err   error
}

func (r *graphTestRepository) ListOutboundLinks(_ context.Context, _ string) ([]PageLinks, error) {
	if r.err != nil {
		return nil, r.err
	}

	return r.pages, nil
}

func TestFullBuildsAdjacencyBacklinksCountsAndMissingNodes(t *testing.T) {
	t.Parallel()

	service := NewService(&graphTestRepository{pages: graphTestPages()})

	got, err := service.Full(context.Background(), "")
	if err != nil {
		t.Fatalf("Full() error = %v", err)
	}

	alpha := requireNode(t, got, "alpha")
	if alpha.OutboundCount != 2 || alpha.InboundCount != 1 || alpha.Missing || alpha.Stub {
		t.Fatalf("alpha = %#v, want outbound 2 inbound 1 non-missing published page", alpha)
	}

	beta := requireNode(t, got, "beta")
	if beta.OutboundCount != 1 || beta.InboundCount != 1 {
		t.Fatalf("beta = %#v, want outbound 1 inbound 1", beta)
	}

	stub := requireNode(t, got, "stub")
	if !stub.Missing || !stub.Stub {
		t.Fatalf("stub = %#v, want real missing stub page", stub)
	}

	missing := requireNode(t, got, "Missing Page")
	if !missing.Missing || missing.Stub || missing.Title != "Missing Page" {
		t.Fatalf("missing = %#v, want synthetic missing node", missing)
	}

	if !sameStrings(got.Adjacency["alpha"], []string{"Missing Page", "beta"}) {
		t.Fatalf("alpha adjacency = %#v, want Missing Page and beta", got.Adjacency["alpha"])
	}

	if !sameStrings(got.Backlinks["Missing Page"], []string{"alpha"}) {
		t.Fatalf("missing backlinks = %#v, want alpha", got.Backlinks["Missing Page"])
	}

	if len(got.Edges) != 3 {
		t.Fatalf("edges = %#v, want 3 unique edges", got.Edges)
	}
}

func TestNeighborhoodReturnsOneHopGraphAndBacklinks(t *testing.T) {
	t.Parallel()

	service := NewService(&graphTestRepository{pages: graphTestPages()})

	got, err := service.Neighborhood(context.Background(), "beta")
	if err != nil {
		t.Fatalf("Neighborhood() error = %v", err)
	}

	if got.Center.ID != "beta" {
		t.Fatalf("center = %#v, want beta", got.Center)
	}

	if len(got.Backlinks) != 1 || got.Backlinks[0].ID != "alpha" {
		t.Fatalf("backlinks = %#v, want alpha", got.Backlinks)
	}

	if requireNode(t, got.Graph, "alpha").OutboundCount != 2 {
		t.Fatalf("alpha in neighborhood should retain full-graph counts")
	}

	if findNode(got.Graph, "Missing Page") != nil {
		t.Fatalf("neighborhood nodes = %#v, did not expect alpha's non-center target", got.Graph.Nodes)
	}

	if !sameStrings(got.Graph.Adjacency["alpha"], []string{"beta"}) {
		t.Fatalf("alpha local adjacency = %#v, want only beta", got.Graph.Adjacency["alpha"])
	}
}

func TestNeighborhoodReturnsPageNotFoundForUnknownSlug(t *testing.T) {
	t.Parallel()

	service := NewService(&graphTestRepository{pages: graphTestPages()})

	_, err := service.Neighborhood(context.Background(), "unknown")
	if !errors.Is(err, domainpage.ErrPageNotFound) {
		t.Fatalf("error = %v, want %v", err, domainpage.ErrPageNotFound)
	}
}

func TestServiceRequiresRepository(t *testing.T) {
	t.Parallel()

	_, err := (*Service)(nil).Full(context.Background(), "")
	if !errors.Is(err, domainpage.ErrInvalidInput) {
		t.Fatalf("nil service error = %v, want %v", err, domainpage.ErrInvalidInput)
	}

	_, err = NewService(nil).Full(context.Background(), "")
	if !errors.Is(err, domainpage.ErrInvalidInput) {
		t.Fatalf("nil repository error = %v, want %v", err, domainpage.ErrInvalidInput)
	}
}

func TestRelevantLinksRankingMutualFirst(t *testing.T) {
	t.Parallel()

	pages := []PageLinks{
		{
			ID: "page-center", Slug: "center", Title: "Center", CurrentRevision: "rev-c",
			Links: []markdown.Link{
				{Target: "mutual-a", Slug: "mutual-a", Title: "Mutual A", Resolved: true},
				{Target: "mutual-b", Slug: "mutual-b", Title: "Mutual B", Resolved: true},
				{Target: "outbound", Slug: "outbound", Title: "Outbound", Resolved: true},
				{Target: "missing-page", Title: "Missing Page", Resolved: false},
			},
		},
		{
			ID: "page-mutual-a", Slug: "mutual-a", Title: "Mutual A", CurrentRevision: "rev-ma",
			Links: []markdown.Link{{Target: "center", Slug: "center", Resolved: true}},
		},
		{
			ID: "page-mutual-b", Slug: "mutual-b", Title: "Mutual B", CurrentRevision: "rev-mb",
			Links: []markdown.Link{{Target: "center", Slug: "center", Resolved: true}},
		},
		{
			ID: "page-inbound", Slug: "inbound", Title: "Inbound Only", CurrentRevision: "rev-ib",
			Links: []markdown.Link{{Target: "center", Slug: "center", Resolved: true}},
		},
		{ID: "page-outbound", Slug: "outbound", Title: "Outbound", CurrentRevision: "rev-ob"},
		{ID: "page-stub", Slug: "stub-page", Title: "Stub"},
	}

	service := NewService(&graphTestRepository{pages: pages})

	got, err := service.RelevantLinks(context.Background(), "center", 24)
	if err != nil {
		t.Fatalf("RelevantLinks() error = %v", err)
	}

	// 4 candidates: mutual-a, mutual-b, inbound, outbound (stub excluded, missing-page excluded)
	if len(got) != 4 {
		t.Fatalf("RelevantLinks() len = %d, want 4; nodes = %v", len(got), got)
	}

	// first two must be mutual (rank 0)
	if got[0].Slug != "mutual-a" && got[0].Slug != "mutual-b" {
		t.Fatalf("got[0] = %v, want a mutual node", got[0])
	}

	if got[1].Slug != "mutual-a" && got[1].Slug != "mutual-b" {
		t.Fatalf("got[1] = %v, want a mutual node", got[1])
	}

	// third must be inbound-only (rank 1)
	if got[2].Slug != "inbound" {
		t.Fatalf("got[2] = %v, want inbound (rank 1)", got[2])
	}

	// fourth must be outbound-only (rank 2)
	if got[3].Slug != "outbound" {
		t.Fatalf("got[3] = %v, want outbound (rank 2)", got[3])
	}
}

func TestRelevantLinksExcludesMissingAndStub(t *testing.T) {
	t.Parallel()

	pages := []PageLinks{
		{
			ID: "page-center", Slug: "center", Title: "Center", CurrentRevision: "rev-c",
			Links: []markdown.Link{
				{Target: "real", Slug: "real", Title: "Real", Resolved: true},
				{Target: "missing-page", Title: "Missing Page", Resolved: false},
				{Target: "stub-page", Slug: "stub-page", Title: "Stub Page", Resolved: true},
			},
		},
		{ID: "page-real", Slug: "real", Title: "Real", CurrentRevision: "rev-r"},
		{ID: "page-stub", Slug: "stub-page", Title: "Stub Page"},
	}

	service := NewService(&graphTestRepository{pages: pages})

	got, err := service.RelevantLinks(context.Background(), "center", 24)
	if err != nil {
		t.Fatalf("RelevantLinks() error = %v", err)
	}

	if len(got) != 1 || got[0].Slug != "real" {
		t.Fatalf("RelevantLinks() = %v, want only [real]", got)
	}
}

func TestRelevantLinksLimitHonored(t *testing.T) {
	t.Parallel()

	pages := []PageLinks{
		{
			ID: "page-center", Slug: "center", Title: "Center", CurrentRevision: "rev-c",
			Links: []markdown.Link{
				{Target: "a", Slug: "a", Title: "A", Resolved: true},
				{Target: "b", Slug: "b", Title: "B", Resolved: true},
				{Target: "c", Slug: "c", Title: "C", Resolved: true},
			},
		},
		{ID: "page-a", Slug: "a", Title: "A", CurrentRevision: "rev-a"},
		{ID: "page-b", Slug: "b", Title: "B", CurrentRevision: "rev-b"},
		{ID: "page-c", Slug: "c", Title: "C", CurrentRevision: "rev-c2"},
	}

	service := NewService(&graphTestRepository{pages: pages})

	got, err := service.RelevantLinks(context.Background(), "center", 2)
	if err != nil {
		t.Fatalf("RelevantLinks() error = %v", err)
	}

	if len(got) != 2 {
		t.Fatalf("RelevantLinks() len = %d, want 2 (limit honored)", len(got))
	}
}

func TestRelevantLinksEmptyForIsolatedPage(t *testing.T) {
	t.Parallel()

	pages := []PageLinks{
		{ID: "page-center", Slug: "center", Title: "Center", CurrentRevision: "rev-c"},
		{ID: "page-other", Slug: "other", Title: "Other", CurrentRevision: "rev-o"},
	}

	service := NewService(&graphTestRepository{pages: pages})

	got, err := service.RelevantLinks(context.Background(), "center", 24)
	if err != nil {
		t.Fatalf("RelevantLinks() error = %v", err)
	}

	if len(got) != 0 {
		t.Fatalf("RelevantLinks() = %v, want empty for isolated page", got)
	}
}

func TestRelevantLinksRanksByInboundCount(t *testing.T) {
	t.Parallel()

	// Both nodes link to center (inbound-only) but "popular" has more inbound links from outside.
	pages := []PageLinks{
		{
			ID: "page-center", Slug: "center", Title: "Center", CurrentRevision: "rev-c",
		},
		{
			ID: "page-popular", Slug: "popular", Title: "Popular", CurrentRevision: "rev-pop",
			Links: []markdown.Link{
				{Target: "center", Slug: "center", Resolved: true},
			},
		},
		{
			ID: "page-rare", Slug: "rare", Title: "Rare", CurrentRevision: "rev-rare",
			Links: []markdown.Link{
				{Target: "center", Slug: "center", Resolved: true},
			},
		},
		// extra page links to popular to bump its inbound count
		{
			ID: "page-extra", Slug: "extra", Title: "Extra", CurrentRevision: "rev-extra",
			Links: []markdown.Link{
				{Target: "popular", Slug: "popular", Resolved: true},
			},
		},
	}

	service := NewService(&graphTestRepository{pages: pages})

	got, err := service.RelevantLinks(context.Background(), "center", 24)
	if err != nil {
		t.Fatalf("RelevantLinks() error = %v", err)
	}

	if len(got) != 2 {
		t.Fatalf("RelevantLinks() len = %d, want 2", len(got))
	}

	// popular has inbound_count=2 (center→extra→popular? no: extra→popular), so popular > rare
	if got[0].Slug != "popular" {
		t.Fatalf("got[0] = %v, want popular (higher inbound count)", got[0])
	}

	if got[1].Slug != "rare" {
		t.Fatalf("got[1] = %v, want rare", got[1])
	}
}

func TestNeighborhoodIncludesRelevantField(t *testing.T) {
	t.Parallel()

	service := NewService(&graphTestRepository{pages: graphTestPages()})

	got, err := service.Neighborhood(context.Background(), "beta")
	if err != nil {
		t.Fatalf("Neighborhood() error = %v", err)
	}

	// beta↔alpha (mutual): both link to each other
	if len(got.Relevant) != 1 || got.Relevant[0].ID != "alpha" {
		t.Fatalf("Neighborhood().Relevant = %v, want [alpha]", got.Relevant)
	}
}

func TestNodesCategoriesPopulatedFromProjection(t *testing.T) {
	t.Parallel()

	pages := []PageLinks{
		{
			ID: "page-alpha", Slug: "alpha", Title: "Alpha", CurrentRevision: "rev-a",
			Categories: []string{"Персонажи", "Главные"},
		},
		{
			ID: "page-beta", Slug: "beta", Title: "Beta", CurrentRevision: "rev-b",
			Categories: []string{"Места"},
		},
		{
			ID:    "page-stub",
			Slug:  "stub",
			Title: "Stub",
			// no categories, no revision → stub
		},
	}

	service := NewService(&graphTestRepository{pages: pages})

	got, err := service.Full(context.Background(), "")
	if err != nil {
		t.Fatalf("Full() error = %v", err)
	}

	cases := []struct {
		nodeID   string
		wantCats []string
	}{
		{"alpha", []string{"Персонажи", "Главные"}},
		{"beta", []string{"Места"}},
		{"stub", nil},
	}

	for _, tc := range cases {
		t.Run(tc.nodeID, func(t *testing.T) {
			node := requireNode(t, got, tc.nodeID)
			if len(node.Categories) != len(tc.wantCats) {
				t.Fatalf("%s.Categories = %v, want %v", tc.nodeID, node.Categories, tc.wantCats)
			}

			for i, cat := range tc.wantCats {
				if node.Categories[i] != cat {
					t.Fatalf("%s.Categories[%d] = %q, want %q", tc.nodeID, i, node.Categories[i], cat)
				}
			}
		})
	}
}

func TestWantedReturnsMissingNodes(t *testing.T) {
	t.Parallel()

	// graphTestPages: alpha (published), beta (published), stub (no revision → Missing+Stub),
	// "Missing Page" (synthetic missing → Missing, not Stub)
	service := NewService(&graphTestRepository{pages: graphTestPages()})

	got, err := service.Wanted(context.Background(), "")
	if err != nil {
		t.Fatalf("Wanted() error = %v", err)
	}

	if len(got) != 2 {
		t.Fatalf("Wanted() len = %d, want 2 (stub + synthetic missing); nodes = %v", len(got), got)
	}

	for _, node := range got {
		if !node.Missing {
			t.Fatalf("Wanted() returned non-missing node %#v", node)
		}
	}
}

func TestWantedReturnsSortedByTitle(t *testing.T) {
	t.Parallel()

	pages := []PageLinks{
		{
			ID: "page-z", Slug: "z-page", Title: "Zebra Page", CurrentRevision: "rev-z",
			Links: []markdown.Link{
				{Target: "beta-missing", Title: "Beta Missing", Resolved: false},
				{Target: "alpha-missing", Title: "Alpha Missing", Resolved: false},
			},
		},
	}

	service := NewService(&graphTestRepository{pages: pages})

	got, err := service.Wanted(context.Background(), "")
	if err != nil {
		t.Fatalf("Wanted() error = %v", err)
	}

	if len(got) != 2 {
		t.Fatalf("Wanted() len = %d, want 2", len(got))
	}

	if got[0].Title != "Alpha Missing" {
		t.Fatalf("Wanted()[0].Title = %q, want Alpha Missing (sorted ascending)", got[0].Title)
	}
}

func TestOrphansReturnsPagesWithZeroInboundLinks(t *testing.T) {
	t.Parallel()

	pages := []PageLinks{
		{
			ID: "page-center", Slug: "center", Title: "Center", CurrentRevision: "rev-c",
			Links: []markdown.Link{{Target: "linked", Slug: "linked", Resolved: true}},
		},
		{
			ID: "page-linked", Slug: "linked", Title: "Linked", CurrentRevision: "rev-l",
			Links: []markdown.Link{{Target: "center", Slug: "center", Resolved: true}},
		},
		{ID: "page-orphan", Slug: "orphan", Title: "Orphan", CurrentRevision: "rev-o"},
	}

	service := NewService(&graphTestRepository{pages: pages})

	got, err := service.Orphans(context.Background(), "")
	if err != nil {
		t.Fatalf("Orphans() error = %v", err)
	}

	if len(got) != 1 || got[0].Slug != "orphan" {
		t.Fatalf("Orphans() = %v, want only [orphan]", got)
	}
}

func TestOrphansExcludesMissingNodes(t *testing.T) {
	t.Parallel()

	pages := []PageLinks{
		{
			ID: "page-a", Slug: "a-page", Title: "A Page", CurrentRevision: "rev-a",
			Links: []markdown.Link{{Target: "missing-target", Title: "Missing Target", Resolved: false}},
		},
	}

	service := NewService(&graphTestRepository{pages: pages})

	got, err := service.Orphans(context.Background(), "")
	if err != nil {
		t.Fatalf("Orphans() error = %v", err)
	}

	// "a-page" has no inbound links and should appear; "missing-target" is Missing so excluded
	if len(got) != 1 || got[0].Slug != "a-page" {
		t.Fatalf("Orphans() = %v, want only [a-page]", got)
	}
}

func TestDeadEndsReturnsPagesWithZeroOutboundLinks(t *testing.T) {
	t.Parallel()

	pages := []PageLinks{
		{
			ID: "page-a", Slug: "a-page", Title: "A Page", CurrentRevision: "rev-a",
			Links: []markdown.Link{{Target: "b-page", Slug: "b-page", Resolved: true}},
		},
		{ID: "page-b", Slug: "b-page", Title: "B Page", CurrentRevision: "rev-b"},
	}

	service := NewService(&graphTestRepository{pages: pages})

	got, err := service.DeadEnds(context.Background(), "")
	if err != nil {
		t.Fatalf("DeadEnds() error = %v", err)
	}

	if len(got) != 1 || got[0].Slug != "b-page" {
		t.Fatalf("DeadEnds() = %v, want only [b-page]", got)
	}
}

func TestDeadEndsExcludesMissingNodes(t *testing.T) {
	t.Parallel()

	pages := []PageLinks{
		{
			ID: "page-a", Slug: "a-page", Title: "A Page", CurrentRevision: "rev-a",
			Links: []markdown.Link{{Target: "missing-target", Title: "Missing Target", Resolved: false}},
		},
	}

	service := NewService(&graphTestRepository{pages: pages})

	got, err := service.DeadEnds(context.Background(), "")
	if err != nil {
		t.Fatalf("DeadEnds() error = %v", err)
	}

	// "a-page" has 1 outbound link (to missing-target) → not a dead end
	// "missing-target" is Missing → excluded
	if len(got) != 0 {
		t.Fatalf("DeadEnds() = %v, want empty (a-page links to missing-target)", got)
	}
}

func graphTestPages() []PageLinks {
	return []PageLinks{
		{
			ID:              "page-alpha",
			Slug:            "alpha",
			Title:           "Alpha",
			CurrentRevision: "revision-alpha",
			Links: []markdown.Link{
				{Target: "Beta", Slug: "beta", Title: "Beta", Resolved: true},
				{Target: "Missing Page", Title: "Missing Page", Resolved: false},
				{Target: "Beta", Slug: "beta", Title: "Beta", Resolved: true},
			},
		},
		{
			ID:              "page-beta",
			Slug:            "beta",
			Title:           "Beta",
			CurrentRevision: "revision-beta",
			Links: []markdown.Link{
				{Target: "alpha", Slug: "alpha", Title: "Alpha", Resolved: true},
			},
		},
		{
			ID:    "page-stub",
			Slug:  "stub",
			Title: "Stub",
		},
	}
}

func requireNode(t *testing.T, graph Graph, id string) Node {
	t.Helper()

	node := findNode(graph, id)
	if node == nil {
		t.Fatalf("node %q not found in %#v", id, graph.Nodes)
	}

	return *node
}

func findNode(graph Graph, id string) *Node {
	for index := range graph.Nodes {
		if graph.Nodes[index].ID == id {
			return &graph.Nodes[index]
		}
	}

	return nil
}

func sameStrings(got, want []string) bool {
	return slices.Equal(got, want)
}
