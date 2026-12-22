//go:build !windows

package main

import (
	"os"
	"path/filepath"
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
	configDir, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	dir := filepath.Join(configDir, "autostart")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	entry := "[Desktop Entry]\nType=Application\nName=MED-NOTIFY — консилиумы\nExec=" + exe + "\nTerminal=false\nX-GNOME-Autostart-enabled=true\n"
	return os.WriteFile(filepath.Join(dir, "med-notify-conference.desktop"), []byte(entry), 0600)
}
