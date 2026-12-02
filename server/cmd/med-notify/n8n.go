package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

const maxN8NResponseSize = 1024 * 1024

type N8NVerifier struct {
	webhookURL string
	client     *http.Client
}

type employeeCheckRequest struct {
	FIO string `json:"fio"`
}

type employeeRegistrationRequest struct {
	FIO        string `json:"fio"`
	ComputerID int64  `json:"computer_id"`
}

type employeeCheckResponse struct {
	Found *bool  `json:"found"`
	FIO   string `json:"fio"`
}

type employeeRegistrationResponse struct {
	Found      *bool  `json:"found"`
	FIO        string `json:"fio"`
	Action     string `json:"action"`
	ComputerID int64  `json:"computer_id"`
}

// NewN8NVerifier создаёт клиент проверки сотрудников через n8n.
func NewN8NVerifier(webhookURL string, timeout time.Duration) (*N8NVerifier, error) {
	if timeout <= 0 {
		return nil, errors.New("тайм-аут n8n должен быть больше нуля")
	}

	parsedURL, err := url.Parse(webhookURL)
	if err != nil {
		return nil, fmt.Errorf("некорректный адрес n8n: %w", err)
	}

	if parsedURL.Scheme != "https" || parsedURL.Host == "" {
		return nil, errors.New("адрес webhook n8n должен использовать HTTPS")
	}

	return &N8NVerifier{
		webhookURL: webhookURL,
		client: &http.Client{
			Timeout: timeout,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}, nil
}

// VerifyEmployee проверяет точное совпадение ФИО через n8n.
func (v *N8NVerifier) VerifyEmployee(
	ctx context.Context,
	fio string,
) (bool, error) {
	if fio == "" {
		return false, errors.New("ФИО не указано")
	}

	requestData := employeeCheckRequest{
		FIO: fio,
	}

	requestBody, err := json.Marshal(requestData)
	if err != nil {
		return false, fmt.Errorf("ошибка формирования запроса n8n: %w", err)
	}

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		v.webhookURL,
		bytes.NewReader(requestBody),
	)
	if err != nil {
		return false, fmt.Errorf("ошибка создания запроса n8n: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := v.client.Do(req)
	if err != nil {
		return false, fmt.Errorf("ошибка обращения к n8n: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return false, fmt.Errorf("n8n вернул HTTP %d", resp.StatusCode)
	}

	responseData, err := io.ReadAll(
		io.LimitReader(resp.Body, maxN8NResponseSize+1),
	)
	if err != nil {
		return false, fmt.Errorf("ошибка чтения ответа n8n: %w", err)
	}

	if len(responseData) > maxN8NResponseSize {
		return false, errors.New("ответ n8n превышает допустимый размер")
	}

	var result employeeCheckResponse

	if err := json.Unmarshal(responseData, &result); err != nil {
		return false, fmt.Errorf("некорректный JSON от n8n: %w", err)
	}

	if result.Found == nil {
		return false, errors.New("в ответе n8n отсутствует поле found")
	}

	if result.FIO != fio {
		return false, errors.New("ФИО в ответе n8n не совпадает с запросом")
	}

	return *result.Found, nil
}

// RegisterComputer передаёт ID зарегистрированного компьютера в n8n.
func (v *N8NVerifier) RegisterComputer(
	ctx context.Context,
	fio string,
	computerID int64,
) error {
	if fio == "" {
		return errors.New("ФИО не указано")
	}

	if computerID <= 0 {
		return errors.New("некорректный ID компьютера")
	}

	requestData := employeeRegistrationRequest{
		FIO:        fio,
		ComputerID: computerID,
	}

	requestBody, err := json.Marshal(requestData)
	if err != nil {
		return fmt.Errorf("ошибка формирования запроса регистрации n8n: %w", err)
	}

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		v.webhookURL,
		bytes.NewReader(requestBody),
	)
	if err != nil {
		return fmt.Errorf("ошибка создания запроса регистрации n8n: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := v.client.Do(req)
	if err != nil {
		return fmt.Errorf("ошибка передачи ID компьютера в n8n: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("n8n вернул HTTP %d при регистрации компьютера", resp.StatusCode)
	}

	responseData, err := io.ReadAll(
		io.LimitReader(resp.Body, maxN8NResponseSize+1),
	)
	if err != nil {
		return fmt.Errorf("ошибка чтения ответа регистрации n8n: %w", err)
	}

	if len(responseData) > maxN8NResponseSize {
		return errors.New("ответ регистрации n8n превышает допустимый размер")
	}

	var result employeeRegistrationResponse

	if err := json.Unmarshal(responseData, &result); err != nil {
		return fmt.Errorf("некорректный JSON регистрации n8n: %w", err)
	}

	if result.Found == nil || !*result.Found {
		return errors.New("n8n не подтвердил наличие сотрудника")
	}

	if result.FIO != fio {
		return errors.New("ФИО в ответе n8n не совпадает с запросом")
	}

	if result.Action != "register" {
		return fmt.Errorf("n8n вернул неожиданный action: %s", result.Action)
	}

	if result.ComputerID != computerID {
		return errors.New("ID компьютера в ответе n8n не совпадает с запросом")
	}

	return nil
}
