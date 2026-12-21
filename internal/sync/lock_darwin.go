package sync

import (
	"os"
	"syscall"
)

// lockFile takes a non-blocking exclusive lock on f. The second caller fails
// instead of waiting.
func lockFile(f *os.File) (func(), error) {
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return nil, err
	}

	return func() { syscall.Flock(int(f.Fd()), syscall.LOCK_UN) }, nil
}
