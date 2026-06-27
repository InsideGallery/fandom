package diff

import (
	"reflect"
	"testing"
)

func TestUnifiedDiffCyrillicFixtures(t *testing.T) {
	t.Parallel()

	base := "# Аккардион\n\nСтолица: Виренор\nРека: Лунная\n"
	proposed := "# Аккардион\n\nСтолица: Виренор\nРека: Серебряная\nНовый район: Сад\n"

	got := UnifiedDiff(base, proposed)
	if len(got) != 1 {
		t.Fatalf("len(hunks) = %d, want 1: %#v", len(got), got)
	}

	want := Hunk{
		OldStart: 1,
		OldLines: 4,
		NewStart: 1,
		NewLines: 5,
		Lines: []Line{
			{Type: OperationEqual, OldLine: 1, NewLine: 1, Content: "# Аккардион"},
			{Type: OperationEqual, OldLine: 2, NewLine: 2, Content: ""},
			{Type: OperationEqual, OldLine: 3, NewLine: 3, Content: "Столица: Виренор"},
			{Type: OperationDelete, OldLine: 4, Content: "Река: Лунная"},
			{Type: OperationInsert, NewLine: 4, Content: "Река: Серебряная"},
			{Type: OperationInsert, NewLine: 5, Content: "Новый район: Сад"},
		},
	}

	if !reflect.DeepEqual(got[0], want) {
		t.Fatalf("hunk = %#v, want %#v", got[0], want)
	}
}

func TestUnifiedDiffNoChangesReturnsNoHunks(t *testing.T) {
	t.Parallel()

	got := UnifiedDiff("Аккардион\nВиренор\n", "Аккардион\nВиренор\n")
	if len(got) != 0 {
		t.Fatalf("len(hunks) = %d, want 0: %#v", len(got), got)
	}
}

func TestUnifiedDiffNewCyrillicDocument(t *testing.T) {
	t.Parallel()

	got := UnifiedDiff("", "# Виренор\n\nПервый текст\n")
	if len(got) != 1 {
		t.Fatalf("len(hunks) = %d, want 1: %#v", len(got), got)
	}

	want := Hunk{
		OldStart: 0,
		OldLines: 0,
		NewStart: 1,
		NewLines: 3,
		Lines: []Line{
			{Type: OperationInsert, NewLine: 1, Content: "# Виренор"},
			{Type: OperationInsert, NewLine: 2, Content: ""},
			{Type: OperationInsert, NewLine: 3, Content: "Первый текст"},
		},
	}

	if !reflect.DeepEqual(got[0], want) {
		t.Fatalf("hunk = %#v, want %#v", got[0], want)
	}
}
