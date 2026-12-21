package sync

import (
	"path/filepath"
	"testing"
)

func TestLockSumExcludesSecondRun(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sks.sum.yml")
	unlock, err := lockSum(path)
	if err != nil {
		t.Fatalf("lockSum: %v", err)
	}
	defer unlock()

	if _, err := lockSum(path); err == nil {
		t.Fatal("expected the second lock to fail")
	}
}

// The lock must be released once the first caller unlocks, so a later run can
// proceed.
func TestLockSumReleasesAfterUnlock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sks.sum.yml")
	unlock, err := lockSum(path)
	if err != nil {
		t.Fatalf("lockSum: %v", err)
	}
	unlock()

	unlock, err = lockSum(path)
	if err != nil {
		t.Fatalf("lockSum after unlock: %v", err)
	}
	unlock()
}
