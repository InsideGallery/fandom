package markdown

import (
	"bytes"
	"regexp"
	"strings"

	"github.com/microcosm-cc/bluemonday"
	"github.com/yuin/goldmark"
	meta "github.com/yuin/goldmark-meta"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	goldhtml "github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/text"
)

type Heading struct {
	Level int    `json:"level"`
	Text  string `json:"text"`
	ID    string `json:"id"`
}

func Render(source string, options ...Option) (html string, links []Link, headings []Heading, infobox Infobox) {
	config := newRenderConfig(options)
	resolver := newPageResolver(config.pages, config.hrefBuilder)
	markdown := newMarkdown(resolver)
	renderSource := []byte(stripFactLines(source))
	context := parser.NewContext()
	document := markdown.Parser().Parse(text.NewReader(renderSource), parser.WithContext(context))

	headings = collectHeadings(renderSource, document)
	infobox = buildInfobox(meta.GetItems(context), extractFactItems(source))
	links = collectLinks(source, resolver)

	var buffer bytes.Buffer
	if err := markdown.Renderer().Render(&buffer, renderSource, document); err != nil {
		return "", links, headings, infobox
	}

	return sanitizeHTML(buffer.String()), links, headings, infobox
}

func newMarkdown(resolver *pageResolver) goldmark.Markdown {
	return goldmark.New(
		goldmark.WithExtensions(
			extension.Table,
			meta.New(),
			&wikiExtension{renderer: newMarkdownLinkRenderer(resolver)},
		),
		goldmark.WithParserOptions(parser.WithAutoHeadingID()),
		goldmark.WithRendererOptions(goldhtml.WithUnsafe()),
	)
}

func collectHeadings(source []byte, document ast.Node) []Heading {
	headings := make([]Heading, 0)

	_ = ast.Walk(document, func(node ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}

		heading, ok := node.(*ast.Heading)
		if !ok {
			return ast.WalkContinue, nil
		}

		text := strings.TrimSpace(nodeText(source, heading))
		if text == "" {
			return ast.WalkContinue, nil
		}

		headings = append(headings, Heading{
			Level: heading.Level,
			Text:  text,
			ID:    headingID(heading, text),
		})

		return ast.WalkContinue, nil
	})

	return headings
}

func headingID(heading *ast.Heading, text string) string {
	value, ok := heading.AttributeString("id")
	if !ok {
		return Slug(text)
	}

	switch typed := value.(type) {
	case []byte:
		return string(typed)
	case string:
		return typed
	default:
		return Slug(text)
	}
}

func nodeText(source []byte, node ast.Node) string {
	var buffer bytes.Buffer
	writeNodeText(&buffer, source, node)

	return buffer.String()
}

func writeNodeText(buffer *bytes.Buffer, source []byte, node ast.Node) {
	switch typed := node.(type) {
	case *ast.Text:
		_, _ = buffer.Write(typed.Segment.Value(source))
		if typed.SoftLineBreak() || typed.HardLineBreak() {
			_ = buffer.WriteByte(' ')
		}
	case *ast.String:
		_, _ = buffer.Write(typed.Value)
	default:
		for child := node.FirstChild(); child != nil; child = child.NextSibling() {
			writeNodeText(buffer, source, child)
		}
	}
}

var (
	allowedClassPattern = regexp.MustCompile(`^(wiki-link|missing-link|fact-grid|wiki-notice--(stub|needs-citation|spoiler))$`)
	headingIDPattern    = regexp.MustCompile(`^[A-Za-z0-9_\-:.]+$`)
	lazyLoadingPattern  = regexp.MustCompile(`^lazy$`)
)

func sanitizeHTML(input string) string {
	policy := bluemonday.UGCPolicy()
	policy.AllowRelativeURLs(true)
	policy.RequireNoFollowOnLinks(false)
	policy.RequireNoReferrerOnLinks(false)
	policy.AllowTables()
	policy.AllowAttrs("class").Matching(allowedClassPattern).OnElements("a", "span", "dl")
	policy.AllowAttrs("id").Matching(headingIDPattern).OnElements("h1", "h2", "h3", "h4", "h5", "h6")
	policy.AllowAttrs("loading").Matching(lazyLoadingPattern).OnElements("img")

	return policy.Sanitize(input)
}
