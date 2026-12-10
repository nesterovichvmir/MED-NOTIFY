//go:build !linux && !windows

package securestore

import "fmt"

func Encrypt(string, string) (string, error) {
	return "", fmt.Errorf("защищённое хранение пароля не поддерживается на этой ОС")
}

func Decrypt(string, string) (string, error) {
	return "", fmt.Errorf("защищённое хранение пароля не поддерживается на этой ОС")
}
