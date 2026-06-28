package markdown

import (
	"embed"
	"fmt"
	"io/fs"
	"strings"
	"text/template"

	yaml "gopkg.in/yaml.v2"
)

// maxTemplateOutputBytes is the hard cap on bytes a single template execution may produce.
// A write past this limit halts Execute with an error — the only reliable DoS guard since
// context cancellation cannot stop text/template mid-execution.
const maxTemplateOutputBytes = 64 * 1024

//go:embed templates
var builtinFS embed.FS

// DefaultRegistry is the built-in registry parsed from the repo-embedded templates at
// process startup. Wire it into services via Service.WithRegistry or pass it directly.
var DefaultRegistry = mustNewRegistry(builtinFS)

func mustNewRegistry(fsys fs.FS) Registry {
	r, err := NewRegistry(fsys)
	if err != nil {
		panic(fmt.Sprintf("markdown: init built-in template registry: %v", err))
	}

	return r
}

// Registry holds a set of pre-parsed, trusted Go text/template files.
// Data passed to every template execution is always a plain map[string]any —
// no domain struct is ever exposed (ADR-0004).
type Registry struct {
	set *template.Template
}

// NewRegistry parses all templates/*.tmpl files from fsys into a Registry.
// fsys is typically an embed.FS but any io/fs.FS with a templates/ sub-directory works.
func NewRegistry(fsys fs.FS) (Registry, error) {
	tmpl, err := template.New("").
		Funcs(templateFuncMap).
		Option("missingkey=zero").
		ParseFS(fsys, "templates/*.tmpl")
	if err != nil {
		return Registry{}, fmt.Errorf("parse templates: %w", err)
	}

	return Registry{set: tmpl}, nil
}

// allowedNotices maps the short notice names used in the `notices:` frontmatter key to
// their repo-embedded template names. Unknown names are silently ignored to preserve the
// trusted-template boundary (ADR-0004). This is the single authoritative list.
var allowedNotices = map[string]string{
	"stub":           "notice_stub",
	"needs-citation": "notice_needs_citation",
	"spoiler":        "notice_spoiler",
}

// categoryInfoboxTemplates maps a page's primary category name to the infobox template
// to auto-select when no explicit "infobox:" frontmatter key is set. Keep this map as
// the single authoritative mapping (ADR-0004 §Selection).
var categoryInfoboxTemplates = map[string]string{
	"Страны":    "infobox_country",
	"Персонажи": "infobox_character",
	"Города":    "infobox_city",
}

// resolveInfoboxTemplate returns the infobox template name to use for a page:
//  1. Explicit "infobox: <name>" frontmatter key wins.
//  2. Otherwise the primary category is checked against categoryInfoboxTemplates.
//  3. Returns "" when neither applies (no infobox template is run).
func resolveInfoboxTemplate(data map[string]any) string {
	if name, ok := data["infobox"].(string); ok {
		if name = strings.TrimSpace(name); name != "" {
			return name
		}
	}

	cats := ExtractCategories(data)
	if len(cats) > 0 {
		if tmpl, ok := categoryInfoboxTemplates[cats[0]]; ok {
			return tmpl
		}
	}

	return ""
}

// ExpandTemplates applies any infobox/notice templates named in the YAML frontmatter of
// source, prepending their markdown output to the body (infobox first, then notices in
// order). Pages without infobox/notices frontmatter keys are returned unchanged.
//
// Infobox selection order: (1) explicit "infobox: <name>" frontmatter key; (2) primary
// category mapped via categoryInfoboxTemplates; (3) if a named template is not found in
// the registry, "infobox_default" is tried as a fallback.
//
// Data passed to each template is a plain map[string]any — never a domain struct,
// ensuring no method-abuse or accidental field leakage (ADR-0004 trust model).
func ExpandTemplates(source string, registry Registry) (string, error) {
	if registry.set == nil {
		return source, nil
	}

	data := parseFrontmatterData(source)
	if len(data) == 0 {
		return source, nil
	}

	infoboxName := resolveInfoboxTemplate(data)
	_, hasNotices := data["notices"]

	if infoboxName == "" && !hasNotices {
		return source, nil
	}

	fm, body := splitFrontmatter(source)

	var prepended []string

	if infoboxName != "" {
		out, err := execTemplate(registry.set, infoboxName, data)
		if err != nil {
			return "", fmt.Errorf("infobox template %q: %w", infoboxName, err)
		}

		// Named template not found in registry → try infobox_default as fallback.
		if out == "" && registry.set.Lookup(infoboxName) == nil && registry.set.Lookup(infoboxName+".tmpl") == nil {
			out, err = execTemplate(registry.set, "infobox_default", data)
			if err != nil {
				return "", fmt.Errorf("infobox template %q: %w", "infobox_default", err)
			}
		}

		if strings.TrimSpace(out) != "" {
			prepended = append(prepended, strings.TrimRight(out, "\n"))
		}
	}

	for _, name := range toStringSlice(data["notices"]) {
		tmplName, ok := allowedNotices[name]
		if !ok {
			continue // unknown notice names are silently ignored (ADR-0004 trust boundary)
		}

		out, err := execTemplate(registry.set, tmplName, data)
		if err != nil {
			return "", fmt.Errorf("notice template %q: %w", name, err)
		}

		if strings.TrimSpace(out) != "" {
			prepended = append(prepended, strings.TrimRight(out, "\n"))
		}
	}

	if len(prepended) == 0 {
		return source, nil
	}

	var sb strings.Builder

	if fm != "" {
		sb.WriteString(fm)
		sb.WriteByte('\n')
	}

	for _, p := range prepended {
		sb.WriteByte('\n')
		sb.WriteString(p)
		sb.WriteByte('\n')
	}

	trimmedBody := strings.TrimLeft(body, "\n")
	if trimmedBody != "" {
		sb.WriteByte('\n')
		sb.WriteString(trimmedBody)
	}

	return sb.String(), nil
}

// execTemplate looks up name (and name+".tmpl") in set and executes it with data through
// a size-capped writer. Returns ("", nil) when the template does not exist.
func execTemplate(set *template.Template, name string, data map[string]any) (string, error) {
	tmpl := set.Lookup(name)
	if tmpl == nil {
		tmpl = set.Lookup(name + ".tmpl")
	}

	if tmpl == nil {
		return "", nil
	}

	w := &cappedWriter{limit: maxTemplateOutputBytes}
	if err := tmpl.Execute(w, data); err != nil {
		return "", err
	}

	return w.String(), nil
}

// cappedWriter halts template execution with an error if more than limit bytes are written.
// This is the only reliable guard against runaway templates, since context cancellation
// cannot stop text/template mid-execution (ADR-0004 §Mitigations).
type cappedWriter struct {
	sb    strings.Builder
	n     int
	limit int
}

func (w *cappedWriter) Write(p []byte) (int, error) {
	w.n += len(p)
	if w.n > w.limit {
		return 0, fmt.Errorf("template output exceeds %d-byte cap", w.limit)
	}

	return w.sb.Write(p)
}

func (w *cappedWriter) String() string { return w.sb.String() }

// templateFuncMap is the vetted set of pure, bounded helper functions available to templates.
// Generators (seq/until), file, network, and time functions are intentionally excluded per ADR-0004.
var templateFuncMap = template.FuncMap{
	"label": func(s string) string {
		s = strings.TrimSpace(s)
		if s == "" {
			return ""
		}

		r := []rune(s)

		return strings.ToUpper(string(r[0])) + string(r[1:])
	},
	"default": func(def, val any) any {
		switch v := val.(type) {
		case string:
			if strings.TrimSpace(v) == "" {
				return def
			}

			return v
		case nil:
			return def
		default:
			return val
		}
	},
	"join": func(sep string, items any) string {
		switch v := items.(type) {
		case []any:
			parts := make([]string, 0, len(v))
			for _, item := range v {
				parts = append(parts, fmt.Sprint(item))
			}

			return strings.Join(parts, sep)
		case []string:
			return strings.Join(v, sep)
		default:
			return fmt.Sprint(items)
		}
	},
}

// parseFrontmatterData extracts the YAML frontmatter from source and returns it as a
// plain map[string]any suitable for use as template data. Nested maps are recursively
// normalised from yaml.v2's map[interface{}]interface{} to map[string]any so that
// Go template dot-notation works on all levels. Returns nil when no frontmatter is found
// or when the YAML is unparseable (mirrors the silent-fail behaviour of goldmark-meta).
func parseFrontmatterData(source string) map[string]any {
	lines := strings.Split(normalizeLineEndings(source), "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return nil
	}

	end := -1

	for i := 1; i < len(lines); i++ {
		trimmed := strings.TrimSpace(lines[i])
		if trimmed == "---" || trimmed == "..." {
			end = i

			break
		}
	}

	if end == -1 {
		return nil
	}

	raw := strings.Join(lines[1:end], "\n")
	if strings.TrimSpace(raw) == "" {
		return nil
	}

	var m map[string]any
	if err := yaml.Unmarshal([]byte(raw), &m); err != nil {
		return nil
	}

	if result, ok := normalizeYAMLValue(m).(map[string]any); ok {
		return result
	}

	return nil
}

// normalizeYAMLValue recursively converts map[interface{}]interface{} (yaml.v2 default)
// to map[string]any so text/template field access works on nested structures.
func normalizeYAMLValue(v any) any {
	switch typed := v.(type) {
	case map[interface{}]interface{}:
		out := make(map[string]any, len(typed))
		for k, val := range typed {
			out[fmt.Sprint(k)] = normalizeYAMLValue(val)
		}

		return out
	case map[string]any:
		for k, val := range typed {
			typed[k] = normalizeYAMLValue(val)
		}

		return typed
	case []any:
		for i, item := range typed {
			typed[i] = normalizeYAMLValue(item)
		}

		return typed
	default:
		return v
	}
}

// splitFrontmatter splits source into the frontmatter block (including delimiters) and the body.
// If no frontmatter delimiter is found fm is empty and body is the full source.
func splitFrontmatter(source string) (fm, body string) {
	lines := strings.Split(normalizeLineEndings(source), "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return "", source
	}

	for i := 1; i < len(lines); i++ {
		trimmed := strings.TrimSpace(lines[i])
		if trimmed == "---" || trimmed == "..." {
			return strings.Join(lines[:i+1], "\n"), strings.Join(lines[i+1:], "\n")
		}
	}

	return "", source
}

// toStringSlice coerces a []any or []string to []string, skipping blank entries.
func toStringSlice(v any) []string {
	switch typed := v.(type) {
	case []any:
		out := make([]string, 0, len(typed))
		for _, item := range typed {
			if s, ok := item.(string); ok {
				s = strings.TrimSpace(s)
				if s != "" {
					out = append(out, s)
				}
			}
		}

		return out
	case []string:
		return typed
	default:
		return nil
	}
}
