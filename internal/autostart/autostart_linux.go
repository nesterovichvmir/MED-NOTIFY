//go:build linux

package autostart

import (
	"fmt"
	"os"
	"path/filepath"
)

const desktopFileName = "med-notify.desktop"

func autostartPath() (string, error) {
	configHome := os.Getenv("XDG_CONFIG_HOME")

	if configHome == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		configHome = filepath.Join(home, ".config")
	}

	dir := filepath.Join(configHome, "autostart")
	return filepath.Join(dir, desktopFileName), nil
}

func Enable() error {
	exePath, err := os.Executable()
	if err != nil {
		return fmt.Errorf("не удалось определить путь к приложению: %w", err)
	}

	exePath, err = filepath.Abs(exePath)
	if err != nil {
		return fmt.Errorf("не удалось определить абсолютный путь: %w", err)
	}

	if filepath.Base(exePath) != "med-notify" {
		return nil
	}

	path, err := autostartPath()
	if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return fmt.Errorf("не удалось создать каталог автозапуска: %w", err)
	}

	content := "[Desktop Entry]\n" +
		"Type=Application\n" +
		"Name=MED-NOTIFY\n" +
		"Exec=" + exePath + "\n" +
		"Terminal=false\n" +
		"X-GNOME-Autostart-enabled=true\n"

	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		return fmt.Errorf("не удалось создать запись автозапуска: %w", err)
	}

	return nil
}

func IsEnabled() (bool, error) {
	path, err := autostartPath()
	if err != nil {
		return false, err
	}

	_, err = os.Stat(path)
	if err == nil {
		return true, nil
	}
	if os.IsNotExist(err) {
		return false, nil
	}

	return false, err
}

func Disable() error {
	path, err := autostartPath()
	if err != nil {
		return err
	}

	err = os.Remove(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("не удалось удалить запись автозапуска: %w", err)
	}

	return nil
}
