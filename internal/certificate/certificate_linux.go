//go:build linux

package certificate

import (
	"fmt"
	"os"
	"path/filepath"
)

// getCertificatePath определяет путь к сертификату рядом с приложением.
func getCertificatePath() (string, error) {
	exePath, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("не удалось определить путь к приложению: %w", err)
	}

	return filepath.Join(filepath.Dir(exePath), "certs", "ca.crt"), nil
}

// IsInstalled проверяет наличие и корректность встроенного сертификата.
func IsInstalled() (bool, error) {
	_, err := TLSConfig()
	if err != nil {
		return false, err
	}

	return true, nil
}

// Install проверяет сертификат. Установка в системное хранилище Linux не нужна.
func Install() error {
	_, err := TLSConfig()
	return err
}
