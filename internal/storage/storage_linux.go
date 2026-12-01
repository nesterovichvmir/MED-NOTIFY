//go:build linux

package storage

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

type Config struct {
	FIO       string `json:"fio"`
	ServerURL string `json:"server_url"`
	ClientKey string `json:"client_key"`
}

func configPath() (string, error) {
	configHome := os.Getenv("XDG_CONFIG_HOME")

	if configHome == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("не удалось определить домашний каталог: %w", err)
		}
		configHome = filepath.Join(home, ".config")
	}

	dir := filepath.Join(configHome, "med-notify")

	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", fmt.Errorf("не удалось создать каталог настроек: %w", err)
	}

	if err := os.Chmod(dir, 0700); err != nil {
		return "", fmt.Errorf("не удалось установить права доступа к каталогу: %w", err)
	}

	return filepath.Join(dir, "config.json"), nil
}

func Save(cfg Config) error {
	if cfg.ClientKey == "" {
		return fmt.Errorf("ключ клиента не указан")
	}

	content, err := json.MarshalIndent(cfg, "", "  ")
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

	if err := os.Chmod(tempPath, 0600); err != nil {
		_ = os.Remove(tempPath)
		return fmt.Errorf("не удалось установить права доступа: %w", err)
	}

	if err := os.Rename(tempPath, path); err != nil {
		_ = os.Remove(tempPath)
		return fmt.Errorf("не удалось сохранить настройки: %w", err)
	}

	return nil
}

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

	var cfg Config

	if err := json.Unmarshal(content, &cfg); err != nil {
		return nil, fmt.Errorf("файл настроек повреждён: %w", err)
	}

	if cfg.ClientKey == "" {
		return nil, fmt.Errorf("в настройках отсутствует ключ клиента")
	}

	return &cfg, nil
}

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
