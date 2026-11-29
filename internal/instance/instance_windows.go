//go:build windows

package instance

import (
	"fmt"
	"syscall"

	"golang.org/x/sys/windows"
)

const mutexName = `Global\MedNotifyClientSingleInstance`

var mutexHandle windows.Handle

func Acquire() (bool, error) {
	name, err := windows.UTF16PtrFromString(mutexName)
	if err != nil {
		return false, fmt.Errorf("ошибка создания имени Mutex: %w", err)
	}

	handle, err := windows.CreateMutex(nil, false, name)
	if err != nil {
		return false, fmt.Errorf("ошибка создания Mutex: %w", err)
	}

	if err == syscall.ERROR_ALREADY_EXISTS {
		windows.CloseHandle(handle)
		return false, nil
	}

	mutexHandle = handle
	return true, nil
}

func Release() {
	if mutexHandle != 0 {
		windows.CloseHandle(mutexHandle)
		mutexHandle = 0
	}
}