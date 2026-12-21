package fsutil_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/mdouchement/sks/internal/fsutil"
)

func writeTree(t *testing.T, root string, rels ...string) {
	t.Helper()
	for _, rel := range rels {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func exists(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}

func TestPruneRemovesStaleFilesAndEmptyDirs(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root,
		filepath.Join("keep", "SKILL.md"),
		filepath.Join("stale", "old.md"),
		"manual.txt",
	)

	keep := filepath.Join("keep", "SKILL.md")
	stale := filepath.Join("stale", "old.md")
	removed, err := fsutil.Prune(root, []string{stale}, map[string]bool{keep: true})
	if err != nil {
		t.Fatalf("Prune: %v", err)
	}
	if len(removed) != 1 || removed[0] != stale {
		t.Fatalf("removed = %v, want [%s]", removed, stale)
	}
	if exists(filepath.Join(root, "stale")) {
		t.Fatal("empty stale directory was not removed")
	}
	if !exists(filepath.Join(root, "keep", "SKILL.md")) {
		t.Fatal("kept file was removed")
	}
	if !exists(filepath.Join(root, "manual.txt")) {
		t.Fatal("manual file was removed")
	}
	if !exists(root) {
		t.Fatal("prune removed the destination root")
	}
}

func TestPruneKeepsFilesInKeepSet(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root, "a.md")
	rel := "a.md"
	removed, err := fsutil.Prune(root, []string{rel}, map[string]bool{rel: true})
	if err != nil {
		t.Fatalf("Prune: %v", err)
	}
	if len(removed) != 0 {
		t.Fatalf("removed = %v, want none", removed)
	}
	if !exists(filepath.Join(root, rel)) {
		t.Fatal("file in keep set was removed")
	}
}

func TestPruneRemovesNestedEmptyDirs(t *testing.T) {
	root := t.TempDir()
	writeTree(t, root,
		filepath.Join("a", "b", "f.md"),
		filepath.Join("a", "c", "g.md"),
		"manual.txt",
	)
	removed, err := fsutil.Prune(root, []string{
		filepath.Join("a", "b", "f.md"),
		filepath.Join("a", "c", "g.md"),
	}, nil)
	if err != nil {
		t.Fatalf("Prune: %v", err)
	}
	if len(removed) != 2 {
		t.Fatalf("removed = %v, want 2 files", removed)
	}
	for _, rel := range []string{"a", filepath.Join("a", "b"), filepath.Join("a", "c")} {
		if exists(filepath.Join(root, rel)) {
			t.Fatalf("emptied directory %q was not removed", rel)
		}
	}
	if !exists(filepath.Join(root, "manual.txt")) {
		t.Fatal("manual file was removed")
	}
}

func TestPruneKeepsUnrelatedEmptyDirs(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "empty", "nested"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeTree(t, root, filepath.Join("kept", "file.md"))

	removed, err := fsutil.Prune(root, nil, nil)
	if err != nil {
		t.Fatalf("Prune: %v", err)
	}
	if len(removed) != 0 {
		t.Fatalf("removed = %v, want none", removed)
	}
	for _, rel := range []string{"empty", filepath.Join("empty", "nested"), "kept"} {
		if !exists(filepath.Join(root, rel)) {
			t.Fatalf("unrelated directory %q was removed", rel)
		}
	}
	if !exists(filepath.Join(root, "kept", "file.md")) {
		t.Fatal("kept file was removed")
	}
}

// A sibling whose name shares a prefix with the root must never be treated as
// inside it.
func TestPruneDoesNotPruneSiblingOfRoot(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "out")
	sibling := filepath.Join(base, "out2")
	for _, dir := range []string{root, sibling} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeTree(t, sibling, "victim.md")
	traversal := filepath.Join("..", filepath.Base(sibling), "victim.md")
	if _, err := fsutil.Prune(root, []string{traversal}, nil); err == nil {
		t.Fatal("expected an error for a path outside the destination")
	}
	if !exists(filepath.Join(sibling, "victim.md")) {
		t.Fatal("a sibling of the destination was pruned")
	}
}

// A destination given with a trailing separator must behave like the bare path.
func TestPruneAcceptsRootWithTrailingSeparator(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "out")
	writeTree(t, root, filepath.Join("stale", "old.md"))

	rel := filepath.Join("stale", "old.md")
	removed, err := fsutil.Prune(root+string(filepath.Separator), []string{rel}, nil)
	if err != nil {
		t.Fatalf("Prune: %v", err)
	}
	if len(removed) != 1 {
		t.Fatalf("removed = %v, want 1 file", removed)
	}
	if exists(filepath.Join(root, "stale")) {
		t.Fatal("emptied directory was not removed")
	}
}

func TestPruneMissingRoot(t *testing.T) {
	root := filepath.Join(t.TempDir(), "missing")
	removed, err := fsutil.Prune(root, []string{"a.md"}, nil)
	if err != nil {
		t.Fatalf("Prune: %v", err)
	}
	if len(removed) != 0 {
		t.Fatalf("removed = %v, want none", removed)
	}
}

func TestPruneRejectsTraversal(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "dest")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(base, "outside.txt")
	writeTree(t, base, "outside.txt")
	traversal := filepath.Join("..", filepath.Base(outside))

	if _, err := fsutil.Prune(root, []string{traversal}, nil); err == nil {
		t.Fatal("expected an error for a path outside the destination")
	}
	if !exists(outside) {
		t.Fatal("file outside the destination was removed")
	}
	if _, err := fsutil.Prune(root, []string{"."}, nil); err == nil {
		t.Fatal("expected an error for the destination root itself")
	}
	if !exists(root) {
		t.Fatal("prune removed the destination root")
	}
}

func TestPruneRejectsSymlinkEscape(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "dest")
	outside := filepath.Join(base, "outside")
	for _, dir := range []string{root, outside} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	writeTree(t, outside, "victim.txt")
	if err := os.Symlink(outside, filepath.Join(root, "link")); err != nil {
		t.Skipf("symlink: %v", err)
	}

	if _, err := fsutil.Prune(root, []string{filepath.Join("link", "victim.txt")}, nil); err == nil {
		t.Fatal("expected an error for a path through a symlink")
	}
	if !exists(filepath.Join(outside, "victim.txt")) {
		t.Fatal("file outside the destination was removed")
	}
}
