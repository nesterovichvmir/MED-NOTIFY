package connection

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

type ResetRegistrationResponse struct {
	Success    bool   `json:"success"`
	Message    string `json:"message"`
	ComputerID int    `json:"computer_id"`
}

func ResetRegistration(serverURL, clientKey string) error {
	serverURL = strings.TrimRight(strings.TrimSpace(serverURL), "/")
	clientKey = strings.TrimSpace(clientKey)

	if err := ValidateServerAddress(serverURL); err != nil {
		return err
	}

	if clientKey == "" {
		return fmt.Errorf("отсутствует ключ регистрации компьютера")
	}

	body, err := json.Marshal(struct{}{})
	if err != nil {
		return fmt.Errorf("не удалось подготовить запрос сброса: %w", err)
	}

	req, err := http.NewRequest(
		http.MethodPost,
		serverURL+"/reset-registration",
		bytes.NewReader(body),
	)
	if err != nil {
		return fmt.Errorf("не удалось создать запрос сброса: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+clientKey)

	client, err := newHTTPClient(20 * time.Second)
	if err != nil {
		return err
	}

	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("не удалось связаться с сервером: %w", err)
	}
	defer resp.Body.Close()

	var result ResetRegistrationResponse

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return fmt.Errorf("сервер вернул некорректный ответ: HTTP %d", resp.StatusCode)
	}

	if resp.StatusCode != http.StatusOK || !result.Success {
		if result.Message != "" {
			return fmt.Errorf("%s", result.Message)
		}
		return fmt.Errorf("сервер не подтвердил сброс регистрации: HTTP %d", resp.StatusCode)
	}

	return nil
}
