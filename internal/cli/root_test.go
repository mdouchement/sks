package cli_test

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/mdouchement/sks/internal/cli"
	"github.com/mdouchement/sks/internal/sync"
)

func TestRootHasSyncAndUpdate(t *testing.T) {
	cmd := cli.New()
	for _, name := range []string{"sync", "update"} {
		found := false
		for _, c := range cmd.Commands() {
			if c.Name() == name {
				found = true
			}
		}
		if !found {
			t.Fatalf("missing subcommand %q", name)
		}
	}
	for _, name := range []string{"config", "dry-run", "verbose", "timeout"} {
		if cmd.PersistentFlags().Lookup(name) == nil {
			t.Fatalf("missing persistent flag %q", name)
		}
	}
}

func TestCommandsRejectArgs(t *testing.T) {
	cmd := cli.New()
	for _, c := range cmd.Commands() {
		if c.Args == nil {
			t.Fatalf("%s has no Args validator", c.Name())
		}
		if err := c.Args(c, []string{"extra"}); err == nil {
			t.Fatalf("%s accepted a positional argument", c.Name())
		}
	}
}

func TestSumHasNoFlagAndFollowsConfig(t *testing.T) {
	cmd := cli.New()
	if cmd.PersistentFlags().Lookup("sum") != nil {
		t.Fatal("the sum path must not be overridable")
	}
	if got, want := sync.SumPath("conf/sub/sks.yml"), filepath.Join("conf", "sub", "sks.sum.yml"); got != want {
		t.Fatalf("SumPath = %q, want %q", got, want)
	}
}

func TestSyncWritesErrorsToStderr(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "sks.yml")
	body := "destinations:\n- relative/out\nskills:\n- repo: r\n  files:\n  - a\n"
	if err := os.WriteFile(cfgPath, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	var stderr bytes.Buffer
	cmd := cli.New()
	cmd.SetArgs([]string{"sync", "--config", cfgPath})
	cmd.SetOut(io.Discard)
	cmd.SetErr(&stderr)

	if err := cmd.Execute(); err == nil {
		t.Fatal("expected an error for a relative destination")
	}
	if stderr.Len() != 0 {
		t.Fatalf("cobra wrote the error itself: %q", stderr.String())
	}
}
