
package certificate

import (
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const (
	certificatePath = "certs\\ca.crt"
	expectedSHA256  = "a3eeb96f6178b8563a11acbcf4d3a58ec7dd7d2a889e6d5306c2f59918ac7969"
)

// getCertificatePath определяет путь к сертификату рядом с EXE.
func getCertificatePath() (string, error) {
	exePath, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("не удалось определить путь к приложению: %w", err)
	}

	return filepath.Join(filepath.Dir(exePath), certificatePath), nil
}

// IsInstalled проверяет наличие нашего CA в системном хранилище Windows.
func IsInstalled() (bool, error) {
	certPath, err := getCertificatePath()
	if err != nil {
		return false, err
	}

	certData, err := os.ReadFile(certPath)
	if err != nil {
		return false, fmt.Errorf("не удалось прочитать сертификат: %w", err)
	}

	block, _ := pem.Decode(certData)
	if block == nil {
		return false, fmt.Errorf("файл CA не содержит корректный PEM-сертификат")
	}

	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return false, fmt.Errorf("не удалось разобрать сертификат: %w", err)
	}

	sum := sha256.Sum256(cert.Raw)
	actualHash := hex.EncodeToString(sum[:])

	if actualHash != expectedSHA256 {
		return false, fmt.Errorf("SHA-256 сертификата не совпадает с ожидаемым")
	}

	script := `
$expected = '` + expectedSHA256 + `'
$found = Get-ChildItem Cert:\LocalMachine\Root | Where-Object {
    $sha = [System.Security.Cryptography.SHA256]::Create()
    try {
        $hash = [BitConverter]::ToString(
            $sha.ComputeHash($_.RawData)
        ).Replace('-', '').ToLowerInvariant()
        $hash -eq $expected
    }
    finally {
        $sha.Dispose()
    }
}

if ($found) { 'FOUND' } else { 'NOT_FOUND' }
`

	output, err := exec.Command(
		"powershell.exe",
		"-NoProfile",
		"-NonInteractive",
		"-Command",
		script,
	).CombinedOutput()

	if err != nil {
		return false, fmt.Errorf(
			"ошибка проверки хранилища Windows: %s",
			strings.TrimSpace(string(output)),
		)
	}

	return strings.TrimSpace(string(output)) == "FOUND", nil
}

// Install устанавливает корневой сертификат в системное хранилище Windows.
func Install() error {
	certPath, err := getCertificatePath()
	if err != nil {
		return err
	}

	if _, err := os.Stat(certPath); err != nil {
		return fmt.Errorf("сертификат не найден: %w", err)
	}

	script := fmt.Sprintf(`
$certPath = '%s'
$process = Start-Process -FilePath "$env:SystemRoot\System32\certutil.exe" -ArgumentList @('-addstore', '-f', 'Root', $certPath) -Verb RunAs -Wait -PassThru
exit $process.ExitCode
`, strings.ReplaceAll(certPath, "'", "''"))

	output, err := exec.Command(
		"powershell.exe",
		"-NoProfile",
		"-NonInteractive",
		"-Command",
		script,
	).CombinedOutput()

	if err != nil {
		return fmt.Errorf(
			"не удалось установить сертификат: %s",
			strings.TrimSpace(string(output)),
		)
	}

	installed, err := IsInstalled()
	if err != nil {
		return err
	}

	if !installed {
		return fmt.Errorf("Windows не подтвердила установку сертификата")
	}

	return nil
}
