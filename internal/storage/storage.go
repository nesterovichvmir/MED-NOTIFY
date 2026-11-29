
package storage

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

type Config struct {
	FIO       string `json:"fio"`
	ServerURL string `json:"server_url"`
	ClientKey string `json:"client_key"`
}

type storedConfig struct {
	FIO          string `json:"fio"`
	ServerURL    string `json:"server_url"`
	EncryptedKey []byte `json:"encrypted_key"`
}

func configPath() (string, error) {
	appData := os.Getenv("APPDATA")
	if appData == "" {
		return "", fmt.Errorf("не удалось определить папку APPDATA")
	}

	dir := filepath.Join(appData, "Уведомления")

	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", fmt.Errorf("не удалось создать папку настроек: %w", err)
	}

	return filepath.Join(dir, "config.json"), nil
}

// encrypt шифрует данные средствами Windows DPAPI.
func encrypt(data []byte) ([]byte, error) {
	if len(data) == 0 {
		return nil, fmt.Errorf("нет данных для шифрования")
	}

	input := windows.DataBlob{
		Size: uint32(len(data)),
		Data: &data[0],
	}

	var output windows.DataBlob

	err := windows.CryptProtectData(
		&input,
		nil,
		nil,
		0,
		nil,
		windows.CRYPTPROTECT_UI_FORBIDDEN,
		&output,
	)
	runtime.KeepAlive(data)

	if err != nil {
		return nil, fmt.Errorf("ошибка DPAPI: %w", err)
	}

	if output.Data == nil {
		return nil, fmt.Errorf("Windows не вернула зашифрованные данные")
	}

	defer windows.LocalFree(
		windows.Handle(uintptr(unsafe.Pointer(output.Data))),
	)

	result := append(
		[]byte(nil),
		unsafe.Slice(output.Data, int(output.Size))...,
	)

	return result, nil
}

// decrypt расшифровывает данные средствами Windows DPAPI.
func decrypt(data []byte) ([]byte, error) {
	if len(data) == 0 {
		return nil, fmt.Errorf("нет данных для расшифровки")
	}

	input := windows.DataBlob{
		Size: uint32(len(data)),
		Data: &data[0],
	}

	var output windows.DataBlob

	err := windows.CryptUnprotectData(
		&input,
		nil,
		nil,
		0,
		nil,
		windows.CRYPTPROTECT_UI_FORBIDDEN,
		&output,
	)
	runtime.KeepAlive(data)

	if err != nil {
		return nil, fmt.Errorf("ошибка расшифровки DPAPI: %w", err)
	}

	if output.Data == nil {
		return nil, fmt.Errorf("Windows не вернула расшифрованные данные")
	}

	defer windows.LocalFree(
		windows.Handle(uintptr(unsafe.Pointer(output.Data))),
	)

	result := append(
		[]byte(nil),
		unsafe.Slice(output.Data, int(output.Size))...,
	)

	return result, nil
}

// Save сохраняет настройки и зашифрованный ключ клиента.
func Save(cfg Config) error {
	if cfg.ClientKey == "" {
		return fmt.Errorf("ключ клиента не указан")
	}

	encryptedKey, err := encrypt([]byte(cfg.ClientKey))
	if err != nil {
		return fmt.Errorf("не удалось зашифровать ключ клиента: %w", err)
	}

	data := storedConfig{
		FIO:          cfg.FIO,
		ServerURL:    cfg.ServerURL,
		EncryptedKey: encryptedKey,
	}

	content, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return fmt.Errorf("не удалось подготовить настройки: %w", err)
	}

	path, err := configPath()
	if err != nil {
		return err
	}

	tempPath := path + ".tmp"

	if err := os.WriteFile(tempPath, content, 0600); err != nil {
		return fmt.Errorf("не удалось записать настройки: %w", err)
	}

	if err := os.Rename(tempPath, path); err != nil {
		_ = os.Remove(tempPath)
		return fmt.Errorf("не удалось сохранить настройки: %w", err)
	}

	return nil
}

// Load загружает настройки и расшифровывает ключ клиента.
func Load() (*Config, error) {
	path, err := configPath()
	if err != nil {
		return nil, err
	}

	content, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}

		return nil, fmt.Errorf("не удалось прочитать настройки: %w", err)
	}

	var data storedConfig

	if err := json.Unmarshal(content, &data); err != nil {
		return nil, fmt.Errorf("файл настроек повреждён: %w", err)
	}

	if len(data.EncryptedKey) == 0 {
		return nil, fmt.Errorf("в настройках отсутствует ключ клиента")
	}

	decryptedKey, err := decrypt(data.EncryptedKey)
	if err != nil {
		return nil, fmt.Errorf("не удалось расшифровать ключ клиента: %w", err)
	}

	return &Config{
		FIO:       data.FIO,
		ServerURL: data.ServerURL,
		ClientKey: string(decryptedKey),
	}, nil
}

// Delete удаляет локальный файл регистрации.
func Delete() error {
	path, err := configPath()
	if err != nil {
		return err
	}

	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("не удалось удалить файл настроек: %w", err)
	}

	return nil
}
