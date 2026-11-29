
package autostart

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows/registry"
)

const (
	runKey    = `Software\Microsoft\Windows\CurrentVersion\Run`
	valueName = "MedNotify"
	mainExe   = "med-notify.exe"
)

// Enable добавляет основное приложение в автозапуск Windows.
// Тестовые сборки в автозагрузку не добавляются.
func Enable() error {
	exePath, err := os.Executable()
	if err != nil {
		return fmt.Errorf("не удалось определить путь к приложению: %w", err)
	}

	exePath, err = filepath.Abs(exePath)
	if err != nil {
		return fmt.Errorf("не удалось определить абсолютный путь к EXE: %w", err)
	}

	// Разрешаем автозапуск только для основной сборки.
	if !strings.EqualFold(filepath.Base(exePath), mainExe) {
		return nil
	}

	key, _, err := registry.CreateKey(
		registry.CURRENT_USER,
		runKey,
		registry.SET_VALUE,
	)
	if err != nil {
		return fmt.Errorf("не удалось открыть раздел автозапуска: %w", err)
	}
	defer key.Close()

	command := `"` + exePath + `"`

	if err := key.SetStringValue(valueName, command); err != nil {
		return fmt.Errorf("не удалось записать автозапуск: %w", err)
	}

	return nil
}

// IsEnabled проверяет наличие записи автозапуска.
func IsEnabled() (bool, error) {
	key, err := registry.OpenKey(
		registry.CURRENT_USER,
		runKey,
		registry.QUERY_VALUE,
	)
	if err != nil {
		if err == registry.ErrNotExist {
			return false, nil
		}
		return false, err
	}
	defer key.Close()

	_, _, err = key.GetStringValue(valueName)
	if err != nil {
		if err == registry.ErrNotExist {
			return false, nil
		}
		return false, err
	}

	return true, nil
}

// Disable удаляет запись автозапуска.
func Disable() error {
	key, err := registry.OpenKey(
		registry.CURRENT_USER,
		runKey,
		registry.SET_VALUE,
	)
	if err != nil {
		if err == registry.ErrNotExist {
			return nil
		}
		return err
	}
	defer key.Close()

	err = key.DeleteValue(valueName)
	if err == registry.ErrNotExist {
		return nil
	}

	return err
}
