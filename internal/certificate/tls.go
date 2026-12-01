package certificate

import (
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"os"
)

const tlsExpectedSHA256 = "a3eeb96f6178b8563a11acbcf4d3a58ec7dd7d2a889e6d5306c2f59918ac7969"

// TLSConfig создаёт настройки TLS с системными сертификатами
// и дополнительным проверенным корневым сертификатом MED-NOTIFY.
func TLSConfig() (*tls.Config, error) {
	certPath, err := getCertificatePath()
	if err != nil {
		return nil, err
	}

	certData, err := os.ReadFile(certPath)
	if err != nil {
		return nil, fmt.Errorf("не удалось прочитать корневой сертификат: %w", err)
	}

	block, _ := pem.Decode(certData)
	if block == nil {
		return nil, fmt.Errorf("файл CA не содержит корректный PEM-сертификат")
	}

	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("не удалось разобрать корневой сертификат: %w", err)
	}

	sum := sha256.Sum256(cert.Raw)
	actualHash := hex.EncodeToString(sum[:])

	if actualHash != tlsExpectedSHA256 {
		return nil, fmt.Errorf("SHA-256 корневого сертификата не совпадает с ожидаемым")
	}

	roots, err := x509.SystemCertPool()
	if err != nil || roots == nil {
		roots = x509.NewCertPool()
	}

	if !roots.AppendCertsFromPEM(certData) {
		return nil, fmt.Errorf("не удалось добавить корневой сертификат")
	}

	return &tls.Config{
		MinVersion: tls.VersionTLS12,
		RootCAs:    roots,
	}, nil
}
