package fsutil_test

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/mdouchement/sks/internal/fsutil"
)

func TestCopyPathDirectory(t *testing.T) {
	root := makeTree(t)
	src := filepath.Join(root, "skills", "simple-english")
	dst := filepath.Join(t.TempDir(), "simple-english")

	got, err := fsutil.CopyPath(src, dst)
	if err != nil {
		t.Fatalf("CopyPath: %v", err)
	}
	want := []string{
		filepath.Join("simple-english", "SKILL.md"),
		filepath.Join("simple-english", "references", "rule-catalog.md"),
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if _, err := os.Stat(filepath.Join(dst, "references", "rule-catalog.md")); err != nil {
		t.Fatalf("copied file missing: %v", err)
	}
}

func TestRelPathsMatchesCopyPath(t *testing.T) {
	root := makeTree(t)
	src := filepath.Join(root, "skills", "simple-english")
	dst := filepath.Join(t.TempDir(), "simple-english")

	got, err := fsutil.RelPaths(src, dst)
	if err != nil {
		t.Fatalf("RelPaths: %v", err)
	}
	want := []string{
		filepath.Join("simple-english", "SKILL.md"),
		filepath.Join("simple-english", "references", "rule-catalog.md"),
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if _, err := os.Stat(dst); !os.IsNotExist(err) {
		t.Fatal("RelPaths must not write to disk")
	}
}

func TestCopyPathSingleFile(t *testing.T) {
	root := makeTree(t)
	src := filepath.Join(root, "README.md")
	dst := filepath.Join(t.TempDir(), "README.md")

	got, err := fsutil.CopyPath(src, dst)
	if err != nil {
		t.Fatalf("CopyPath: %v", err)
	}
	want := []string{"README.md"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestCopyPathOverwritesReadOnlyFile(t *testing.T) {
	root := makeTree(t)
	src := filepath.Join(root, "README.md")
	dst := filepath.Join(t.TempDir(), "README.md")
	if err := os.WriteFile(dst, []byte("old"), 0o444); err != nil {
		t.Fatal(err)
	}

	if _, err := fsutil.CopyPath(src, dst); err != nil {
		t.Fatalf("CopyPath: %v", err)
	}
	data, err := os.ReadFile(dst)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "x" {
		t.Fatalf("content = %q, want x", data)
	}
}

func TestCopyPathTypeConflict(t *testing.T) {
	root := makeTree(t)
	src := filepath.Join(root, "README.md")
	dst := filepath.Join(t.TempDir(), "README.md")
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatal(err)
	}

	if _, err := fsutil.CopyPath(src, dst); err == nil {
		t.Fatal("expected an error when the destination is a directory")
	}
}

func TestCopyPathSkipsSymlinks(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "dir"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "dir", "real.md"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("real.md", filepath.Join(root, "dir", "link.md")); err != nil {
		t.Skipf("symlink: %v", err)
	}

	dst := filepath.Join(t.TempDir(), "dir")
	got, err := fsutil.CopyPath(filepath.Join(root, "dir"), dst)
	if err != nil {
		t.Fatalf("CopyPath: %v", err)
	}
	want := []string{filepath.Join("dir", "real.md")}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if _, err := os.Lstat(filepath.Join(dst, "link.md")); !os.IsNotExist(err) {
		t.Fatal("symlink was copied")
	}
}

func TestCopyPathRejectsSymlinkedDestinationComponent(t *testing.T) {
	base := t.TempDir()
	outside := t.TempDir()
	dest := filepath.Join(base, "dest")
	if err := os.MkdirAll(dest, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dest, "linked")); err != nil {
		t.Skipf("symlink: %v", err)
	}

	srcDir := filepath.Join(t.TempDir(), "linked")
	if err := os.MkdirAll(srcDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "real.md"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := fsutil.CopyPath(srcDir, filepath.Join(dest, "linked")); err == nil {
		t.Fatal("expected an error for a symlinked destination")
	}
	if _, err := os.Lstat(filepath.Join(outside, "real.md")); !os.IsNotExist(err) {
		t.Fatal("file was written outside the destination")
	}
}

func TestCopyPathSkipsHidden(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "dir")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "real.md"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".hidden"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}

	dst := filepath.Join(t.TempDir(), "dir")
	got, err := fsutil.CopyPath(dir, dst)
	if err != nil {
		t.Fatalf("CopyPath: %v", err)
	}
	want := []string{filepath.Join("dir", "real.md")}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for _, rel := range []string{".hidden", ".git"} {
		if _, err := os.Lstat(filepath.Join(dst, rel)); !os.IsNotExist(err) {
			t.Fatalf("%s was copied", rel)
		}
	}
}
