package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/InsideGallery/fandom/pkg/mongomigrate"

	"github.com/InsideGallery/core/db/mongodb"
)

func main() {
	os.Exit(run(os.Stdout))
}

func run(out *os.File) int {
	apply := flag.Bool("apply", false, "apply pending migrations (default is dry-run plan mode)")
	driftCheck := flag.Bool(
		"drift-check",
		false,
		"validate expected migration index contracts against live MongoDB indexes",
	)
	path := flag.String("path", mongomigrate.DefaultMigrationsDir, "migration artifacts directory")

	flag.Parse()

	if *apply && *driftCheck {
		slog.Error("invalid flags: --apply and --drift-check are mutually exclusive")
		return 1
	}

	ctx := context.Background()

	mongoConfig, err := mongodb.GetConnectionConfigFromEnv()
	if err != nil {
		slog.Error("failed to parse mongodb config", "err", err)
		return 1
	}

	mongoStore := mongodb.NewClientStore(nil)

	mongoClient, err := mongoStore.GetOrCreate(mongoConfig)
	if err != nil {
		slog.Error("failed to connect to mongodb", "err", err)
		return 1
	}

	defer func() {
		if err := mongoStore.Close(ctx); err != nil {
			slog.Error("failed to close mongodb", "err", err)
		}
	}()

	runner := mongomigrate.NewRunner(mongoClient, mongomigrate.Options{
		Directory: *path,
	})

	if *driftCheck {
		report, err := runner.CheckIndexDrift(ctx)
		if err != nil {
			slog.Error("failed to run drift check", "err", err)
			return 1
		}

		writeDriftReport(out, report)

		if report.HasDrift() {
			slog.Error("mongo index drift detected",
				"pending_migrations", len(report.PendingMigrationIDs),
				"missing_indexes", len(report.MissingIndexes),
				"mismatched_indexes", len(report.MismatchedIndexes))

			return 2
		}

		slog.Info("mongo index drift check passed", "expected_indexes", len(report.ExpectedIndexes))

		return 0
	}

	plan, err := runner.Plan(ctx)
	if err != nil {
		slog.Error("failed to build migration plan", "err", err)
		return 1
	}

	writePlan(out, plan)

	if !*apply {
		slog.Info("mongo migration dry-run completed",
			"total", len(plan.Migrations),
			"pending", plan.PendingCount())

		return 0
	}

	report, err := runner.Apply(ctx)
	if err != nil {
		slog.Error("failed to apply migrations", "err", err, "applied", report.Applied, "skipped", report.Skipped)
		return 1
	}

	slog.Info("mongo migrations applied",
		"total", report.Total,
		"applied", report.Applied,
		"skipped", report.Skipped)

	return 0
}

func writePlan(out *os.File, plan mongomigrate.Plan) {
	if len(plan.Migrations) == 0 {
		fmt.Fprintln(out, "no migration artifacts found")
		return
	}

	writer := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(writer, "ID\tFILE\tSTATUS\tDESCRIPTION")

	for _, migration := range plan.Migrations {
		status := "PENDING"
		if migration.Applied {
			status = "APPLIED"
		}

		fmt.Fprintf(writer, "%s\t%s\t%s\t%s\n",
			migration.ID,
			migration.File,
			status,
			migration.Description,
		)
	}

	_ = writer.Flush()
}

func writeDriftReport(out *os.File, report mongomigrate.DriftReport) {
	fmt.Fprintln(out, "MONGO INDEX DRIFT REPORT")
	fmt.Fprintf(out, "expected_indexes\t%d\n", len(report.ExpectedIndexes))
	fmt.Fprintf(out, "pending_migrations\t%d\n", len(report.PendingMigrationIDs))
	fmt.Fprintf(out, "missing_indexes\t%d\n", len(report.MissingIndexes))
	fmt.Fprintf(out, "mismatched_indexes\t%d\n", len(report.MismatchedIndexes))
	fmt.Fprintln(out)

	if len(report.PendingMigrationIDs) > 0 {
		fmt.Fprintln(out, "PENDING MIGRATIONS")

		for _, migrationID := range report.PendingMigrationIDs {
			fmt.Fprintf(out, "- %s\n", migrationID)
		}

		fmt.Fprintln(out)
	}

	if len(report.MissingIndexes) > 0 {
		fmt.Fprintln(out, "MISSING INDEXES")
		writer := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
		fmt.Fprintln(writer, "COLLECTION\tNAME\tKEYS\tUNIQUE\tSPARSE\tEXPIRE_AFTER_SECONDS")

		for _, missing := range report.MissingIndexes {
			fmt.Fprintf(
				writer,
				"%s\t%s\t%s\t%t\t%t\t%s\n",
				missing.Collection,
				missing.Name,
				formatKeys(missing.Keys),
				missing.Unique,
				missing.Sparse,
				formatExpireAfterSeconds(missing.ExpireAfterSeconds),
			)
		}

		_ = writer.Flush()

		fmt.Fprintln(out)
	}

	if len(report.MismatchedIndexes) > 0 {
		fmt.Fprintln(out, "MISMATCHED INDEXES")
		writer := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
		fmt.Fprintln(writer, "COLLECTION\tNAME\tPROBLEMS")

		for _, mismatch := range report.MismatchedIndexes {
			fmt.Fprintf(
				writer,
				"%s\t%s\t%s\n",
				mismatch.Expected.Collection,
				mismatch.Expected.Name,
				strings.Join(mismatch.Problems, "; "),
			)
		}

		_ = writer.Flush()

		fmt.Fprintln(out)
	}

	if !report.HasDrift() {
		fmt.Fprintln(out, "No drift detected.")
	}
}

func formatKeys(keys []mongomigrate.IndexKeyContract) string {
	if len(keys) == 0 {
		return "<none>"
	}

	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		parts = append(parts, fmt.Sprintf("%s:%d", key.Field, key.Order))
	}

	return strings.Join(parts, ",")
}

func formatExpireAfterSeconds(expireAfterSeconds *int32) string {
	if expireAfterSeconds == nil {
		return "none"
	}

	return fmt.Sprintf("%d", *expireAfterSeconds)
}
