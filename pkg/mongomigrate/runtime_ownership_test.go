package mongomigrate

import (
	"context"
	"strings"
	"testing"
)

func TestLoadStartupPolicyFromEnvDefaults(t *testing.T) {
	t.Setenv(EnvRuntimeSchemaMode, "")
	t.Setenv(EnvMissingMigrationPolicy, "")

	startupPolicy, err := LoadStartupPolicyFromEnv()
	if err != nil {
		t.Fatalf("LoadStartupPolicyFromEnv() error = %v", err)
	}

	if startupPolicy.Mode != RuntimeSchemaModeVerify {
		t.Fatalf("mode = %q, want %q", startupPolicy.Mode, RuntimeSchemaModeVerify)
	}

	if startupPolicy.MissingPolicy != MissingMigrationPolicyFail {
		t.Fatalf("missing policy = %q, want %q", startupPolicy.MissingPolicy, MissingMigrationPolicyFail)
	}
}

func TestLoadStartupPolicyFromEnvCompatibilityWarn(t *testing.T) {
	t.Setenv(EnvRuntimeSchemaMode, "compatibility")
	t.Setenv(EnvMissingMigrationPolicy, "warn")

	startupPolicy, err := LoadStartupPolicyFromEnv()
	if err != nil {
		t.Fatalf("LoadStartupPolicyFromEnv() error = %v", err)
	}

	if startupPolicy.Mode != RuntimeSchemaModeCompatibility {
		t.Fatalf("mode = %q, want %q", startupPolicy.Mode, RuntimeSchemaModeCompatibility)
	}

	if startupPolicy.MissingPolicy != MissingMigrationPolicyWarn {
		t.Fatalf("missing policy = %q, want %q", startupPolicy.MissingPolicy, MissingMigrationPolicyWarn)
	}
}

func TestLoadStartupPolicyFromEnvInvalidValues(t *testing.T) {
	t.Run("invalid mode", func(t *testing.T) {
		t.Setenv(EnvRuntimeSchemaMode, "invalid")
		t.Setenv(EnvMissingMigrationPolicy, "")

		_, err := LoadStartupPolicyFromEnv()
		if err == nil {
			t.Fatal("expected invalid mode error")
		}

		if !strings.Contains(err.Error(), EnvRuntimeSchemaMode) {
			t.Fatalf("error %q does not mention %s", err, EnvRuntimeSchemaMode)
		}
	})

	t.Run("invalid missing policy", func(t *testing.T) {
		t.Setenv(EnvRuntimeSchemaMode, "")
		t.Setenv(EnvMissingMigrationPolicy, "invalid")

		_, err := LoadStartupPolicyFromEnv()
		if err == nil {
			t.Fatal("expected invalid missing policy error")
		}

		if !strings.Contains(err.Error(), EnvMissingMigrationPolicy) {
			t.Fatalf("error %q does not mention %s", err, EnvMissingMigrationPolicy)
		}
	})
}

func TestEnforcePendingMigrationPolicy(t *testing.T) {
	plan := Plan{
		Migrations: []PlanEntry{
			{ID: "202604060001", Applied: true},
			{ID: "202604060002", Applied: false},
			{ID: "202604060003", Applied: false},
		},
	}

	t.Run("warn policy", func(t *testing.T) {
		err := enforcePendingMigrationPolicy(StartupPolicy{
			Mode:          RuntimeSchemaModeVerify,
			MissingPolicy: MissingMigrationPolicyWarn,
		}, "art", plan)
		if err != nil {
			t.Fatalf("enforcePendingMigrationPolicy() error = %v", err)
		}
	})

	t.Run("fail policy", func(t *testing.T) {
		err := enforcePendingMigrationPolicy(StartupPolicy{
			Mode:          RuntimeSchemaModeVerify,
			MissingPolicy: MissingMigrationPolicyFail,
		}, "art", plan)
		if err == nil {
			t.Fatal("expected fail policy error")
		}

		if !strings.Contains(err.Error(), "202604060002") {
			t.Fatalf("expected missing migration id in error, got %q", err)
		}
	})
}

func TestApplyCompatibilityEnsureIndexes(t *testing.T) {
	called := false
	err := ApplyCompatibilityEnsureIndexes(t.Context(), StartupPolicy{
		Mode: RuntimeSchemaModeVerify,
	}, func(_ context.Context) error {
		called = true
		return nil
	})
	if err != nil {
		t.Fatalf("ApplyCompatibilityEnsureIndexes() verify mode error = %v", err)
	}

	if called {
		t.Fatal("expected ensure callback to be skipped in verify mode")
	}

	err = ApplyCompatibilityEnsureIndexes(t.Context(), StartupPolicy{
		Mode: RuntimeSchemaModeCompatibility,
	}, func(_ context.Context) error {
		called = true
		return nil
	})
	if err != nil {
		t.Fatalf("ApplyCompatibilityEnsureIndexes() compatibility mode error = %v", err)
	}

	if !called {
		t.Fatal("expected ensure callback in compatibility mode")
	}
}
