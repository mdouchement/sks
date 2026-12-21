package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/mdouchement/sks/internal/config"
)

func writeConfig(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "sks.yml")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadAndExpandDestinations(t *testing.T) {
	path := writeConfig(t, `
destinations:
- $SKS_TEST_DEST
skills:
- repo: https://example.com/r
  files:
  - /skills/*
`)
	t.Setenv("SKS_TEST_DEST", filepath.Join(t.TempDir(), "out"))

	cfg, err := config.Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	dests, err := cfg.ExpandedDestinations()
	if err != nil {
		t.Fatalf("ExpandedDestinations: %v", err)
	}
	if len(dests) != 1 {
		t.Fatalf("got %d destinations, want 1", len(dests))
	}
	if !filepath.IsAbs(dests[0]) {
		t.Fatalf("destination %q is not absolute", dests[0])
	}
}

func TestLoadRejectsEmptyDestinations(t *testing.T) {
	path := writeConfig(t, "skills:\n- repo: r\n  files: [a]\n")
	if _, err := config.Load(path); err == nil {
		t.Fatal("expected error for missing destinations")
	}
}

func TestMergedSkillsMergesSameRepo(t *testing.T) {
	path := writeConfig(t, `
destinations: [/tmp/out]
skills:
- repo: https://example.com/r
  files: [a]
- repo: https://example.com/r
  files: [b]
`)
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	got := cfg.MergedSkills()
	if len(got) != 1 {
		t.Fatalf("got %d skills, want 1", len(got))
	}
	if len(got[0].Files) != 2 {
		t.Fatalf("got files %v, want [a b]", got[0].Files)
	}
}

func TestLoadRejectsUnknownField(t *testing.T) {
	path := writeConfig(t, "destinations: [/tmp/out]\nskill:\n- repo: r\n  files: [a]\n")
	if _, err := config.Load(path); err == nil {
		t.Fatal("expected error for an unknown field")
	}
}

func TestExpandedDestinationsRejectsEmpty(t *testing.T) {
	cfg := config.Config{Destinations: []string{"  "}}
	if _, err := cfg.ExpandedDestinations(); err == nil {
		t.Fatal("expected error for an empty destination")
	}
}

func TestExpandedDestinationsRejectsRelative(t *testing.T) {
	cfg := config.Config{Destinations: []string{"relative/out"}}
	if _, err := cfg.ExpandedDestinations(); err == nil {
		t.Fatal("expected error for a relative destination")
	}
}

func TestExpandedDestinationsRejectsUndefinedVar(t *testing.T) {
	const name = "SKS_TEST_UNDEFINED"
	old, had := os.LookupEnv(name)
	if err := os.Unsetenv(name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if had {
			os.Setenv(name, old)
		}
	})

	cfg := config.Config{Destinations: []string{"$" + name + "/out"}}
	if _, err := cfg.ExpandedDestinations(); err == nil {
		t.Fatal("expected error for an undefined variable")
	}
}
