package git

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"
)

// ResolveHead returns the commit SHA at HEAD of repo. A zero timeout disables
// the limit.
func ResolveHead(ctx context.Context, repo string, timeout time.Duration) (string, error) {
	out, err := run(ctx, "", timeout, "ls-remote", repo, "HEAD")
	if err != nil {
		return "", fmt.Errorf("resolve HEAD for %s: %w", repo, err)
	}

	fields := strings.Fields(out)
	if len(fields) == 0 {
		return "", fmt.Errorf("resolve HEAD for %s: empty response", repo)
	}

	return fields[0], nil
}

// Checkout clones repo at revision into a new temp directory. The caller must
// invoke cleanup when done. A zero timeout disables the limit.
func Checkout(ctx context.Context, repo, revision string, timeout time.Duration) (string, func(), error) {
	dir, err := os.MkdirTemp("", "sks-repo-*")
	if err != nil {
		return "", nil, err
	}
	cleanup := func() { os.RemoveAll(dir) }

	// An empty string or an option-looking value resolves no revision; refusing
	// both keeps "--upload-pack=..." from being read as a flag.
	if revision == "" || strings.HasPrefix(revision, "-") {
		cleanup()
		return "", nil, fmt.Errorf("invalid revision %q", revision)
	}

	if _, err := run(ctx, dir, timeout, "init", "-q"); err != nil {
		cleanup()
		return "", nil, err
	}

	if _, err := run(ctx, dir, timeout, "remote", "add", "origin", repo); err != nil {
		cleanup()
		return "", nil, err
	}

	// Fetching a bare SHA is disabled on many servers. Fall back to a blobless
	// fetch of every ref, which downloads the history but not the blobs.
	if _, err := run(ctx, dir, timeout, "fetch", "-q", "--depth", "1", "origin", revision); err != nil {
		if _, err := run(ctx, dir, timeout, "fetch", "-q", "--filter=blob:none", "origin"); err != nil {
			cleanup()
			return "", nil, err
		}
	}

	if _, err := run(ctx, dir, timeout, "-c", "advice.detachedHead=false", "checkout", "-q", revision); err != nil {
		cleanup()
		return "", nil, fmt.Errorf("checkout %s: %w", revision, err)
	}

	return dir, cleanup, nil
}

func run(ctx context.Context, dir string, timeout time.Duration, args ...string) (string, error) {
	if timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}

	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	// Never block on a credential prompt in a non-interactive run.
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_ASKPASS=true")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}

	return stdout.String(), nil
}
