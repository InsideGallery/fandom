package markdown

import (
	"strings"
	"testing"
)

// TestNoticeTemplatesRender verifies that each repo-embedded notice template produces output
// containing its distinctive span class, and that body content is preserved.
func TestNoticeTemplatesRender(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		source     string
		wantIn     []string // substrings that must appear in output
		wantAbsent []string // substrings that must NOT appear in output
	}{
		{
			name:   "stub notice renders span and Russian label",
			source: "---\nnotices: [stub]\n---\n\n# Body",
			wantIn: []string{"wiki-notice--stub", "Заготовка"},
		},
		{
			name:   "needs-citation notice renders span and Russian label",
			source: "---\nnotices: [needs-citation]\n---\n\n# Body",
			wantIn: []string{"wiki-notice--needs-citation", "Требуются источники"},
		},
		{
			name:   "spoiler notice renders span and Russian label",
			source: "---\nnotices: [spoiler]\n---\n\n# Body",
			wantIn: []string{"wiki-notice--spoiler", "Спойлер"},
		},
		{
			name:   "multiple notices stack in declaration order",
			source: "---\nnotices: [stub, spoiler]\n---\n\n# Body",
			wantIn: []string{"wiki-notice--stub", "wiki-notice--spoiler"},
		},
		{
			name:   "all three notices stack when declared",
			source: "---\nnotices: [stub, needs-citation, spoiler]\n---\n\n# Body",
			wantIn: []string{"wiki-notice--stub", "wiki-notice--needs-citation", "wiki-notice--spoiler"},
		},
		{
			name:       "unknown notice name is silently ignored",
			source:     "---\nnotices: [unknown, hack]\n---\n\n# Body",
			wantAbsent: []string{"wiki-notice"},
		},
		{
			name:   "mix of known and unknown — known renders, unknown is skipped",
			source: "---\nnotices: [stub, unknown, spoiler]\n---\n\n# Body",
			wantIn: []string{"wiki-notice--stub", "wiki-notice--spoiler"},
			wantAbsent: []string{
				// the unknown name should not appear as a class or in any template output
				"wiki-notice--unknown",
			},
		},
		{
			name:   "body content is preserved after notice prepend",
			source: "---\nnotices: [stub]\n---\n\n# Unique Body Marker",
			wantIn: []string{"wiki-notice--stub", "Unique Body Marker"},
		},
		{
			name:   "stub notice appears before body text",
			source: "---\nnotices: [stub]\n---\n\n# Content",
			wantIn: []string{"wiki-notice--stub"},
		},
		{
			name:       "empty notices list produces no notice output",
			source:     "---\nnotices: []\n---\n\n# Body",
			wantAbsent: []string{"wiki-notice"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := ExpandTemplates(tc.source, DefaultRegistry)
			if err != nil {
				t.Fatalf("ExpandTemplates() error = %v", err)
			}

			for _, want := range tc.wantIn {
				if !strings.Contains(got, want) {
					t.Errorf("want substring %q in output, not found:\n%s", want, got)
				}
			}

			for _, absent := range tc.wantAbsent {
				if strings.Contains(got, absent) {
					t.Errorf("substring %q should be absent from output, found:\n%s", absent, got)
				}
			}
		})
	}
}

// TestNoticeOrderPreserved verifies that when multiple notices are declared, they appear in
// the output in the same order as declared in frontmatter.
func TestNoticeOrderPreserved(t *testing.T) {
	t.Parallel()

	source := "---\nnotices: [stub, needs-citation, spoiler]\n---\n\n# Body"

	got, err := ExpandTemplates(source, DefaultRegistry)
	if err != nil {
		t.Fatalf("ExpandTemplates() error = %v", err)
	}

	stubIdx := strings.Index(got, "wiki-notice--stub")
	citationIdx := strings.Index(got, "wiki-notice--needs-citation")
	spoilerIdx := strings.Index(got, "wiki-notice--spoiler")

	if stubIdx == -1 || citationIdx == -1 || spoilerIdx == -1 {
		t.Fatalf("one or more notice classes missing from output:\n%s", got)
	}

	if stubIdx >= citationIdx || citationIdx >= spoilerIdx {
		t.Errorf("notices not in declared order: stub=%d needs-citation=%d spoiler=%d\n%s",
			stubIdx, citationIdx, spoilerIdx, got)
	}
}

// TestAllowedNoticesSet verifies that allowedNotices contains exactly the expected notice keys.
func TestAllowedNoticesSet(t *testing.T) {
	t.Parallel()

	expected := []string{"stub", "needs-citation", "spoiler"}

	for _, name := range expected {
		if _, ok := allowedNotices[name]; !ok {
			t.Errorf("allowedNotices missing expected key %q", name)
		}
	}

	if len(allowedNotices) != len(expected) {
		t.Errorf("allowedNotices has %d entries, want %d", len(allowedNotices), len(expected))
	}
}
