//go:build linux

package instance

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

var lockFile *os.File

func Acquire() (bool, error) {
	runtimeDir := os.Getenv("XDG_RUNTIME_DIR")

	if runtimeDir == "" {
		runtimeDir = os.TempDir()
	}

	lockPath := filepath.Join(runtimeDir, fmt.Sprintf("med-notify-%d.lock", os.Getuid()))

	file, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return false, fmt.Errorf("не удалось открыть файл блокировки: %w", err)
	}

	err = syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if err != nil {
		_ = file.Close()

		if err == syscall.EWOULDBLOCK || err == syscall.EAGAIN {
			return false, nil
		}

		return false, fmt.Errorf("не удалось установить блокировку: %w", err)
	}

	lockFile = file
	return true, nil
}

func Release() {
	if lockFile != nil {
		_ = syscall.Flock(int(lockFile.Fd()), syscall.LOCK_UN)
		_ = lockFile.Close()
		lockFile = nil
	}
}
