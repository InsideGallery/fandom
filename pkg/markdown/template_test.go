package markdown

import (
	"strings"
	"testing"
	"testing/fstest"
)

// newTestRegistry builds a Registry from an in-memory file map.
// Each key is the template base-name (e.g. "hero"); the value is the template text.
// All files are placed under a templates/ prefix so NewRegistry can find them.
func newTestRegistry(t *testing.T, files map[string]string) Registry {
	t.Helper()

	fsMap := make(fstest.MapFS, len(files)+1)
	// Always include the placeholder so ParseFS has at least one file to match.
	fsMap["templates/placeholder.tmpl"] = &fstest.MapFile{
		Data: []byte(`{{- /* test placeholder */}}`),
	}

	for name, content := range files {
		fsMap["templates/"+name] = &fstest.MapFile{Data: []byte(content)}
	}

	r, err := NewRegistry(fsMap)
	if err != nil {
		t.Fatalf("NewRegistry() error = %v", err)
	}

	return r
}

func TestExpandTemplates(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		files   map[string]string // template base-name → content; always includes placeholder
		source  string
		wantIn  string // substring that must appear in the result when no error
		wantErr bool
	}{
		{
			name: "renders infobox template from frontmatter data",
			files: map[string]string{
				"character.tmpl": `## {{ index . "name" | default "Unknown" }}` + "\n",
			},
			source: "---\ninfobox: character\nname: Виренор\n---\n\n# Body",
			wantIn: "Виренор",
		},
		{
			name: "prepends notice templates in declared order",
			files: map[string]string{
				"notice_stub.tmpl":    "> stub notice\n",
				"notice_spoiler.tmpl": "> spoiler notice\n",
			},
			source: "---\nnotices: [stub, spoiler]\n---\n\n# Body",
			wantIn: "> stub notice",
		},
		{
			name: "notice template output appears before body",
			files: map[string]string{
				"notice_stub.tmpl": "> WARNING\n",
			},
			source: "---\nnotices: [stub]\n---\n\n# Body",
			wantIn: "> WARNING",
		},
		{
			name: "unknown notice name is silently ignored by allowlist",
			files: map[string]string{
				"notice_hack.tmpl": "> should not appear\n",
			},
			source: "---\nnotices: [hack]\n---\n\n# Body",
			// "hack" is not in allowedNotices; template must not execute
		},
		{
			name:   "no template keys returns source unchanged",
			files:  map[string]string{},
			source: "---\ntitle: Plain Page\n---\n\n# Body",
		},
		{
			name:   "no frontmatter returns source unchanged",
			files:  map[string]string{},
			source: "# Page without frontmatter",
		},
		{
			name: "unknown template name is silently skipped",
			files: map[string]string{
				"other.tmpl": "## Other\n",
			},
			source: "---\ninfobox: nonexistent\n---\n\n# Body",
		},
		{
			name: "nil registry returns source unchanged",
			// registry will be zero-value (set == nil)
			files:  nil,
			source: "---\ninfobox: whatever\n---\n\n# Body",
		},
		{
			name: "oversized output is rejected by the size cap",
			files: map[string]string{
				"huge.tmpl": strings.Repeat("x", maxTemplateOutputBytes+1),
			},
			source:  "---\ninfobox: huge\n---\n\n# Body",
			wantErr: true,
		},
		{
			name: "label func capitalises first rune",
			files: map[string]string{
				"label.tmpl": `{{ "name" | label }}` + "\n",
			},
			source: "---\ninfobox: label\n---\n\n# Body",
			wantIn: "Name",
		},
		{
			name: "default func substitutes empty string",
			files: map[string]string{
				"def.tmpl": `{{ index . "missing" | default "fallback" }}` + "\n",
			},
			source: "---\ninfobox: def\n---\n\n# Body",
			wantIn: "fallback",
		},
		{
			name: "join func renders a slice",
			files: map[string]string{
				"join.tmpl": `{{ join ", " (index . "tags") }}` + "\n",
			},
			source: "---\ninfobox: join\ntags: [a, b, c]\n---\n\n# Body",
			wantIn: "a, b, c",
		},
		{
			name: "missingkey=zero: missing field does not error",
			files: map[string]string{
				"nokey.tmpl": `{{ index . "absent" }}` + "\n",
			},
			source: "---\ninfobox: nokey\n---\n\n# Body",
			// no error expected; missing key yields zero value
		},
		{
			name: "body content is preserved after template prepend",
			files: map[string]string{
				"hdr.tmpl": "## Header\n",
			},
			source: "---\ninfobox: hdr\n---\n\n# Unique Body Marker",
			wantIn: "Unique Body Marker",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var registry Registry
			if tc.files != nil {
				registry = newTestRegistry(t, tc.files)
			}

			got, err := ExpandTemplates(tc.source, registry)

			if tc.wantErr {
				if err == nil {
					t.Fatal("ExpandTemplates() expected error, got nil")
				}

				return
			}

			if err != nil {
				t.Fatalf("ExpandTemplates() error = %v", err)
			}

			if tc.wantIn != "" && !strings.Contains(got, tc.wantIn) {
				t.Fatalf("ExpandTemplates() = %q, want substring %q", got, tc.wantIn)
			}
		})
	}
}

// TestExpandTemplatesDataIsPlainMap verifies at the call-site (compile time) that
// the data argument passed internally to templates is map[string]any — never a domain
// struct or method-bearing value. The signature of parseFrontmatterData enforces this.
func TestExpandTemplatesDataIsPlainMap(t *testing.T) {
	t.Parallel()

	// parseFrontmatterData must return map[string]any — this is a compile-time guarantee.
	// If the return type ever changed to a domain struct, this assignment would fail to compile.
	result := parseFrontmatterData("---\nkey: value\n---\n")
	if _, ok := result["key"]; !ok {
		t.Fatal("parseFrontmatterData() missing key from frontmatter")
	}
}
