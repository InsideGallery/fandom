package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/InsideGallery/fandom/pkg/mongomigrate"
)

func TestWritePlanSmoke(t *testing.T) {
	output := captureFileOutput(t, func(out *os.File) {
		writePlan(out, mongomigrate.Plan{
			Migrations: []mongomigrate.PlanEntry{
				{
					ID:          "202604060001",
					Description: "bootstrap schema_migrations applied_at index",
					File:        "202604060001_schema_migrations_applied_at_idx.json",
				},
			},
		})
	})

	for _, want := range []string{
		"ID",
		"202604060001",
		"PENDING",
		"bootstrap schema_migrations applied_at index",
	} {
		if !strings.Contains(output, want) {
			t.Fatalf("writePlan output %q does not contain %q", output, want)
		}
	}
}

func TestWriteDriftReportSmoke(t *testing.T) {
	expireAfterSeconds := int32(0)

	output := captureFileOutput(t, func(out *os.File) {
		writeDriftReport(out, mongomigrate.DriftReport{
			ExpectedIndexes: []mongomigrate.IndexContract{
				{
					Collection:         "schema_migrations",
					Name:               "schema_migrations_applied_at_idx",
					Keys:               []mongomigrate.IndexKeyContract{{Field: "applied_at", Order: -1}},
					ExpireAfterSeconds: &expireAfterSeconds,
				},
			},
			PendingMigrationIDs: []string{"202604060001"},
			MissingIndexes: []mongomigrate.IndexContract{
				{
					Collection: "schema_migrations",
					Name:       "schema_migrations_applied_at_idx",
					Keys:       []mongomigrate.IndexKeyContract{{Field: "applied_at", Order: -1}},
				},
			},
			MismatchedIndexes: []mongomigrate.IndexMismatch{
				{
					Expected: mongomigrate.IndexContract{
						Collection: "accounts",
						Name:       "email_1",
					},
					Problems: []string{"unique mismatch"},
				},
			},
		})
	})

	for _, want := range []string{
		"MONGO INDEX DRIFT REPORT",
		"202604060001",
		"schema_migrations_applied_at_idx",
		"applied_at:-1",
		"unique mismatch",
	} {
		if !strings.Contains(output, want) {
			t.Fatalf("writeDriftReport output %q does not contain %q", output, want)
		}
	}
}

func TestSeedSystemAuthorAccount_ExistsIsInertAndHasReaderRole(t *testing.T) {
	t.Parallel()

	raw := readTestMigrationFile(t, "202606300003_seed_system_author_account.json")

	for _, want := range []string{
		`"system-author"`,
		`"role_id": "reader"`,
		`"name": "Система"`,
		`"password": null`,
	} {
		if !strings.Contains(raw, want) {
			t.Fatalf("migration 202606300003_seed_system_author_account.json does not contain %q", want)
		}
	}
}

func readTestMigrationFile(t *testing.T, name string) string {
	t.Helper()

	path := filepath.Join("..", "..", "migrations", "mongodb", name)

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read migration file %s: %v", name, err)
	}

	return string(raw)
}

func captureFileOutput(t *testing.T, write func(*os.File)) string {
	t.Helper()

	file, err := os.CreateTemp(t.TempDir(), "migrate-output-*")
	if err != nil {
		t.Fatalf("create temp file: %v", err)
	}

	write(file)

	if _, err := file.Seek(0, io.SeekStart); err != nil {
		t.Fatalf("seek temp file: %v", err)
	}

	raw, err := io.ReadAll(file)
	if err != nil {
		t.Fatalf("read temp file: %v", err)
	}

	if err := file.Close(); err != nil {
		t.Fatalf("close temp file: %v", err)
	}

	return string(raw)
}
