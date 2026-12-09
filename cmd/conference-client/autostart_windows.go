//go:build windows

package main

import (
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows/registry"
)

func enableAutostart() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	exe, err = filepath.Abs(exe)
	if err != nil {
		return err
	}

	key, _, err := registry.CreateKey(
		registry.CURRENT_USER,
		`Software\Microsoft\Windows\CurrentVersion\Run`,
		registry.SET_VALUE,
	)
	if err != nil {
		return fmt.Errorf("не удалось настроить автозапуск Windows: %w", err)
	}
	defer key.Close()

	if err := key.SetStringValue("MED-NOTIFY — консилиумы", `"`+exe+`"`); err != nil {
		return fmt.Errorf("не удалось записать автозапуск Windows: %w", err)
	}
	return nil
}
