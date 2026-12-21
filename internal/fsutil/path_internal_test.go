package fsutil

import (
	"path/filepath"
	"testing"
)

func TestRelUnderRootRejectsEscapes(t *testing.T) {
	root := filepath.Join(t.TempDir(), "out")
	cases := []struct {
		name string
		p    string
	}{
		{"parent", filepath.Join(root, "..", "other")},
		{"root", root},
		{"two levels up", filepath.Join(root, "..", "..")},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if _, err := relUnderRoot(root, c.p); err == nil {
				t.Fatalf("expected an error for %s", c.p)
			}
		})
	}
}

func TestRelUnderRootAcceptsChildren(t *testing.T) {
	root := filepath.Join(t.TempDir(), "out")
	want := filepath.Join("a", "b.md")
	got, err := relUnderRoot(root, filepath.Join(root, want))
	if err != nil {
		t.Fatalf("relUnderRoot: %v", err)
	}
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestJoinUnderRejectsEmptyAndEscape(t *testing.T) {
	root := filepath.Join(t.TempDir(), "out")
	if _, err := joinUnder(root, ""); err == nil {
		t.Fatal("expected an error for an empty path")
	}
	if _, err := joinUnder(root, filepath.Join("..", "etc")); err == nil {
		t.Fatal("expected an error for a path escaping the root")
	}
}

// A relative path below the root is joined onto it.
func TestJoinUnderAcceptsRelativePath(t *testing.T) {
	root := filepath.Join(t.TempDir(), "out")
	got, err := joinUnder(root, "a.md")
	if err != nil {
		t.Fatalf("joinUnder: %v", err)
	}
	if want := filepath.Join(root, "a.md"); got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}
