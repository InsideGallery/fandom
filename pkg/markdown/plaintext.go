package markdown

import "github.com/microcosm-cc/bluemonday"

// PlainText strips all HTML tags and returns plain text suitable for full-text indexing.
func PlainText(html string) string {
	return bluemonday.StripTagsPolicy().Sanitize(html)
}
