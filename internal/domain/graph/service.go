package graph

import (
	"context"
	"fmt"
	"path"
	"sort"
	"strings"

	domainpage "github.com/InsideGallery/fandom/internal/domain/page"
	"github.com/InsideGallery/fandom/pkg/markdown"
)

type PageLinkRepository interface {
	// ListOutboundLinks returns outbound link data for all pages.
	// lang filters to a single content language; an empty string returns all languages.
	ListOutboundLinks(ctx context.Context, lang string) ([]PageLinks, error)
}

type PageLinks struct {
	ID              string
	Slug            string
	Title           string
	CurrentRevision string
	Links           []markdown.Link
	Categories      []string
}

type Service struct {
	pages PageLinkRepository
}

type Graph struct {
	Nodes     []Node              `json:"nodes"`
	Edges     []Edge              `json:"edges"`
	Adjacency map[string][]string `json:"adjacency"`
	Backlinks map[string][]string `json:"backlinks"`
}

type Node struct {
	ID            string   `json:"id"`
	PageID        string   `json:"page_id,omitempty"`
	Slug          string   `json:"slug,omitempty"`
	Title         string   `json:"title"`
	Missing       bool     `json:"missing"`
	Stub          bool     `json:"stub"`
	OutboundCount int      `json:"outbound_count"`
	InboundCount  int      `json:"inbound_count"`
	Categories    []string `json:"categories,omitempty"`
}

type Edge struct {
	From string `json:"from"`
	To   string `json:"to"`
}

type Neighborhood struct {
	Center    Node   `json:"center"`
	Graph     Graph  `json:"graph"`
	Backlinks []Node `json:"backlinks"`
	Relevant  []Node `json:"relevant"`
}

const relevantLinksLimit = 24

type builtGraph struct {
	graph  Graph
	nodes  map[string]Node
	lookup map[string]string
}

func NewService(pages PageLinkRepository) *Service {
	return &Service{pages: pages}
}

// Full returns the full wiki link graph. lang optionally filters to one content language;
// an empty string returns all languages.
func (s *Service) Full(ctx context.Context, lang string) (Graph, error) {
	built, err := s.build(ctx, lang)
	if err != nil {
		return Graph{}, err
	}

	return built.graph, nil
}

func (s *Service) Neighborhood(ctx context.Context, slug string) (Neighborhood, error) {
	normalizedSlug := markdown.NormalizeTarget(slug)
	if normalizedSlug == "" {
		return Neighborhood{}, fmt.Errorf("%w: slug is required", domainpage.ErrInvalidInput)
	}

	built, err := s.build(ctx, "")
	if err != nil {
		return Neighborhood{}, err
	}

	centerID, ok := lookupNodeID(built.lookup, normalizedSlug)
	if !ok {
		return Neighborhood{}, domainpage.ErrPageNotFound
	}

	center := built.nodes[centerID]

	selected := map[string]bool{centerID: true}
	for _, targetID := range built.graph.Adjacency[centerID] {
		selected[targetID] = true
	}

	for _, sourceID := range built.graph.Backlinks[centerID] {
		selected[sourceID] = true
	}

	backlinks := make([]Node, 0, len(built.graph.Backlinks[centerID]))
	for _, sourceID := range built.graph.Backlinks[centerID] {
		backlinks = append(backlinks, built.nodes[sourceID])
	}

	return Neighborhood{
		Center:    center,
		Graph:     filterGraph(built.graph, built.nodes, selected),
		Backlinks: backlinks,
		Relevant:  relevantLinks(built, centerID, relevantLinksLimit),
	}, nil
}

// RelevantLinks returns the ranked "Связанные страницы" set for slug, derived from the link graph.
// Mutual links (inbound and outbound) rank first, then inbound-only, then outbound-only.
// Within each tier, nodes are ranked by inbound count descending, then title.
// Missing and stub nodes are excluded. Results are capped at limit.
func (s *Service) RelevantLinks(ctx context.Context, slug string, limit int) ([]Node, error) {
	normalizedSlug := markdown.NormalizeTarget(slug)
	if normalizedSlug == "" {
		return nil, fmt.Errorf("%w: slug is required", domainpage.ErrInvalidInput)
	}

	built, err := s.build(ctx, "")
	if err != nil {
		return nil, err
	}

	centerID, ok := lookupNodeID(built.lookup, normalizedSlug)
	if !ok {
		return nil, domainpage.ErrPageNotFound
	}

	return relevantLinks(built, centerID, limit), nil
}

func relevantLinks(built builtGraph, centerID string, limit int) []Node {
	outboundSet := make(map[string]bool, len(built.graph.Adjacency[centerID]))
	for _, id := range built.graph.Adjacency[centerID] {
		outboundSet[id] = true
	}

	inboundSet := make(map[string]bool, len(built.graph.Backlinks[centerID]))
	for _, id := range built.graph.Backlinks[centerID] {
		inboundSet[id] = true
	}

	seen := make(map[string]bool)
	candidates := make([]Node, 0)

	for id := range outboundSet {
		if id == centerID || seen[id] {
			continue
		}

		node, ok := built.nodes[id]
		if !ok || node.Missing || node.Stub {
			continue
		}

		seen[id] = true

		candidates = append(candidates, node)
	}

	for id := range inboundSet {
		if id == centerID || seen[id] {
			continue
		}

		node, ok := built.nodes[id]
		if !ok || node.Missing || node.Stub {
			continue
		}

		seen[id] = true

		candidates = append(candidates, node)
	}

	sort.Slice(candidates, func(i, j int) bool {
		ri := relevantRank(candidates[i].ID, inboundSet, outboundSet)
		rj := relevantRank(candidates[j].ID, inboundSet, outboundSet)

		if ri != rj {
			return ri < rj
		}

		if candidates[i].InboundCount != candidates[j].InboundCount {
			return candidates[i].InboundCount > candidates[j].InboundCount
		}

		return strings.ToLower(candidates[i].Title) < strings.ToLower(candidates[j].Title)
	})

	if len(candidates) > limit {
		candidates = candidates[:limit]
	}

	return candidates
}

func relevantRank(id string, inboundSet, outboundSet map[string]bool) int {
	if inboundSet[id] && outboundSet[id] {
		return 0
	}

	if inboundSet[id] {
		return 1
	}

	return 2
}

// Wanted returns nodes with no published page — both stub pages (no current revision)
// and synthetic missing nodes (link targets with no page record) — sorted by title.
// lang optionally filters to one content language.
func (s *Service) Wanted(ctx context.Context, lang string) ([]Node, error) {
	built, err := s.build(ctx, lang)
	if err != nil {
		return nil, err
	}

	result := make([]Node, 0)

	for _, node := range built.graph.Nodes {
		if node.Missing {
			result = append(result, node)
		}
	}

	sortNodesByTitle(result)

	return result, nil
}

// Orphans returns published pages with zero inbound links, sorted by title.
func (s *Service) Orphans(ctx context.Context, lang string) ([]Node, error) {
	built, err := s.build(ctx, lang)
	if err != nil {
		return nil, err
	}

	result := make([]Node, 0)

	for _, node := range built.graph.Nodes {
		if !node.Missing && node.InboundCount == 0 {
			result = append(result, node)
		}
	}

	sortNodesByTitle(result)

	return result, nil
}

// DeadEnds returns published pages with zero outbound links, sorted by title.
func (s *Service) DeadEnds(ctx context.Context, lang string) ([]Node, error) {
	built, err := s.build(ctx, lang)
	if err != nil {
		return nil, err
	}

	result := make([]Node, 0)

	for _, node := range built.graph.Nodes {
		if !node.Missing && node.OutboundCount == 0 {
			result = append(result, node)
		}
	}

	sortNodesByTitle(result)

	return result, nil
}

func sortNodesByTitle(nodes []Node) {
	sort.Slice(nodes, func(i, j int) bool {
		ti := strings.ToLower(nodes[i].Title)

		tj := strings.ToLower(nodes[j].Title)
		if ti == tj {
			return nodes[i].ID < nodes[j].ID
		}

		return ti < tj
	})
}

func (s *Service) build(ctx context.Context, lang string) (builtGraph, error) {
	if s == nil || s.pages == nil {
		return builtGraph{}, fmt.Errorf("%w: page graph repository is required", domainpage.ErrInvalidInput)
	}

	projections, err := s.pages.ListOutboundLinks(ctx, lang)
	if err != nil {
		return builtGraph{}, err
	}

	return buildGraph(projections), nil
}

func buildGraph(projections []PageLinks) builtGraph {
	nodes := make(map[string]Node)
	lookup := make(map[string]string)

	for _, projection := range projections {
		id := nodeIDFromPage(projection)
		if id == "" {
			continue
		}

		stub := strings.TrimSpace(projection.CurrentRevision) == ""
		node := Node{
			ID:         id,
			PageID:     strings.TrimSpace(projection.ID),
			Slug:       strings.TrimSpace(projection.Slug),
			Title:      pageTitle(projection),
			Missing:    stub,
			Stub:       stub,
			Categories: projection.Categories,
		}

		nodes[id] = node
		addLookup(lookup, id, id)
		addLookup(lookup, projection.Slug, id)
		addLookup(lookup, projection.Title, id)
	}

	edgeSet := make(map[string]Edge)
	adjacencySet := make(map[string]map[string]bool)
	backlinkSet := make(map[string]map[string]bool)

	for _, projection := range projections {
		from := nodeIDFromPage(projection)
		if from == "" {
			continue
		}

		for _, link := range projection.Links {
			to := nodeIDFromLink(link, lookup)
			if to == "" {
				continue
			}

			if _, ok := nodes[to]; !ok {
				nodes[to] = missingNode(to, link)
				addLookup(lookup, to, to)
			}

			key := from + "\x00" + to
			if _, exists := edgeSet[key]; exists {
				continue
			}

			edge := Edge{From: from, To: to}
			edgeSet[key] = edge

			addSetValue(adjacencySet, from, to)
			addSetValue(backlinkSet, to, from)
		}
	}

	graph := Graph{
		Nodes:     sortedNodes(nodes),
		Edges:     sortedEdges(edgeSet),
		Adjacency: adjacencyMap(nodes, adjacencySet),
		Backlinks: adjacencyMap(nodes, backlinkSet),
	}

	for index := range graph.Nodes {
		node := graph.Nodes[index]
		node.OutboundCount = len(graph.Adjacency[node.ID])
		node.InboundCount = len(graph.Backlinks[node.ID])
		graph.Nodes[index] = node
		nodes[node.ID] = node
	}

	return builtGraph{
		graph:  graph,
		nodes:  nodes,
		lookup: lookup,
	}
}

func filterGraph(full Graph, nodes map[string]Node, selected map[string]bool) Graph {
	filteredNodes := make([]Node, 0, len(selected))
	for _, node := range full.Nodes {
		if selected[node.ID] {
			filteredNodes = append(filteredNodes, node)
		}
	}

	filteredEdges := make([]Edge, 0, len(full.Edges))
	for _, edge := range full.Edges {
		if selected[edge.From] && selected[edge.To] {
			filteredEdges = append(filteredEdges, edge)
		}
	}

	filteredNodeMap := make(map[string]Node, len(filteredNodes))
	for _, node := range filteredNodes {
		filteredNodeMap[node.ID] = nodes[node.ID]
	}

	adjacencySet := make(map[string]map[string]bool)
	backlinkSet := make(map[string]map[string]bool)

	for _, edge := range filteredEdges {
		addSetValue(adjacencySet, edge.From, edge.To)
		addSetValue(backlinkSet, edge.To, edge.From)
	}

	return Graph{
		Nodes:     filteredNodes,
		Edges:     filteredEdges,
		Adjacency: adjacencyMap(filteredNodeMap, adjacencySet),
		Backlinks: adjacencyMap(filteredNodeMap, backlinkSet),
	}
}

func nodeIDFromPage(page PageLinks) string {
	for _, value := range []string{page.Slug, page.Title, page.ID} {
		if id := markdown.NormalizeTarget(value); id != "" {
			return id
		}
	}

	return ""
}

func nodeIDFromLink(link markdown.Link, lookup map[string]string) string {
	if id, ok := lookupNodeID(lookup, link.Slug); ok {
		return id
	}

	if id, ok := lookupNodeID(lookup, link.Target); ok {
		return id
	}

	if id, ok := lookupNodeID(lookup, link.Title); ok {
		return id
	}

	for _, value := range []string{link.Slug, link.Target, link.Title, link.Label} {
		if id := markdown.NormalizeTarget(value); id != "" {
			return id
		}
	}

	return ""
}

func missingNode(id string, link markdown.Link) Node {
	title := strings.TrimSpace(link.Title)
	if title == "" {
		title = strings.TrimSpace(link.Label)
	}

	if title == "" {
		title = displayTarget(id)
	}

	return Node{
		ID:      id,
		Slug:    id,
		Title:   title,
		Missing: true,
	}
}

func pageTitle(page PageLinks) string {
	title := strings.TrimSpace(page.Title)
	if title != "" {
		return title
	}

	return displayTarget(nodeIDFromPage(page))
}

func displayTarget(value string) string {
	target := markdown.NormalizeTarget(value)
	if target == "" {
		return ""
	}

	return path.Base(target)
}

func addLookup(lookup map[string]string, value, id string) {
	for _, key := range lookupKeys(value) {
		if _, exists := lookup[key]; !exists {
			lookup[key] = id
		}
	}
}

func lookupNodeID(lookup map[string]string, value string) (string, bool) {
	for _, key := range lookupKeys(value) {
		if id, ok := lookup[key]; ok {
			return id, true
		}
	}

	return "", false
}

func lookupKeys(value string) []string {
	normalized := markdown.NormalizeTarget(value)
	if normalized == "" {
		return nil
	}

	keys := []string{strings.ToLower(normalized)}
	if slug := markdown.Slug(normalized); slug != "" {
		keys = append(keys, slug)
	}

	return keys
}

func addSetValue(set map[string]map[string]bool, key, value string) {
	values := set[key]
	if values == nil {
		values = make(map[string]bool)
		set[key] = values
	}

	values[value] = true
}

func adjacencyMap(nodes map[string]Node, set map[string]map[string]bool) map[string][]string {
	result := make(map[string][]string, len(nodes))
	for id := range nodes {
		result[id] = sortedSet(set[id])
	}

	return result
}

func sortedSet(values map[string]bool) []string {
	result := make([]string, 0, len(values))
	for value := range values {
		result = append(result, value)
	}

	sort.Strings(result)

	return result
}

func sortedNodes(nodes map[string]Node) []Node {
	result := make([]Node, 0, len(nodes))
	for _, node := range nodes {
		result = append(result, node)
	}

	sort.Slice(result, func(i, j int) bool {
		if result[i].Title == result[j].Title {
			return result[i].ID < result[j].ID
		}

		return result[i].Title < result[j].Title
	})

	return result
}

func sortedEdges(edges map[string]Edge) []Edge {
	result := make([]Edge, 0, len(edges))
	for _, edge := range edges {
		result = append(result, edge)
	}

	sort.Slice(result, func(i, j int) bool {
		if result[i].From == result[j].From {
			return result[i].To < result[j].To
		}

		return result[i].From < result[j].From
	})

	return result
}
