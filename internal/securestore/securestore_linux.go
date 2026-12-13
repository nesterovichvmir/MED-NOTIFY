//go:build linux

package securestore

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"os"
	"strings"
)

const keySize = 32
const prefix = "aesgcm:v1:"

func loadOrCreateKey(path string) ([]byte, error) {
	key, err := os.ReadFile(path)
	if err == nil {
		if len(key) != keySize {
			return nil, fmt.Errorf("некорректная длина ключа шифрования в %s", path)
		}
		if err := os.Chmod(path, 0600); err != nil {
			return nil, fmt.Errorf("не удалось ограничить права файла ключа: %w", err)
		}
		return key, nil
	}
	if !os.IsNotExist(err) {
		return nil, fmt.Errorf("не удалось прочитать ключ шифрования: %w", err)
	}

	key = make([]byte, keySize)
	if _, err := rand.Read(key); err != nil {
		return nil, fmt.Errorf("не удалось создать ключ шифрования: %w", err)
	}
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		if os.IsExist(err) {
			return loadOrCreateKey(path)
		}
		return nil, fmt.Errorf("не удалось создать файл ключа шифрования: %w", err)
	}
	if _, err := file.Write(key); err != nil {
		file.Close()
		os.Remove(path)
		return nil, fmt.Errorf("не удалось записать ключ шифрования: %w", err)
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return nil, fmt.Errorf("не удалось сохранить ключ шифрования: %w", err)
	}
	if err := file.Close(); err != nil {
		return nil, fmt.Errorf("не удалось закрыть файл ключа шифрования: %w", err)
	}
	return key, nil
}

func Encrypt(plaintext, keyPath string) (string, error) {
	key, err := loadOrCreateKey(keyPath)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nonce, nonce, []byte(plaintext), nil)
	return prefix + base64.RawStdEncoding.EncodeToString(sealed), nil
}

func Decrypt(encoded, keyPath string) (string, error) {
	if !strings.HasPrefix(encoded, prefix) {
		return "", fmt.Errorf("неподдерживаемый формат защищённого пароля")
	}
	payload, err := base64.RawStdEncoding.DecodeString(strings.TrimPrefix(encoded, prefix))
	if err != nil {
		return "", fmt.Errorf("повреждены данные защищённого пароля: %w", err)
	}
	key, err := os.ReadFile(keyPath)
	if err != nil {
		return "", fmt.Errorf("не удалось прочитать существующий ключ шифрования: %w", err)
	}
	if len(key) != keySize {
		return "", fmt.Errorf("некорректная длина ключа шифрования")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(payload) < gcm.NonceSize() {
		return "", fmt.Errorf("повреждены данные защищённого пароля")
	}
	nonce, ciphertext := payload[:gcm.NonceSize()], payload[gcm.NonceSize():]
	plaintext, err := gcm.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", fmt.Errorf("не удалось расшифровать пароль: %w", err)
	}
	return string(plaintext), nil
}
