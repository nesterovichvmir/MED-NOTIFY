package connection

import (
	"fmt"
	"net/http"
	"time"

	"med-notify-client/internal/certificate"
)

// newHTTPClient создаёт HTTP-клиент с проверенным сертификатом MED-NOTIFY.
func newHTTPClient(timeout time.Duration) (*http.Client, error) {
	tlsConfig, err := certificate.TLSConfig()
	if err != nil {
		return nil, fmt.Errorf("не удалось настроить TLS: %w", err)
	}

	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSClientConfig = tlsConfig

	return &http.Client{
		Timeout:   timeout,
		Transport: transport,
	}, nil
}
