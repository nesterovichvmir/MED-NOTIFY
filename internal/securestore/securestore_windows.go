//go:build windows

package securestore

import (
	"encoding/base64"
	"fmt"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

const prefix = "dpapi:v1:"

func Encrypt(plaintext, _ string) (string, error) {
	inputBytes := []byte(plaintext)
	input := windows.DataBlob{Size: uint32(len(inputBytes))}
	if len(inputBytes) > 0 {
		input.Data = &inputBytes[0]
	}
	var output windows.DataBlob
	if err := windows.CryptProtectData(&input, nil, nil, 0, nil, 1, &output); err != nil {
		return "", fmt.Errorf("Windows DPAPI не смог защитить пароль: %w", err)
	}
	defer windows.LocalFree(windows.Handle(uintptr(unsafe.Pointer(output.Data))))
	if output.Size == 0 || output.Data == nil {
		return "", fmt.Errorf("Windows DPAPI вернул пустые данные")
	}
	protected := unsafe.Slice(output.Data, output.Size)
	return prefix + base64.RawStdEncoding.EncodeToString(protected), nil
}

func Decrypt(encoded, _ string) (string, error) {
	if !strings.HasPrefix(encoded, prefix) {
		return "", fmt.Errorf("неподдерживаемый формат защищённого пароля")
	}
	protected, err := base64.RawStdEncoding.DecodeString(strings.TrimPrefix(encoded, prefix))
	if err != nil {
		return "", fmt.Errorf("повреждены данные защищённого пароля: %w", err)
	}
	input := windows.DataBlob{Size: uint32(len(protected))}
	if len(protected) > 0 {
		input.Data = &protected[0]
	}
	var output windows.DataBlob
	if err := windows.CryptUnprotectData(&input, nil, nil, 0, nil, 1, &output); err != nil {
		return "", fmt.Errorf("Windows DPAPI не смог расшифровать пароль: %w", err)
	}
	defer windows.LocalFree(windows.Handle(uintptr(unsafe.Pointer(output.Data))))
	if output.Size == 0 || output.Data == nil {
		return "", fmt.Errorf("Windows DPAPI вернул пустые данные")
	}
	plaintext := unsafe.Slice(output.Data, output.Size)
	return string(plaintext), nil
}
