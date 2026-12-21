package fsutil

import (
	"os"
	"path/filepath"
	"sort"
)

// Prune deletes destination-relative files that are not in keep, then removes
// the directories those deletions emptied, deepest first. It never removes root
// or a directory that was already empty before the run.
func Prune(root string, files []string, keep map[string]bool) ([]string, error) {
	var removed []string
	emptied := map[string]bool{}

	for _, f := range files {
		if keep[f] {
			continue
		}

		p, err := joinUnder(root, f)
		if err != nil {
			return removed, err
		}

		if err := os.Remove(p); err != nil {
			if os.IsNotExist(err) {
				continue
			}

			return removed, err
		}

		removed = append(removed, f)
		// Walk up the relative path so containment is a property of the path,
		// not of a string prefix: "out2" never counts as inside "out".
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return removed, err
		}

		for d := filepath.Dir(rel); d != "." && d != sep; d = filepath.Dir(d) {
			emptied[filepath.Join(root, d)] = true
		}
	}

	dirs := make([]string, 0, len(emptied))
	for d := range emptied {
		dirs = append(dirs, d)
	}

	// Deepest first: a child path is always longer than its parent.
	sort.Slice(dirs, func(i, j int) bool {
		if len(dirs[i]) != len(dirs[j]) {
			return len(dirs[i]) > len(dirs[j])
		}

		return dirs[i] > dirs[j]
	})

	for _, d := range dirs {
		// A directory that still holds a kept or manual file stays, and its
		// ancestors stay with it.
		entries, err := os.ReadDir(d)
		if err != nil || len(entries) != 0 {
			continue
		}

		os.Remove(d)
	}

	sort.Strings(removed)
	return removed, nil
}
