package mongomigrate

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"strings"

	coremongodb "github.com/InsideGallery/core/db/mongodb"
)

const (
	// EnvRuntimeSchemaMode controls startup schema behavior.
	// Supported values: verify, compatibility.
	EnvRuntimeSchemaMode = "MONGODB_SCHEMA_RUNTIME_MODE"

	// EnvMissingMigrationPolicy controls startup behavior when migrations are pending.
	// Supported values: fail, warn.
	EnvMissingMigrationPolicy = "MONGODB_SCHEMA_MISSING_POLICY"
)

type RuntimeSchemaMode string

const (
	RuntimeSchemaModeVerify        RuntimeSchemaMode = "verify"
	RuntimeSchemaModeCompatibility RuntimeSchemaMode = "compatibility"
)

type MissingMigrationPolicy string

const (
	MissingMigrationPolicyFail MissingMigrationPolicy = "fail"
	MissingMigrationPolicyWarn MissingMigrationPolicy = "warn"
)

type StartupPolicy struct {
	Mode          RuntimeSchemaMode
	MissingPolicy MissingMigrationPolicy
}

func (p StartupPolicy) CompatibilityMode() bool {
	return p.Mode == RuntimeSchemaModeCompatibility
}

func LoadStartupPolicyFromEnv() (StartupPolicy, error) {
	mode := RuntimeSchemaMode(strings.TrimSpace(strings.ToLower(os.Getenv(EnvRuntimeSchemaMode))))
	if mode == "" {
		mode = RuntimeSchemaModeVerify
	}

	if !slices.Contains([]RuntimeSchemaMode{
		RuntimeSchemaModeVerify,
		RuntimeSchemaModeCompatibility,
	}, mode) {
		return StartupPolicy{}, fmt.Errorf("invalid %s: %q", EnvRuntimeSchemaMode, mode)
	}

	policy := MissingMigrationPolicy(strings.TrimSpace(strings.ToLower(os.Getenv(EnvMissingMigrationPolicy))))
	if policy == "" {
		policy = MissingMigrationPolicyFail
	}

	if !slices.Contains([]MissingMigrationPolicy{
		MissingMigrationPolicyFail,
		MissingMigrationPolicyWarn,
	}, policy) {
		return StartupPolicy{}, fmt.Errorf("invalid %s: %q", EnvMissingMigrationPolicy, policy)
	}

	return StartupPolicy{
		Mode:          mode,
		MissingPolicy: policy,
	}, nil
}

func ResolveRuntimeOwnership(ctx context.Context, client *coremongodb.MongoClient, serviceName string) (StartupPolicy, error) {
	if strings.TrimSpace(serviceName) == "" {
		serviceName = "unknown"
	}

	startupPolicy, err := LoadStartupPolicyFromEnv()
	if err != nil {
		return StartupPolicy{}, err
	}

	if startupPolicy.CompatibilityMode() {
		slog.Warn(
			"mongo runtime schema compatibility mode enabled; startup index mutation remains active",
			"service", serviceName,
			"env", EnvRuntimeSchemaMode,
			"value", startupPolicy.Mode,
		)

		return startupPolicy, nil
	}

	runner := NewRunner(client, Options{
		Directory: DefaultMigrationsDir,
	})

	plan, err := runner.Plan(ctx)
	if err != nil {
		return StartupPolicy{}, fmt.Errorf("build mongo migration plan: %w", err)
	}

	if err := enforcePendingMigrationPolicy(startupPolicy, serviceName, plan); err != nil {
		return StartupPolicy{}, err
	}

	slog.Info(
		"mongo runtime schema verified in migration-first mode",
		"service", serviceName,
		"mode", startupPolicy.Mode,
		"missing_policy", startupPolicy.MissingPolicy,
	)

	return startupPolicy, nil
}

func ApplyCompatibilityEnsureIndexes(
	ctx context.Context,
	startupPolicy StartupPolicy,
	ensureIndexes func(context.Context) error,
) error {
	if ensureIndexes == nil {
		return fmt.Errorf("ensure indexes callback is required")
	}

	if !startupPolicy.CompatibilityMode() {
		return nil
	}

	return ensureIndexes(ctx)
}

func enforcePendingMigrationPolicy(startupPolicy StartupPolicy, serviceName string, plan Plan) error {
	pending := pendingMigrationIDs(plan)
	if len(pending) == 0 {
		return nil
	}

	joinedIDs := strings.Join(pending, ", ")

	if startupPolicy.MissingPolicy == MissingMigrationPolicyWarn {
		slog.Warn(
			"pending mongo migrations detected; service will continue due warning policy",
			"service", serviceName,
			"pending_ids", joinedIDs,
			"recommended_command", "make mongodb-migration-apply",
		)

		return nil
	}

	return fmt.Errorf(
		"pending mongo migrations detected for %s: %s (run make mongodb-migration-apply before starting the service)",
		serviceName,
		joinedIDs,
	)
}

func pendingMigrationIDs(plan Plan) []string {
	pending := make([]string, 0, plan.PendingCount())

	for _, entry := range plan.Migrations {
		if entry.Applied {
			continue
		}

		pending = append(pending, entry.ID)
	}

	return pending
}
