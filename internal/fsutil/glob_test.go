package fsutil_test

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/mdouchement/sks/internal/fsutil"
)

func makeTree(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	files := []string{
		"README.md",
		filepath.Join("skills", "simple-english", "SKILL.md"),
		filepath.Join("skills", "simple-english", "references", "rule-catalog.md"),
		filepath.Join("skills", "other", "SKILL.md"),
	}
	for _, f := range files {
		p := filepath.Join(root, f)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestMatchTreeDirectoryGlob(t *testing.T) {
	got, err := fsutil.MatchTree(makeTree(t), []string{"/skills/*"})
	if err != nil {
		t.Fatalf("MatchTree: %v", err)
	}
	want := []string{filepath.Join("skills", "other"), filepath.Join("skills", "simple-english")}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestMatchTreeDoublestar(t *testing.T) {
	got, err := fsutil.MatchTree(makeTree(t), []string{"**/*.md"})
	if err != nil {
		t.Fatalf("MatchTree: %v", err)
	}
	want := []string{
		filepath.Join("README.md"),
		filepath.Join("skills", "other", "SKILL.md"),
		filepath.Join("skills", "simple-english", "SKILL.md"),
		filepath.Join("skills", "simple-english", "references", "rule-catalog.md"),
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestMatchTreeDropsDescendantsOfMatchedDir(t *testing.T) {
	got, err := fsutil.MatchTree(makeTree(t), []string{"skills/simple-english/**"})
	if err != nil {
		t.Fatalf("MatchTree: %v", err)
	}
	want := []string{
		filepath.Join("skills", "simple-english", "SKILL.md"),
		filepath.Join("skills", "simple-english", "references"),
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestMatchTreeRejectsBadPattern(t *testing.T) {
	if _, err := fsutil.MatchTree(makeTree(t), []string{"["}); err == nil {
		t.Fatal("expected error for malformed pattern")
	}
}

func TestMatchTreeSkipsHidden(t *testing.T) {
	root := makeTree(t)
	if err := os.WriteFile(filepath.Join(root, ".hidden"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := fsutil.MatchTree(root, []string{"*"})
	if err != nil {
		t.Fatalf("MatchTree: %v", err)
	}
	want := []string{"README.md", "skills"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}

	// A literal pattern must not bypass the hidden-entry rule.
	got, err = fsutil.MatchTree(root, []string{".hidden"})
	if err != nil {
		t.Fatalf("MatchTree: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("got %v, want no hidden match", got)
	}
}

func TestMatchTreeSkipsGitDir(t *testing.T) {
	root := makeTree(t)
	if err := os.MkdirAll(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".git", "config"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := fsutil.MatchTree(root, []string{".git/**"})
	if err != nil {
		t.Fatalf("MatchTree: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("got %v, want no matches", got)
	}
}

func TestMatchTreeSkipsSymlinks(t *testing.T) {
	root := makeTree(t)
	link := filepath.Join(root, "link.md")
	if err := os.Symlink(filepath.Join(root, "README.md"), link); err != nil {
		t.Skipf("symlink: %v", err)
	}
	got, err := fsutil.MatchTree(root, []string{"*.md"})
	if err != nil {
		t.Fatalf("MatchTree: %v", err)
	}
	want := []string{"README.md"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestMatchTreeDoesNotFollowSymlinkedDir(t *testing.T) {
	root := makeTree(t)
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "secret.md"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, "link")); err != nil {
		t.Skipf("symlink: %v", err)
	}
	got, err := fsutil.MatchTree(root, []string{"link/**"})
	if err != nil {
		t.Fatalf("MatchTree: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("got %v, want no matches through a symlink", got)
	}
}

func TestMatchTreeNeverReturnsRoot(t *testing.T) {
	got, err := fsutil.MatchTree(makeTree(t), []string{"**"})
	if err != nil {
		t.Fatalf("MatchTree: %v", err)
	}
	if len(got) == 0 {
		t.Fatal("expected matches for **")
	}
	for _, m := range got {
		if m == "." || m == "" {
			t.Fatalf("MatchTree returned the root: %q", m)
		}
	}
}
