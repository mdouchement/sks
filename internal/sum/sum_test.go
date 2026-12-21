package sum_test

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/mdouchement/sks/internal/sum"
)

func TestLoadMissingReturnsEmpty(t *testing.T) {
	s, err := sum.Load(filepath.Join(t.TempDir(), "sks.sum.yml"))
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if len(s) != 0 {
		t.Fatalf("got %d entries, want 0", len(s))
	}
}

func TestSaveRoundTripNormalizesFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sks.sum.yml")
	in := sum.Sum{
		"https://example.com/r": {
			Revision: "abc123",
			Files:    []string{"b.md", "/a.md", "/a.md"},
		},
	}
	if err := in.Save(path); err != nil {
		t.Fatalf("Save: %v", err)
	}

	out, err := sum.Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	want := []string{"/a.md", "/b.md"}
	if !reflect.DeepEqual(out["https://example.com/r"].Files, want) {
		t.Fatalf("got %v, want %v", out["https://example.com/r"].Files, want)
	}
	if out["https://example.com/r"].Revision != "abc123" {
		t.Fatalf("revision not preserved")
	}
}

// A path without a leading "/" is anchored, so a hand-edited sum still loads.
func TestLoadAnchorsRelativePath(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sks.sum.yml")
	body := "r:\n  revision: abc\n  files:\n  - /demo/SKILL.md\n  - demo/ref/rule.md\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}

	s, err := sum.Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	want := []string{"/demo/SKILL.md", "/demo/ref/rule.md"}
	if !reflect.DeepEqual(s["r"].Files, want) {
		t.Fatalf("got %v, want %v", s["r"].Files, want)
	}
}

// The saved file must use "/" separators so it stays portable.
func TestSaveUsesSlashPaths(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sks.sum.yml")
	want := []string{"/demo/SKILL.md"}
	in := sum.Sum{"r": {Files: want}}
	if err := in.Save(path); err != nil {
		t.Fatalf("Save: %v", err)
	}

	out, err := sum.Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if got := out["r"].Files; !reflect.DeepEqual(got, want) {
		t.Fatalf("saved files = %q, want %q", got, want)
	}
}

func TestOwnedFilesUnion(t *testing.T) {
	s := sum.Sum{
		"r1": {Files: []string{"/a", "/b"}},
		"r2": {Files: []string{"/b", "/c"}},
	}
	got := s.OwnedFiles()
	for _, f := range []string{"/a", "/b", "/c"} {
		if !got[f] {
			t.Fatalf("missing owned file %q", f)
		}
	}
	if len(got) != 3 {
		t.Fatalf("got %d owned files, want 3", len(got))
	}
}

func TestLoadRejectsUnknownField(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sks.sum.yml")
	body := "r:\n  revision: abc\n  file: [/a]\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := sum.Load(path); err == nil {
		t.Fatal("expected error for an unknown field")
	}
}

func TestSaveLeavesNoTempFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sks.sum.yml")
	if err := (sum.Sum{}).Save(path); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "sks.sum.yml" {
		t.Fatalf("unexpected files in %s: %v", dir, entries)
	}
}
