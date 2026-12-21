package sync_test

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/mdouchement/sks/internal/sum"
	"github.com/mdouchement/sks/internal/sync"
)

type repo struct {
	dir string
	url string
}

func newRepo(t *testing.T) *repo {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	dir := t.TempDir()
	git(t, dir, "init", "-q")
	return &repo{dir: dir, url: "file://" + filepath.ToSlash(dir)}
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@e",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@e",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func writeFile(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func commit(t *testing.T, r *repo, msg string) string {
	t.Helper()
	git(t, r.dir, "add", "-A")
	git(t, r.dir, "commit", "-q", "-m", msg)
	return git(t, r.dir, "rev-parse", "HEAD")
}

func setup(t *testing.T) (cfgPath, sumPath, dest string, r *repo) {
	t.Helper()
	dir := t.TempDir()
	cfgPath = filepath.Join(dir, "sks.yml")
	sumPath = sync.SumPath(cfgPath)
	dest = filepath.Join(dir, "out")
	r = newRepo(t)
	writeFile(t, r.dir, "skills/demo/SKILL.md", "v1")
	writeFile(t, r.dir, "skills/demo/ref/rule.md", "r1")
	commit(t, r, "init")
	writeConfig(t, cfgPath, r.url, dest)
	return
}

func writeConfig(t *testing.T, path, repoURL, dest string) {
	t.Helper()
	writeConfigWithPattern(t, path, repoURL, dest, "/skills/*")
}

func writeConfigWithPattern(t *testing.T, path, repoURL, dest, pattern string) {
	t.Helper()
	body := "destinations:\n- " + dest + "\nskills:\n- repo: " + repoURL +
		"\n  files:\n  - " + fmt.Sprintf("%q", pattern) + "\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func run(t *testing.T, cfgPath string, update bool) {
	t.Helper()
	err := sync.Run(context.Background(), sync.Options{
		ConfigPath: cfgPath,
		Update:     update,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
}

func TestSyncUpdateAndPrune(t *testing.T) {
	cfgPath, sumPath, dest, r := setup(t)

	// First sync resolves HEAD and records the revision.
	run(t, cfgPath, false)
	if _, err := os.Stat(filepath.Join(dest, "demo", "SKILL.md")); err != nil {
		t.Fatalf("first sync did not copy SKILL.md: %v", err)
	}
	s1, err := sum.Load(sumPath)
	if err != nil {
		t.Fatal(err)
	}
	rev1 := s1[r.url].Revision
	if rev1 == "" {
		t.Fatal("sum has no revision")
	}
	wantFiles := []string{"/demo/SKILL.md", "/demo/ref/rule.md"}
	if !reflect.DeepEqual(s1[r.url].Files, wantFiles) {
		t.Fatalf("sum files = %v, want %v (destination-relative, leading /)", s1[r.url].Files, wantFiles)
	}

	// A manual file must survive everything.
	writeFile(t, dest, "manual.txt", "keep me")

	// Sync again stays pinned and does not delete manual files.
	run(t, cfgPath, false)
	if _, err := os.Stat(filepath.Join(dest, "manual.txt")); err != nil {
		t.Fatal("manual file was removed by sync")
	}

	// Upstream changes: edit, delete a file, add a file.
	writeFile(t, r.dir, "skills/demo/SKILL.md", "v2")
	if err := os.Remove(filepath.Join(r.dir, "skills", "demo", "ref", "rule.md")); err != nil {
		t.Fatal(err)
	}
	writeFile(t, r.dir, "skills/demo/new.md", "new")
	rev2 := commit(t, r, "v2")

	// update bumps the revision and prunes the removed file.
	run(t, cfgPath, true)
	s2, err := sum.Load(sumPath)
	if err != nil {
		t.Fatal(err)
	}
	if s2[r.url].Revision != rev2 {
		t.Fatalf("revision = %s, want %s", s2[r.url].Revision, rev2)
	}
	if _, err := os.Stat(filepath.Join(dest, "demo", "new.md")); err != nil {
		t.Fatal("new file was not copied")
	}
	if _, err := os.Stat(filepath.Join(dest, "demo", "ref", "rule.md")); !os.IsNotExist(err) {
		t.Fatal("removed file was not pruned")
	}
	if _, err := os.Stat(filepath.Join(dest, "demo", "ref")); !os.IsNotExist(err) {
		t.Fatal("empty ref directory was not removed")
	}
	if _, err := os.Stat(filepath.Join(dest, "manual.txt")); err != nil {
		t.Fatal("manual file was removed by update")
	}
}

func TestSyncPrunesRepoRemovedFromConfig(t *testing.T) {
	cfgPath, sumPath, dest, _ := setup(t)
	run(t, cfgPath, false)

	// Remove the repo from the config.
	body := "destinations:\n- " + dest + "\nskills: []\n"
	if err := os.WriteFile(cfgPath, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	writeFile(t, dest, "manual.txt", "keep me")

	run(t, cfgPath, false)
	if _, err := os.Stat(filepath.Join(dest, "demo")); !os.IsNotExist(err) {
		t.Fatal("files of removed repo were not pruned")
	}
	if _, err := os.Stat(filepath.Join(dest, "manual.txt")); err != nil {
		t.Fatal("manual file was removed")
	}
	s, err := sum.Load(sumPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(s) != 0 {
		t.Fatalf("sum still has %d entries", len(s))
	}
}

func TestSyncKeepsOldEntryWhenRepoUnavailable(t *testing.T) {
	cfgPath, sumPath, dest, r := setup(t)
	run(t, cfgPath, false)

	// Make the repository unreachable; the pinned revision can no longer be checked out.
	if err := os.RemoveAll(r.dir); err != nil {
		t.Fatal(err)
	}
	err := sync.Run(context.Background(), sync.Options{ConfigPath: cfgPath})
	if err == nil {
		t.Fatal("expected an error for an unavailable repo")
	}
	if _, statErr := os.Stat(filepath.Join(dest, "demo", "SKILL.md")); statErr != nil {
		t.Fatal("owned files were pruned after a repo failure")
	}
	s, loadErr := sum.Load(sumPath)
	if loadErr != nil {
		t.Fatal(loadErr)
	}
	if s[r.url].Revision == "" {
		t.Fatal("old sum entry was lost after a repo failure")
	}
}

func TestSyncWritesEveryDestination(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "sks.yml")
	destA := filepath.Join(dir, "a")
	destB := filepath.Join(dir, "b")

	r := newRepo(t)
	writeFile(t, r.dir, "skills/demo/SKILL.md", "v1")
	commit(t, r, "init")

	body := "destinations:\n- " + destA + "\n- " + destB +
		"\nskills:\n- repo: " + r.url + "\n  files:\n  - /skills/*\n"
	if err := os.WriteFile(cfgPath, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	run(t, cfgPath, false)

	for _, dest := range []string{destA, destB} {
		if _, err := os.Stat(filepath.Join(dest, "demo", "SKILL.md")); err != nil {
			t.Fatalf("destination %s missing SKILL.md: %v", dest, err)
		}
	}
}

func TestSyncKeepsOldEntryWhenNothingMatches(t *testing.T) {
	cfgPath, sumPath, dest, r := setup(t)
	run(t, cfgPath, false)

	writeConfigWithPattern(t, cfgPath, r.url, dest, "/missing/*")
	err := sync.Run(context.Background(), sync.Options{ConfigPath: cfgPath})
	if err == nil {
		t.Fatal("expected an error for a zero-match result")
	}
	if _, statErr := os.Stat(filepath.Join(dest, "demo", "SKILL.md")); statErr != nil {
		t.Fatal("owned files were pruned after a zero-match result")
	}
	s, loadErr := sum.Load(sumPath)
	if loadErr != nil {
		t.Fatal(loadErr)
	}
	if s[r.url].Revision == "" {
		t.Fatal("old sum entry is lost after a zero-match result")
	}
}

func TestSyncRejectsBasenameCollisions(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "sks.yml")
	dest := filepath.Join(dir, "out")

	r := newRepo(t)
	writeFile(t, r.dir, "a/dup.md", "a")
	writeFile(t, r.dir, "b/dup.md", "b")
	commit(t, r, "init")
	writeConfigWithPattern(t, cfgPath, r.url, dest, "**/dup.md")

	err := sync.Run(context.Background(), sync.Options{ConfigPath: cfgPath})
	if err == nil {
		t.Fatal("expected a basename collision error")
	}
	if _, statErr := os.Stat(filepath.Join(dest, "dup.md")); !os.IsNotExist(statErr) {
		t.Fatal("a colliding file was copied")
	}
}

func TestSyncRejectsCrossRepoCollisions(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "sks.yml")
	sumPath := sync.SumPath(cfgPath)
	dest := filepath.Join(dir, "out")

	r1 := newRepo(t)
	writeFile(t, r1.dir, "a/dup.md", "a")
	commit(t, r1, "init")
	r2 := newRepo(t)
	writeFile(t, r2.dir, "b/dup.md", "b")
	commit(t, r2, "init")

	// Install r2 first, so it owns /dup.md.
	body := "destinations:\n- " + dest + "\nskills:\n" +
		"- repo: " + r2.url + "\n  files:\n  - b/dup.md\n"
	if err := os.WriteFile(cfgPath, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	run(t, cfgPath, false)

	// r1 is added before r2; it must fail without overwriting r2's file.
	body = "destinations:\n- " + dest + "\nskills:\n" +
		"- repo: " + r1.url + "\n  files:\n  - a/dup.md\n" +
		"- repo: " + r2.url + "\n  files:\n  - b/dup.md\n"
	if err := os.WriteFile(cfgPath, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := sync.Run(context.Background(), sync.Options{ConfigPath: cfgPath}); err == nil {
		t.Fatal("expected a cross-repo basename collision error")
	}
	data, readErr := os.ReadFile(filepath.Join(dest, "dup.md"))
	if readErr != nil {
		t.Fatalf("owner file was removed: %v", readErr)
	}
	if string(data) != "b" {
		t.Fatalf("owner file = %q, want b", data)
	}
	s, loadErr := sum.Load(sumPath)
	if loadErr != nil {
		t.Fatal(loadErr)
	}
	if _, ok := s[r1.url]; ok {
		t.Fatal("the colliding repo was recorded in the sum")
	}
	if s[r2.url].Revision == "" {
		t.Fatal("the owner entry was lost")
	}
}

func TestSyncStaysPinnedWhenUpstreamMoves(t *testing.T) {
	cfgPath, _, dest, r := setup(t)
	run(t, cfgPath, false)

	writeFile(t, r.dir, "skills/demo/SKILL.md", "v2")
	commit(t, r, "v2")

	run(t, cfgPath, false)
	data, err := os.ReadFile(filepath.Join(dest, "demo", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "v1" {
		t.Fatalf("content = %q, want v1", data)
	}
}

func TestUpdateKeepsOldEntryWhenResolveFails(t *testing.T) {
	cfgPath, sumPath, dest, r := setup(t)
	run(t, cfgPath, false)

	if err := os.RemoveAll(r.dir); err != nil {
		t.Fatal(err)
	}
	err := sync.Run(context.Background(), sync.Options{ConfigPath: cfgPath, Update: true})
	if err == nil {
		t.Fatal("expected an error when HEAD cannot be resolved")
	}
	if _, statErr := os.Stat(filepath.Join(dest, "demo", "SKILL.md")); statErr != nil {
		t.Fatal("owned files were pruned after a resolve failure")
	}
	s, loadErr := sum.Load(sumPath)
	if loadErr != nil {
		t.Fatal(loadErr)
	}
	if s[r.url].Revision == "" {
		t.Fatal("old sum entry was lost after a resolve failure")
	}
}

func TestSyncDoesNotCopyGitDir(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "sks.yml")
	dest := filepath.Join(dir, "out")

	r := newRepo(t)
	writeFile(t, r.dir, "README.md", "x")
	commit(t, r, "init")
	writeConfigWithPattern(t, cfgPath, r.url, dest, "*")

	run(t, cfgPath, false)
	if _, err := os.Stat(filepath.Join(dest, ".git")); !os.IsNotExist(err) {
		t.Fatal(".git was copied")
	}
	if _, err := os.Stat(filepath.Join(dest, "README.md")); err != nil {
		t.Fatal("README.md was not copied")
	}
}

func TestSyncDryRunWritesNothing(t *testing.T) {
	cfgPath, sumPath, dest, _ := setup(t)

	err := sync.Run(context.Background(), sync.Options{
		ConfigPath: cfgPath,
		DryRun:     true,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if _, err := os.Stat(dest); !os.IsNotExist(err) {
		t.Fatal("dry-run created the destination")
	}
	if _, err := os.Stat(sumPath); !os.IsNotExist(err) {
		t.Fatal("dry-run wrote the sum")
	}
}

func TestSyncFailsOnCorruptSum(t *testing.T) {
	cfgPath, sumPath, _, _ := setup(t)
	if err := os.WriteFile(sumPath, []byte("r: [unclosed\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	err := sync.Run(context.Background(), sync.Options{ConfigPath: cfgPath})
	if err == nil {
		t.Fatal("expected an error for a corrupt sum")
	}
}

func TestSyncValidatesBeforeLocking(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "sks.yml")
	sumPath := sync.SumPath(cfgPath)

	body := "destinations:\n- relative/out\nskills:\n- repo: r\n  files:\n  - a\n"
	if err := os.WriteFile(cfgPath, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := sync.Run(context.Background(), sync.Options{ConfigPath: cfgPath}); err == nil {
		t.Fatal("expected an error for a relative destination")
	}
	if _, err := os.Stat(sumPath + ".lock"); !os.IsNotExist(err) {
		t.Fatal("the lock file was created before the destination was validated")
	}
}
