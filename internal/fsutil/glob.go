package fsutil

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/bmatcuk/doublestar/v4"
)

// MatchTree returns paths relative to root that match any pattern. Patterns use
// slash separators because they come from the config; results use the host
// separator. A leading "/" anchors the pattern to the repository root. Hidden
// entries, ".git", and symlinks are skipped. When a matched directory also has
// matched descendants, the descendants are dropped because copying the
// directory covers them.
func MatchTree(root string, patterns []string) ([]string, error) {
	fsys := os.DirFS(root)
	set := map[string]bool{}
	for _, p := range patterns {
		p = strings.TrimPrefix(p, "/")
		if !doublestar.ValidatePattern(p) {
			return nil, fmt.Errorf("invalid glob pattern %q", p)
		}

		// `dir/**` also matches `dir` itself with zero segments; the pattern
		// asks for the contents, so that zero-segment match is dropped.
		self, selfDropped := strings.CutSuffix(p, "/**")
		matches, err := doublestar.Glob(fsys, p, doublestar.WithNoHidden(), doublestar.WithNoFollow())
		if err != nil {
			return nil, fmt.Errorf("glob %q: %w", p, err)
		}

		for _, m := range matches {
			// A pattern that matches the root would copy the whole checkout to
			// the destination root.
			if m == "." || m == "" {
				continue
			}
			if selfDropped && m == self {
				continue
			}

			rel := filepath.FromSlash(m)
			if isHiddenPath(rel) {
				continue
			}

			link, err := symlinkComponent(root, rel)
			if err != nil {
				return nil, fmt.Errorf("stat %q: %w", rel, err)
			}
			if link {
				continue
			}

			set[rel] = true
		}
	}

	paths := make([]string, 0, len(set))
	for m := range set {
		paths = append(paths, m)
	}
	sort.Strings(paths)

	kept := make([]string, 0, len(paths))
	for _, m := range paths {
		if hasMatchedAncestor(set, m) {
			continue
		}
		kept = append(kept, m)
	}

	return kept, nil
}

func hasMatchedAncestor(set map[string]bool, p string) bool {
	for dir := filepath.Dir(p); dir != "." && dir != sep; dir = filepath.Dir(dir) {
		if set[dir] {
			return true
		}
	}

	return false
}
