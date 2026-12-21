package sync

import (
	"os"

	"golang.org/x/sys/windows"
)

// lockFile takes a non-blocking exclusive lock on f. The second caller fails
// instead of waiting.
func lockFile(f *os.File) (func(), error) {
	h := windows.Handle(f.Fd())
	o := new(windows.Overlapped)
	if err := windows.LockFileEx(h, windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, o); err != nil {
		return nil, err
	}

	return func() { windows.UnlockFileEx(h, 0, 1, 0, o) }, nil
}
