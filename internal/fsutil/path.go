package fsutil

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// sep is the native separator, spelled out once so every loop below reads the
// same.
const sep = string(filepath.Separator)

// relUnderRoot returns p relative to root. It fails when p is not strictly
// below root, so copy and prune can never reach outside the destination.
func relUnderRoot(root, p string) (string, error) {
	rel, err := filepath.Rel(root, p)
	if err != nil {
		return "", err
	}

	if rel == "." {
		return "", fmt.Errorf("refusing the destination root %s", root)
	}

	// IsLocal rejects "..", absolute paths and Windows reserved names.
	if !filepath.IsLocal(rel) {
		return "", fmt.Errorf("path %q escapes %s", p, root)
	}

	return rel, nil
}

// symlinkComponent reports whether any component of the native relative path
// rel, read from root, is a symlink. A component that does not exist yet is not
// one: copy may still create it.
func symlinkComponent(root, rel string) (bool, error) {
	cur := root
	for _, part := range strings.Split(rel, sep) {
		cur = filepath.Join(cur, part)
		info, err := os.Lstat(cur)
		if os.IsNotExist(err) {
			return false, nil
		}

		if err != nil {
			return false, err
		}

		if info.Mode()&os.ModeSymlink != 0 {
			return true, nil
		}
	}

	return false, nil
}

// checkNoSymlink reports an error when p is not below root or crosses a
// symlink. Copy and prune share it so neither can be redirected outside the
// destination.
func checkNoSymlink(root, p string) error {
	rel, err := relUnderRoot(root, p)
	if err != nil {
		return err
	}

	link, err := symlinkComponent(root, rel)
	if err != nil {
		return err
	}

	if link {
		return fmt.Errorf("path %q crosses a symlink", p)
	}

	return nil
}

// joinUnder returns the native path of a native relative path below root.
func joinUnder(root, rel string) (string, error) {
	if rel == "" {
		return "", fmt.Errorf("empty path")
	}

	// filepath.Join would fold an absolute element into a subpath instead of
	// rejecting it, so refuse it before the containment check is reached.
	if filepath.IsAbs(rel) || filepath.VolumeName(rel) != "" {
		return "", fmt.Errorf("path %q is not relative to %s", rel, root)
	}

	p := filepath.Join(root, rel)
	if err := checkNoSymlink(root, p); err != nil {
		return "", err
	}

	return p, nil
}

// isHiddenPath reports whether any element of a native relative path starts
// with a dot.
func isHiddenPath(rel string) bool {
	for _, part := range strings.Split(rel, sep) {
		if strings.HasPrefix(part, ".") {
			return true
		}
	}

	return false
}
