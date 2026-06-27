package markdown

import (
	"fmt"
	"regexp"
	"strings"

	yaml "gopkg.in/yaml.v2"
)

type Infobox struct {
	Items    []InfoboxItem  `json:"items"`
	Cover    CoverHero      `json:"cover,omitempty"`
	Metadata map[string]any `json:"metadata,omitempty"`
}

type InfoboxItem struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

type CoverHero struct {
	Title  string `json:"title,omitempty"`
	Kicker string `json:"kicker,omitempty"`
	Image  string `json:"image,omitempty"`
}

var factLinePattern = regexp.MustCompile(`^#{1,6}\s+-\s*([^:]+):\s*(.*)$`)

func extractFactItems(source string) []InfoboxItem {
	lines := strings.Split(normalizeLineEndings(source), "\n")
	items := make([]InfoboxItem, 0)

	for _, line := range lines {
		match := factLinePattern.FindStringSubmatch(line)
		if match == nil {
			continue
		}

		key := strings.TrimSpace(match[1])
		value := strings.TrimSpace(match[2])

		if key == "" {
			continue
		}

		items = append(items, InfoboxItem{
			Key:   key,
			Value: value,
		})
	}

	return items
}

func stripFactLines(source string) string {
	lines := strings.Split(normalizeLineEndings(source), "\n")
	output := make([]string, 0, len(lines))
	inFrontmatter := false

	for index, line := range lines {
		trimmed := strings.TrimSpace(line)
		if index == 0 && trimmed == "---" {
			inFrontmatter = true

			output = append(output, line)

			continue
		}

		if inFrontmatter {
			output = append(output, line)

			if trimmed == "---" || trimmed == "..." {
				inFrontmatter = false
			}

			continue
		}

		if factLinePattern.MatchString(line) {
			continue
		}

		output = append(output, line)
	}

	return strings.Join(output, "\n")
}

func buildInfobox(metadata yaml.MapSlice, factItems []InfoboxItem) Infobox {
	infobox := Infobox{
		Metadata: mapSliceToStringMap(metadata),
	}
	positions := make(map[string]int)

	for _, item := range metadata {
		key := strings.TrimSpace(fmt.Sprint(item.Key))
		if key == "" {
			continue
		}

		switch normalizeMetadataKey(key) {
		case "infobox", "facts", "fact-grid", "fact_grid":
			appendMetadataItems(&infobox.Items, positions, item.Value)
		case "cover", "hero":
			mergeCover(&infobox.Cover, item.Value)
		case "cover-image", "cover_image", "coverimage":
			infobox.Cover.Image = stringifyMetadataValue(item.Value)
		case "cover-title", "cover_title", "covertitle":
			infobox.Cover.Title = stringifyMetadataValue(item.Value)
		case "cover-kicker", "cover_kicker", "coverkicker":
			infobox.Cover.Kicker = stringifyMetadataValue(item.Value)
		default:
			if isReservedMetadataKey(key) {
				continue
			}

			addInfoboxItem(&infobox.Items, positions, key, stringifyMetadataValue(item.Value))
		}
	}

	for _, item := range factItems {
		addInfoboxItem(&infobox.Items, positions, item.Key, item.Value)
	}

	if len(infobox.Metadata) == 0 {
		infobox.Metadata = nil
	}

	return infobox
}

func appendMetadataItems(items *[]InfoboxItem, positions map[string]int, value any) {
	switch typed := value.(type) {
	case yaml.MapSlice:
		for _, item := range typed {
			addInfoboxItem(items, positions, fmt.Sprint(item.Key), stringifyMetadataValue(item.Value))
		}
	case map[any]any:
		for key, itemValue := range typed {
			addInfoboxItem(items, positions, fmt.Sprint(key), stringifyMetadataValue(itemValue))
		}
	case map[string]any:
		for key, itemValue := range typed {
			addInfoboxItem(items, positions, key, stringifyMetadataValue(itemValue))
		}
	case []any:
		for _, item := range typed {
			appendMetadataItems(items, positions, item)
		}
	default:
		return
	}
}

func addInfoboxItem(items *[]InfoboxItem, positions map[string]int, key, value string) {
	key = strings.TrimSpace(key)
	value = strings.TrimSpace(value)

	if key == "" {
		return
	}

	indexKey := lookupKey(key)
	if position, ok := positions[indexKey]; ok {
		(*items)[position].Value = value
		return
	}

	positions[indexKey] = len(*items)
	*items = append(*items, InfoboxItem{Key: key, Value: value})
}

func mergeCover(cover *CoverHero, value any) {
	switch typed := value.(type) {
	case yaml.MapSlice:
		for _, item := range typed {
			assignCoverField(cover, fmt.Sprint(item.Key), item.Value)
		}
	case map[any]any:
		for key, itemValue := range typed {
			assignCoverField(cover, fmt.Sprint(key), itemValue)
		}
	case map[string]any:
		for key, itemValue := range typed {
			assignCoverField(cover, key, itemValue)
		}
	}
}

func assignCoverField(cover *CoverHero, key string, value any) {
	switch normalizeMetadataKey(key) {
	case "title":
		cover.Title = stringifyMetadataValue(value)
	case "kicker", "subtitle":
		cover.Kicker = stringifyMetadataValue(value)
	case "image", "cover-image", "cover_image", "coverimage":
		cover.Image = stringifyMetadataValue(value)
	}
}

func mapSliceToStringMap(items yaml.MapSlice) map[string]any {
	if len(items) == 0 {
		return nil
	}

	result := make(map[string]any, len(items))
	for _, item := range items {
		result[fmt.Sprint(item.Key)] = item.Value
	}

	return result
}

func stringifyMetadataValue(value any) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		return strings.TrimSpace(typed)
	case fmt.Stringer:
		return strings.TrimSpace(typed.String())
	case []any:
		parts := make([]string, 0, len(typed))
		for _, item := range typed {
			if part := stringifyMetadataValue(item); part != "" {
				parts = append(parts, part)
			}
		}

		return strings.Join(parts, ", ")
	default:
		return strings.TrimSpace(fmt.Sprint(value))
	}
}

func normalizeMetadataKey(key string) string {
	return strings.ReplaceAll(Slug(key), "_", "-")
}

func isReservedMetadataKey(key string) bool {
	switch normalizeMetadataKey(key) {
	case "aliases", "alias", "tags", "tag", "slug", "path", "draft", "cover", "hero",
		"categories", "category", "redirect":
		return true
	default:
		return false
	}
}

// ExtractRouting reads redirect and aliases/alias from frontmatter metadata.
// Both the redirect target and each alias are normalized via NormalizeTarget+Slug.
func ExtractRouting(meta map[string]any) (redirect string, aliases []string) {
	if len(meta) == 0 {
		return "", nil
	}

	if v, ok := meta["redirect"]; ok {
		raw := strings.TrimSpace(fmt.Sprint(v))

		normalized := NormalizeTarget(raw)
		if normalized != "" {
			redirect = Slug(normalized)
		}
	}

	seen := make(map[string]struct{})
	addAlias := func(s string) {
		s = strings.TrimSpace(s)
		if s == "" {
			return
		}

		normalized := Slug(NormalizeTarget(s))
		if normalized == "" {
			return
		}

		if _, ok := seen[normalized]; ok {
			return
		}

		seen[normalized] = struct{}{}
		aliases = append(aliases, normalized)
	}

	if v, ok := meta["aliases"]; ok {
		switch typed := v.(type) {
		case []any:
			for _, item := range typed {
				addAlias(fmt.Sprint(item))
			}
		case string:
			for _, part := range strings.Split(typed, ",") {
				addAlias(part)
			}
		default:
			addAlias(fmt.Sprint(typed))
		}
	}

	if v, ok := meta["alias"]; ok {
		switch typed := v.(type) {
		case string:
			addAlias(typed)
		default:
			addAlias(fmt.Sprint(typed))
		}
	}

	if len(aliases) == 0 {
		aliases = nil
	}

	return redirect, aliases
}

// ExtractCategories reads categories/category from frontmatter metadata, returning a deduped trimmed slice.
func ExtractCategories(meta map[string]any) []string {
	if len(meta) == 0 {
		return nil
	}

	seen := make(map[string]struct{})
	result := make([]string, 0)

	add := func(s string) {
		s = strings.TrimSpace(s)
		if s == "" {
			return
		}

		if _, ok := seen[s]; ok {
			return
		}

		seen[s] = struct{}{}
		result = append(result, s)
	}

	if v, ok := meta["categories"]; ok {
		switch typed := v.(type) {
		case []any:
			for _, item := range typed {
				add(fmt.Sprint(item))
			}
		case string:
			for _, part := range strings.Split(typed, ",") {
				add(part)
			}
		default:
			add(fmt.Sprint(typed))
		}
	}

	if v, ok := meta["category"]; ok {
		switch typed := v.(type) {
		case string:
			add(typed)
		default:
			add(fmt.Sprint(typed))
		}
	}

	if len(result) == 0 {
		return nil
	}

	return result
}

func normalizeLineEndings(source string) string {
	return strings.ReplaceAll(strings.ReplaceAll(source, "\r\n", "\n"), "\r", "\n")
}
