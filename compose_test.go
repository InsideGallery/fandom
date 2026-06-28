package fandom_test

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

type composeConfig struct {
	Services map[string]composeService `yaml:"services"`
}

type composeService struct {
	Command   any                         `yaml:"command"`
	DependsOn map[string]composeDependsOn `yaml:"depends_on"`
}

type composeDependsOn struct {
	Condition string `yaml:"condition"`
}

func TestComposeAvoidsPodmanOneShotDependencyGraph(t *testing.T) {
	config := readComposeConfig(t)

	for _, serviceName := range []string{"minio-init", "migrate", "import", "wiki"} {
		service := config.Services[serviceName]
		if len(service.DependsOn) != 0 {
			t.Fatalf("%s depends_on = %#v, want no compose dependencies", serviceName, service.DependsOn)
		}
	}
}

func TestComposeMinioInitRetriesBucketSetup(t *testing.T) {
	config := readComposeConfig(t)

	minioInit := config.Services["minio-init"]
	command := composeCommandText(t, minioInit.Command)

	for _, want := range []string{
		"set -eu",
		"attempts=30",
		"until",
		"mc mb --ignore-existing",
		"mc anonymous set download",
		"MinIO bucket setup failed after retries",
	} {
		if !strings.Contains(command, want) {
			t.Fatalf("minio-init command is missing %q:\n%s", want, command)
		}
	}
}

func TestPodmanUpRunsOneShotServicesInPhases(t *testing.T) {
	raw, err := os.ReadFile("Makefile")
	if err != nil {
		t.Fatalf("read Makefile: %v", err)
	}

	makefile := string(raw)
	for _, want := range []string{
		"$(PODMAN_COMPOSE) -f $(COMPOSE_FILE) build wiki",
		"$(PODMAN_COMPOSE) -f $(COMPOSE_FILE) up -d mongo minio",
		"$(PODMAN_COMPOSE) -f $(COMPOSE_FILE) run --rm minio-init",
		"$(PODMAN_COMPOSE) -f $(COMPOSE_FILE) run --rm migrate",
		"$(PODMAN_COMPOSE) -f $(COMPOSE_FILE) run --rm import",
		"$(PODMAN_COMPOSE) -f $(COMPOSE_FILE) up -d wiki",
	} {
		if !strings.Contains(makefile, want) {
			t.Fatalf("Makefile podman-up is missing %q", want)
		}
	}
}

func readComposeConfig(t *testing.T) composeConfig {
	t.Helper()

	raw, err := os.ReadFile("compose.yaml")
	if err != nil {
		t.Fatalf("read compose.yaml: %v", err)
	}

	var config composeConfig
	if err := yaml.Unmarshal(raw, &config); err != nil {
		t.Fatalf("parse compose.yaml: %v", err)
	}

	return config
}

func composeCommandText(t *testing.T, command any) string {
	t.Helper()

	switch value := command.(type) {
	case string:
		return value
	case []any:
		parts := make([]string, 0, len(value))
		for _, part := range value {
			parts = append(parts, fmt.Sprint(part))
		}

		return strings.Join(parts, "\n")
	default:
		t.Fatalf("unsupported compose command type %T", command)
	}

	return ""
}
