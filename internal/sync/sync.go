package sync

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/mdouchement/sks/internal/config"
	"github.com/mdouchement/sks/internal/fsutil"
	"github.com/mdouchement/sks/internal/git"
	"github.com/mdouchement/sks/internal/sum"
)

const defaultTimeout = 60 * time.Second

// SumName is the sum file, always next to the config.
const SumName = "sks.sum.yml"

// SumPath returns the sum file next to a config file.
func SumPath(configPath string) string {
	return filepath.Join(filepath.Dir(configPath), SumName)
}

type Options struct {
	ConfigPath string
	Update     bool
	DryRun     bool
	Verbose    bool
	// Timeout is the per-git-command limit. Zero means defaultTimeout; a
	// negative value disables the limit.
	Timeout time.Duration
	Stdout  io.Writer
	Stderr  io.Writer
}

func Run(ctx context.Context, opt Options) error {
	if opt.Stdout == nil {
		opt.Stdout = io.Discard
	}
	if opt.Stderr == nil {
		opt.Stderr = io.Discard
	}
	if opt.Timeout == 0 {
		opt.Timeout = defaultTimeout
	}
	if opt.Timeout < 0 {
		opt.Timeout = 0
	}

	cfg, err := config.Load(opt.ConfigPath)
	if err != nil {
		return err
	}

	// Validate paths before the lock creates its file, so a bad config leaves
	// no trace and a dry-run writes nothing.
	dests, err := cfg.ExpandedDestinations()
	if err != nil {
		return err
	}

	sumFile := SumPath(opt.ConfigPath)

	unlock, err := lockSum(sumFile)
	if err != nil {
		return err
	}
	defer unlock()

	oldSum, err := sum.Load(sumFile)
	if err != nil {
		return err
	}

	oldOwned := oldSum.OwnedFiles()
	merged := cfg.MergedSkills()
	configured := make(map[string]bool, len(merged))
	for _, s := range merged {
		configured[s.Repo] = true
	}

	oldOwner := basenameOwners(oldSum, configured)
	newSum := sum.Sum{}
	ownedNow := map[string]bool{}
	claimed := map[string]string{}
	var errs []error

	for _, skill := range merged {
		revision, err := resolveRevision(ctx, skill.Repo, oldSum, opt.Update, opt.Timeout)
		if err != nil {
			errs = append(errs, err)
			keepPrevious(oldSum, newSum, ownedNow, skill.Repo)
			continue
		}

		dir, cleanup, err := git.Checkout(ctx, skill.Repo, revision, opt.Timeout)
		if err != nil {
			errs = append(errs, err)
			keepPrevious(oldSum, newSum, ownedNow, skill.Repo)
			continue
		}

		matches, err := fsutil.MatchTree(dir, skill.Files)
		if err != nil {
			cleanup()
			errs = append(errs, fmt.Errorf("%s: %w", skill.Repo, err))
			keepPrevious(oldSum, newSum, ownedNow, skill.Repo)
			continue
		}

		if len(matches) == 0 {
			cleanup()
			errs = append(errs, fmt.Errorf("%s: no files matched %v, keeping previous entry", skill.Repo, skill.Files))
			keepPrevious(oldSum, newSum, ownedNow, skill.Repo)
			continue
		}

		// The check runs before any copy, so a collision cannot overwrite the
		// file another repo already owns.
		if err := checkCollisions(skill.Repo, matches, oldOwner, claimed); err != nil {
			cleanup()
			errs = append(errs, err)
			keepPrevious(oldSum, newSum, ownedNow, skill.Repo)
			continue
		}

		entry := sum.Entry{Revision: revision}
		copyFailed := false
		for _, dest := range dests {
			for _, m := range matches {
				src := filepath.Join(dir, m)
				// A match is placed at <destination>/<basename(match)>; CopyPath then returns paths relative to dst's parent, which is how the sum gets destination-relative entries.
				dst := filepath.Join(dest, filepath.Base(m))

				var written []string
				if opt.DryRun {
					written, err = fsutil.RelPaths(src, dst)
					if err == nil {
						for _, p := range written {
							fmt.Fprintf(opt.Stdout, "would copy %s\n", filepath.Join(dest, p))
						}
					}
				} else {
					written, err = fsutil.CopyPath(src, dst)
					if err == nil && opt.Verbose {
						for _, p := range written {
							fmt.Fprintf(opt.Stdout, "copied %s\n", filepath.Join(dest, p))
						}
					}
				}
				if err != nil {
					errs = append(errs, fmt.Errorf("%s -> %s: %w", m, dest, err))
					copyFailed = true
					continue
				}

				for _, p := range written {
					entry.Files = append(entry.Files, toSumPath(p))
				}
			}
		}

		entry.Files = dedupe(entry.Files)
		// A partial copy keeps the previous entry so the sum never claims a
		// destination that was not fully written.
		if copyFailed {
			errs = append(errs, fmt.Errorf("%s: incomplete copy, keeping previous entry", skill.Repo))
			keepPrevious(oldSum, newSum, ownedNow, skill.Repo)
		} else {
			for _, f := range entry.Files {
				ownedNow[f] = true
			}
			newSum[skill.Repo] = entry
		}

		cleanup()
	}

	// Prune files owned before but not produced by any repo this run. fsutil
	// works on host paths, so the sum's paths are converted once.
	ownedLocal := make(map[string]bool, len(ownedNow))
	for f := range ownedNow {
		ownedLocal[fromSumPath(f)] = true
	}
	for _, dest := range dests {
		var stale []string
		for f := range oldOwned {
			p := fromSumPath(f)
			if !ownedLocal[p] {
				stale = append(stale, p)
			}
		}

		sort.Strings(stale)
		if opt.DryRun {
			for _, f := range stale {
				fmt.Fprintf(opt.Stdout, "would delete %s\n", filepath.Join(dest, f))
			}
			continue
		}

		removed, err := fsutil.Prune(dest, stale, ownedLocal)
		if err != nil {
			// A path prune refuses, such as one crossing a symlink, would fail
			// every run and keep the old sum forever. Report it and continue.
			errs = append(errs, fmt.Errorf("prune %s: %w", dest, err))
		}

		if opt.Verbose {
			for _, f := range removed {
				fmt.Fprintf(opt.Stdout, "deleted %s\n", filepath.Join(dest, f))
			}
		}
	}

	// The sum always reflects what is on disk; a prune error is reported, not
	// allowed to wedge the next run.
	if !opt.DryRun {
		if err := newSum.Save(sumFile); err != nil {
			errs = append(errs, err)
		}
	}

	return errors.Join(errs...)
}

// lockSum takes an exclusive lock next to the sum so two runs cannot prune each
// other's files.
func lockSum(sumPath string) (func(), error) {
	if err := os.MkdirAll(filepath.Dir(sumPath), 0o755); err != nil {
		return nil, err
	}

	f, err := os.OpenFile(sumPath+".lock", os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, err
	}

	unlockFile, err := lockFile(f)
	if err != nil {
		f.Close()
		return nil, fmt.Errorf("another sks run holds %s: %w", sumPath+".lock", err)
	}

	return func() {
		unlockFile()
		f.Close()
	}, nil
}

// toSumPath converts a destination-relative native path to the "/"-separated,
// leading-"/" form the sum stores. The sum stays portable between platforms.
func toSumPath(p string) string {
	return "/" + filepath.ToSlash(p)
}

// fromSumPath converts a path read from the sum to the host form fsutil
// expects.
func fromSumPath(p string) string {
	return filepath.FromSlash(strings.TrimPrefix(p, "/"))
}

func resolveRevision(ctx context.Context, repo string, old sum.Sum, update bool, timeout time.Duration) (string, error) {
	if !update {
		if e, ok := old[repo]; ok && e.Revision != "" {
			return e.Revision, nil
		}
	}

	return git.ResolveHead(ctx, repo, timeout)
}

// keepPrevious keeps the previous entry when the repo could not be processed.
func keepPrevious(old sum.Sum, next sum.Sum, owned map[string]bool, repo string) {
	e, ok := old[repo]
	if !ok {
		return
	}

	next[repo] = e
	for _, f := range e.Files {
		owned[f] = true
	}
}

// basenameOwners maps the top-level name each owned path creates to the repo
// that owns it. Only repos still in the config are considered. An empty value
// means two repos share the name; no repo may claim it.
func basenameOwners(s sum.Sum, configured map[string]bool) map[string]string {
	owners := map[string]string{}
	for repo, e := range s {
		if !configured[repo] {
			continue
		}

		for _, f := range e.Files {
			base, _, _ := strings.Cut(strings.TrimPrefix(f, "/"), "/")
			if base == "" {
				continue
			}

			if prev, ok := owners[base]; ok && prev != repo {
				owners[base] = ""
				continue
			}

			owners[base] = repo
		}
	}

	return owners
}

func checkCollisions(repo string, matches []string, oldOwner, claimed map[string]string) error {
	seen := map[string]string{}
	for _, m := range matches {
		base := filepath.Base(m)
		if prev, ok := seen[base]; ok {
			return fmt.Errorf("%s: %q and %q both map to %q", repo, prev, m, base)
		}

		seen[base] = m
		if prev, ok := oldOwner[base]; ok && prev != repo {
			if prev == "" {
				return fmt.Errorf("%s: %q collides with a basename shared by several repos in the sum", repo, m)
			}

			return fmt.Errorf("%s: %q collides with a file owned by %s", repo, m, prev)
		}

		if prev, ok := claimed[base]; ok && prev != repo {
			return fmt.Errorf("%s and %s both provide %q", prev, repo, base)
		}
	}

	for base := range seen {
		claimed[base] = repo
	}

	return nil
}

func dedupe(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, s := range in {
		if seen[s] {
			continue
		}

		seen[s] = true
		out = append(out, s)
	}

	sort.Strings(out)
	return out
}
