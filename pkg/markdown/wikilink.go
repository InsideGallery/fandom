package markdown

import (
	"fmt"
	"net/url"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	"github.com/yuin/goldmark/util"
	"go.abhg.dev/goldmark/wikilink"
	"golang.org/x/text/collate"
	"golang.org/x/text/language"
)

type Page struct {
	Slug  string
	Title string
}

type Link struct {
	Target   string `json:"target"`
	Label    string `json:"label"`
	Slug     string `json:"slug,omitempty"`
	Title    string `json:"title,omitempty"`
	Href     string `json:"href,omitempty"`
	Heading  string `json:"heading,omitempty"`
	Resolved bool   `json:"resolved"`
}

type Option func(*renderConfig)

type renderConfig struct {
	pages       []Page
	hrefBuilder func(Page) string
}

func WithPages(pages []Page) Option {
	return func(config *renderConfig) {
		config.pages = append(config.pages, pages...)
	}
}

func WithKnownPages(pages ...Page) Option {
	return func(config *renderConfig) {
		config.pages = append(config.pages, pages...)
	}
}

func WithHrefBuilder(builder func(Page) string) Option {
	return func(config *renderConfig) {
		config.hrefBuilder = builder
	}
}

func newRenderConfig(options []Option) renderConfig {
	config := renderConfig{
		hrefBuilder: defaultHref,
	}

	for _, option := range options {
		if option != nil {
			option(&config)
		}
	}

	if config.hrefBuilder == nil {
		config.hrefBuilder = defaultHref
	}

	return config
}

func defaultHref(page Page) string {
	if strings.TrimSpace(page.Slug) == "" {
		return ""
	}

	return "#/" + url.PathEscape(page.Slug)
}

type pageResolver struct {
	bySlug      map[string]Page
	byTitle     map[string]Page
	hrefBuilder func(Page) string
}

func newPageResolver(pages []Page, hrefBuilder func(Page) string) *pageResolver {
	resolver := &pageResolver{
		bySlug:      make(map[string]Page, len(pages)*2),
		byTitle:     make(map[string]Page, len(pages)*2),
		hrefBuilder: hrefBuilder,
	}

	for _, page := range pages {
		cleanSlug := normalizeTarget(page.Slug)
		addPageLookup(resolver.bySlug, lookupKey(page.Slug), page)
		addPageLookup(resolver.bySlug, lookupKey(cleanSlug), page)
		addPageLookup(resolver.bySlug, Slug(page.Slug), page)
		addPageLookup(resolver.bySlug, Slug(cleanSlug), page)

		title := strings.TrimSpace(page.Title)
		if title == "" {
			title = displayTarget(page.Slug)
		}

		addPageLookup(resolver.byTitle, lookupKey(title), page)
		addPageLookup(resolver.byTitle, Slug(title), page)
	}

	return resolver
}

func addPageLookup(index map[string]Page, key string, page Page) {
	key = strings.TrimSpace(key)
	if key == "" {
		return
	}

	if _, exists := index[key]; !exists {
		index[key] = page
	}
}

func (r *pageResolver) resolve(raw string) (Page, bool) {
	if r == nil {
		return Page{}, false
	}

	target := normalizeTarget(raw)
	for _, key := range []string{lookupKey(target), Slug(target)} {
		if page, ok := r.bySlug[key]; ok {
			return page, true
		}
	}

	title := displayTarget(target)
	for _, key := range []string{lookupKey(title), Slug(title)} {
		if page, ok := r.byTitle[key]; ok {
			return page, true
		}
	}

	return Page{}, false
}

func (r *pageResolver) linkFor(rawTarget, label, fragment string) Link {
	target := normalizeTarget(rawTarget)

	link := Link{
		Target:  target,
		Label:   strings.TrimSpace(label),
		Heading: strings.TrimSpace(fragment),
		Title:   displayTarget(target),
		Slug:    NativeSlug(displayTarget(target)),
	}

	if link.Label == "" {
		link.Label = link.Title
	}

	if page, ok := r.resolve(target); ok {
		link.Slug = page.Slug
		link.Title = page.Title

		if link.Title == "" {
			link.Title = displayTarget(page.Slug)
		}

		link.Href = r.hrefBuilder(page)

		link.Resolved = true
	}

	return link
}

var (
	wikiLinkPattern     = regexp.MustCompile(`!?\[\[([^\]]+)\]\]`)
	markdownLinkPattern = regexp.MustCompile(`!?\[([^\]]*)\]\(([^)]+)\)`)
)

func collectLinks(source string, resolver *pageResolver) []Link {
	seen := make(map[string]Link)

	add := func(rawTarget, label, fragment string) {
		target := normalizeTarget(rawTarget)
		if target == "" {
			return
		}

		key := lookupKey(target)
		if _, exists := seen[key]; exists {
			return
		}

		seen[key] = resolver.linkFor(target, label, fragment)
	}

	for _, match := range wikiLinkPattern.FindAllStringSubmatch(source, -1) {
		target, fragment := splitTarget(match[1])
		add(target, wikiLabel(match[1]), fragment)
	}

	for _, match := range markdownLinkPattern.FindAllStringSubmatch(source, -1) {
		target, fragment, ok := internalMarkdownTarget(match[2])
		if ok {
			add(target, match[1], fragment)
		}
	}

	links := make([]Link, 0, len(seen))
	for _, link := range seen {
		links = append(links, link)
	}

	russianCollator := collate.New(language.Russian)

	sort.Slice(links, func(i, j int) bool {
		return russianCollator.CompareString(links[i].Target, links[j].Target) < 0
	})

	return links
}

func wikiLabel(raw string) string {
	if _, alias, ok := strings.Cut(raw, "|"); ok {
		alias = strings.TrimSpace(alias)
		if alias != "" {
			return alias
		}
	}

	return displayTarget(raw)
}

func internalMarkdownTarget(destination string) (target string, fragment string, ok bool) {
	raw := strings.TrimSpace(strings.Trim(destination, "<>"))
	if raw == "" {
		return "", "", false
	}

	if strings.HasPrefix(strings.ToLower(raw), "obsidian://") {
		file := obsidianFileFromURL(raw)
		if file == "" {
			return "", "", false
		}

		target, fragment = splitTarget(file)

		return target, fragment, target != ""
	}

	decoded := raw
	if value, err := url.PathUnescape(raw); err == nil {
		decoded = value
	}

	pathPart, fragment := splitTarget(decoded)
	if pathPart == "" {
		return "", "", false
	}

	withoutFragment := decoded
	if before, _, found := strings.Cut(withoutFragment, "#"); found {
		withoutFragment = before
	}

	if !strings.HasSuffix(strings.ToLower(strings.TrimSpace(withoutFragment)), ".md") {
		return "", "", false
	}

	return pathPart, fragment, true
}

func obsidianFileFromURL(raw string) string {
	parsed, err := url.Parse(raw)
	if err == nil {
		if file := parsed.Query().Get("file"); file != "" {
			return file
		}
	}

	if index := strings.Index(raw, "file="); index >= 0 {
		value := raw[index+len("file="):]
		if end := strings.IndexByte(value, '&'); end >= 0 {
			value = value[:end]
		}

		if decoded, decodeErr := url.QueryUnescape(value); decodeErr == nil {
			return decoded
		}

		return value
	}

	return ""
}

type wikiExtension struct {
	renderer *markdownLinkRenderer
}

func (e *wikiExtension) Extend(md goldmark.Markdown) {
	md.Parser().AddOptions(
		parser.WithInlineParsers(
			util.Prioritized(&wikilink.Parser{}, 199),
		),
	)
	md.Renderer().AddOptions(
		renderer.WithNodeRenderers(
			util.Prioritized(e.renderer, 199),
		),
	)
}

type markdownLinkRenderer struct {
	resolver *pageResolver
	tags     map[ast.Node]string
}

func newMarkdownLinkRenderer(resolver *pageResolver) *markdownLinkRenderer {
	return &markdownLinkRenderer{
		resolver: resolver,
		tags:     make(map[ast.Node]string),
	}
}

func (r *markdownLinkRenderer) RegisterFuncs(registerer renderer.NodeRendererFuncRegisterer) {
	registerer.Register(wikilink.Kind, r.renderWikilink)
	registerer.Register(ast.KindLink, r.renderMarkdownLink)
}

func (r *markdownLinkRenderer) renderWikilink(
	writer util.BufWriter,
	source []byte,
	node ast.Node,
	entering bool,
) (ast.WalkStatus, error) {
	linkNode, ok := node.(*wikilink.Node)
	if !ok {
		return ast.WalkStop, fmt.Errorf("unexpected wikilink node %T", node)
	}

	if !entering {
		r.closeTag(writer, node)
		return ast.WalkContinue, nil
	}

	target := normalizeTarget(string(linkNode.Target))
	label := nodeText(source, linkNode)

	if linkNode.Embed && isImageTarget(target) {
		writeImage(writer, target, label)
		return ast.WalkSkipChildren, nil
	}

	link := r.resolver.linkFor(target, label, string(linkNode.Fragment))
	r.openInternalLink(writer, node, link)

	return ast.WalkContinue, nil
}

func (r *markdownLinkRenderer) renderMarkdownLink(
	writer util.BufWriter,
	source []byte,
	node ast.Node,
	entering bool,
) (ast.WalkStatus, error) {
	linkNode := node.(*ast.Link)
	if !entering {
		r.closeTag(writer, node)
		return ast.WalkContinue, nil
	}

	if target, fragment, ok := internalMarkdownTarget(string(linkNode.Destination)); ok {
		link := r.resolver.linkFor(target, nodeText(source, linkNode), fragment)
		r.openInternalLink(writer, node, link)

		return ast.WalkContinue, nil
	}

	_, _ = writer.WriteString(`<a href="`)
	_, _ = writer.Write(util.EscapeHTML(util.URLEscape(linkNode.Destination, true)))
	_ = writer.WriteByte('"')

	if len(linkNode.Title) > 0 {
		_, _ = writer.WriteString(` title="`)
		_, _ = writer.Write(util.EscapeHTML(linkNode.Title))
		_ = writer.WriteByte('"')
	}

	_ = writer.WriteByte('>')

	r.tags[node] = "a"

	return ast.WalkContinue, nil
}

func (r *markdownLinkRenderer) openInternalLink(writer util.BufWriter, node ast.Node, link Link) {
	if link.Resolved {
		_, _ = writer.WriteString(`<a class="wiki-link" href="`)
		_, _ = writer.Write(util.EscapeHTML([]byte(link.Href)))
		_, _ = writer.WriteString(`">`)
		r.tags[node] = "a"

		return
	}

	_, _ = writer.WriteString(`<span class="missing-link" title="Missing page: `)
	_, _ = writer.Write(util.EscapeHTML([]byte(link.Label)))
	_, _ = writer.WriteString(`">`)
	r.tags[node] = "span"
}

func (r *markdownLinkRenderer) closeTag(writer util.BufWriter, node ast.Node) {
	tag, ok := r.tags[node]
	if !ok {
		return
	}

	_, _ = writer.WriteString("</")
	_, _ = writer.WriteString(tag)
	_ = writer.WriteByte('>')

	delete(r.tags, node)
}

func isImageTarget(target string) bool {
	switch strings.ToLower(filepath.Ext(target)) {
	case ".apng", ".avif", ".gif", ".jpg", ".jpeg", ".jfif", ".pjpeg", ".pjp", ".png", ".svg", ".webp":
		return true
	default:
		return false
	}
}

func writeImage(writer util.BufWriter, target, label string) {
	_, _ = writer.WriteString(`<img src="`)
	_, _ = writer.Write(util.EscapeHTML([]byte(target)))
	_, _ = writer.WriteString(`" alt="`)
	_, _ = writer.Write(util.EscapeHTML([]byte(label)))
	_, _ = writer.WriteString(`" loading="lazy">`)
}
