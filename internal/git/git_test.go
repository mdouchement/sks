package git_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/mdouchement/sks/internal/git"
)

func makeRepo(t *testing.T) (string, string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	dir := t.TempDir()
	run := func(args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@e",
			"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@e",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v: %s", args, err, out)
		}
	}
	run("init", "-q")
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	run("add", "-A")
	run("commit", "-q", "-m", "init")

	out, err := exec.Command("git", "-C", dir, "rev-parse", "HEAD").Output()
	if err != nil {
		t.Fatal(err)
	}
	url := "file://" + filepath.ToSlash(dir)
	return url, string(out[:len(out)-1])
}

func TestResolveHeadAndCheckout(t *testing.T) {
	url, want := makeRepo(t)

	head, err := git.ResolveHead(context.Background(), url, time.Minute)
	if err != nil {
		t.Fatalf("ResolveHead: %v", err)
	}
	if head != want {
		t.Fatalf("head = %s, want %s", head, want)
	}

	dir, cleanup, err := git.Checkout(context.Background(), url, want, time.Minute)
	if err != nil {
		t.Fatalf("Checkout: %v", err)
	}
	defer cleanup()

	data, err := os.ReadFile(filepath.Join(dir, "SKILL.md"))
	if err != nil {
		t.Fatalf("read checked out file: %v", err)
	}
	if string(data) != "hello" {
		t.Fatalf("content = %q, want hello", data)
	}
}

func TestCheckoutBadRevision(t *testing.T) {
	url, _ := makeRepo(t)

	_, cleanup, err := git.Checkout(context.Background(), url, "0000000000000000000000000000000000000000", time.Minute)
	if err == nil {
		if cleanup != nil {
			cleanup()
		}
		t.Fatal("expected an error for a bad revision")
	}
	if cleanup != nil {
		t.Fatal("cleanup must be nil on error")
	}
}

func TestCheckoutRejectsOptionRevision(t *testing.T) {
	url, _ := makeRepo(t)

	_, cleanup, err := git.Checkout(context.Background(), url, "--upload-pack=/bin/false", time.Minute)
	if err == nil {
		if cleanup != nil {
			cleanup()
		}
		t.Fatal("expected an error for a revision that looks like an option")
	}
	if cleanup != nil {
		t.Fatal("cleanup must be nil on error")
	}
}

func TestRunTimesOut(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "git")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nexec sleep 5\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

	start := time.Now()
	if _, err := git.ResolveHead(context.Background(), "r", 100*time.Millisecond); err == nil {
		t.Fatal("expected a timeout error")
	}
	if time.Since(start) > 3*time.Second {
		t.Fatal("the timeout did not stop git")
	}
}
