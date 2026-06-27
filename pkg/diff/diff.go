// Package diff builds structured, line-oriented unified diffs for wiki review.
package diff

import (
	"strings"

	"github.com/sergi/go-diff/diffmatchpatch"
)

const defaultContextLines = 3

// Operation identifies how a diff line should be rendered.
type Operation string

const (
	// OperationEqual is unchanged context.
	OperationEqual Operation = "equal"
	// OperationDelete is a line removed from the base text.
	OperationDelete Operation = "delete"
	// OperationInsert is a line added by the proposed text.
	OperationInsert Operation = "insert"
)

// Line is one structured line in a unified diff hunk.
type Line struct {
	Type    Operation `json:"type"`
	OldLine int       `json:"old_line,omitempty"`
	NewLine int       `json:"new_line,omitempty"`
	Content string    `json:"content"`
}

// Hunk is a compact unified-diff block with surrounding context.
type Hunk struct {
	OldStart int    `json:"old_start"`
	OldLines int    `json:"old_lines"`
	NewStart int    `json:"new_start"`
	NewLines int    `json:"new_lines"`
	Lines    []Line `json:"lines"`
}

type hunkRange struct {
	start int
	end   int
}

// UnifiedDiff returns line-mode unified diff hunks for base and proposed text.
func UnifiedDiff(base, proposed string) []Hunk {
	dmp := diffmatchpatch.New()
	chars1, chars2, lineArray := dmp.DiffLinesToChars(base, proposed)
	diffs := dmp.DiffMain(chars1, chars2, false)
	diffs = dmp.DiffCleanupSemantic(diffs)
	diffs = dmp.DiffCharsToLines(diffs, lineArray)

	return buildHunks(diffLines(diffs))
}

func diffLines(diffs []diffmatchpatch.Diff) []Line {
	lines := make([]Line, 0)
	oldLine := 1
	newLine := 1

	for _, item := range diffs {
		for _, content := range splitDiffText(item.Text) {
			line := Line{
				Type:    lineOperation(item.Type),
				Content: content,
			}

			if item.Type != diffmatchpatch.DiffInsert {
				line.OldLine = oldLine
				oldLine++
			}

			if item.Type != diffmatchpatch.DiffDelete {
				line.NewLine = newLine
				newLine++
			}

			lines = append(lines, line)
		}
	}

	return lines
}

func splitDiffText(text string) []string {
	if text == "" {
		return nil
	}

	parts := strings.SplitAfter(text, "\n")

	lines := make([]string, 0, len(parts))
	for _, part := range parts {
		if part == "" {
			continue
		}

		lines = append(lines, strings.TrimSuffix(part, "\n"))
	}

	return lines
}

func lineOperation(operation diffmatchpatch.Operation) Operation {
	switch operation {
	case diffmatchpatch.DiffDelete:
		return OperationDelete
	case diffmatchpatch.DiffInsert:
		return OperationInsert
	default:
		return OperationEqual
	}
}

func buildHunks(lines []Line) []Hunk {
	ranges := hunkRanges(lines)
	hunks := make([]Hunk, 0, len(ranges))

	for _, item := range ranges {
		hunkLines := append([]Line(nil), lines[item.start:item.end]...)
		hunks = append(hunks, newHunk(hunkLines))
	}

	return hunks
}

func hunkRanges(lines []Line) []hunkRange {
	ranges := make([]hunkRange, 0)

	for i, line := range lines {
		if line.Type == OperationEqual {
			continue
		}

		start := max(0, i-defaultContextLines)
		end := min(len(lines), i+defaultContextLines+1)

		if len(ranges) == 0 || start > ranges[len(ranges)-1].end {
			ranges = append(ranges, hunkRange{start: start, end: end})
			continue
		}

		if end > ranges[len(ranges)-1].end {
			ranges[len(ranges)-1].end = end
		}
	}

	return ranges
}

func newHunk(lines []Line) Hunk {
	hunk := Hunk{Lines: lines}

	for _, line := range lines {
		if line.Type != OperationInsert {
			if hunk.OldStart == 0 {
				hunk.OldStart = line.OldLine
			}

			hunk.OldLines++
		}

		if line.Type != OperationDelete {
			if hunk.NewStart == 0 {
				hunk.NewStart = line.NewLine
			}

			hunk.NewLines++
		}
	}

	return hunk
}
