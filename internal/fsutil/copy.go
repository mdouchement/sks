package fsutil

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// entry is one source item to copy. rel is empty for src itself.
type entry struct {
	src  string
	rel  string
	dir  bool
	mode os.FileMode
}

// CopyPath copies src (a file or directory) to dst. It returns the written
// paths relative to dst's parent, without a leading separator. Hidden entries,
// ".git", and symlinks are skipped.
func CopyPath(src, dst string) ([]string, error) {
	entries, err := list(src)
	if err != nil {
		return nil, err
	}
	// Every write stays below this root. A symlinked component in between
	// would redirect it outside the destination, which prune also refuses.
	// The check runs before any write so an escape leaves no partial copy.
	root := filepath.Dir(dst)
	for _, e := range entries {
		if err := checkNoSymlink(root, filepath.Join(dst, e.rel)); err != nil {
			return nil, err
		}
	}

	if err := writeEntries(dst, entries); err != nil {
		return nil, err
	}

	return written(dst, entries), nil
}

// RelPaths returns the paths CopyPath would write, without touching disk.
func RelPaths(src, dst string) ([]string, error) {
	entries, err := list(src)
	if err != nil {
		return nil, err
	}

	return written(dst, entries), nil
}

// list walks src and returns what copying it would produce, in walk order so a
// directory always comes before its contents.
func list(src string) ([]entry, error) {
	info, err := os.Lstat(src)
	if err != nil {
		return nil, err
	}

	if info.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("symlink %s is not supported", src)
	}

	if strings.HasPrefix(filepath.Base(src), ".") {
		return nil, fmt.Errorf("refusing to copy hidden entry %s", src)
	}

	if !info.IsDir() {
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("refusing to copy non-regular file %s", src)
		}

		return []entry{{src: src, mode: info.Mode().Perm()}}, nil
	}

	var entries []entry
	err = filepath.WalkDir(src, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}

		if p != src && strings.HasPrefix(d.Name(), ".") {
			if d.IsDir() {
				return filepath.SkipDir
			}

			return nil
		}

		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}

		// The source root itself is copied to dst, so it has no offset.
		if rel == "." {
			rel = ""
		}

		e := entry{src: p, rel: rel, dir: d.IsDir()}
		if !e.dir {
			fi, err := d.Info()
			if err != nil {
				return err
			}

			// A device, a fifo or a symlink the Type bit did not reveal has no
			// content to copy.
			if !fi.Mode().IsRegular() {
				return nil
			}
			e.mode = fi.Mode().Perm()
		}

		entries = append(entries, e)
		return nil
	})
	if err != nil {
		return nil, err
	}

	return entries, nil
}

func writeEntries(dst string, entries []entry) error {
	for _, e := range entries {
		target := filepath.Join(dst, e.rel)
		if e.dir {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}

			continue
		}

		if err := copyFile(e.src, target, e.mode); err != nil {
			return err
		}
	}

	return nil
}

// written maps entries to the paths they create, relative to dst's parent.
func written(dst string, entries []entry) []string {
	base := filepath.Base(dst)
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.dir {
			continue
		}

		out = append(out, filepath.Join(base, e.rel))
	}

	sort.Strings(out)
	return out
}

func copyFile(src, dst string, perm os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}

	if info, err := os.Lstat(dst); err == nil {
		if !info.Mode().IsRegular() {
			return fmt.Errorf("destination %s is not a regular file", dst)
		}

		// Clearing the write bit first lets the open below succeed on a
		// read-only file, which is also what clears FILE_ATTRIBUTE_READONLY on
		// Windows.
		if err := os.Chmod(dst, 0o644); err != nil {
			return err
		}
	} else if !os.IsNotExist(err) {
		return err
	}

	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}

	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}

	if err := out.Close(); err != nil {
		return err
	}

	return os.Chmod(dst, perm)
}
