package markdown

import "testing"

func TestPlainTextStripsHTMLTags(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "simple paragraph",
			input: "<p>Hello world</p>",
			want:  "Hello world",
		},
		{
			name:  "heading and paragraph",
			input: "<h1>Title</h1><p>Body text here.</p>",
			want:  "TitleBody text here.",
		},
		{
			name:  "nested tags",
			input: "<p><strong>bold</strong> and <em>italic</em></p>",
			want:  "bold and italic",
		},
		{
			name:  "script tag removed",
			input: "<p>Safe</p><script>evil()</script>",
			want:  "Safe",
		},
		{
			name:  "empty input",
			input: "",
			want:  "",
		},
		{
			name:  "no tags",
			input: "plain text",
			want:  "plain text",
		},
		{
			name:  "cyrillic content preserved",
			input: "<p>Аккордион — мир тёмного фэнтези.</p>",
			want:  "Аккордион — мир тёмного фэнтези.",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := PlainText(tc.input)
			if got != tc.want {
				t.Fatalf("PlainText(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
	}
}
