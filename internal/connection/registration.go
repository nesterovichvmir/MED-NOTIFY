package connection

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"runtime"
	"strings"
	"time"
)

const ClientVersion = "0.1.0"

var ErrAlreadyRegistered = errors.New("сотрудник уже зарегистрирован на другом компьютере")

type RegistrationRequest struct {
	FIO             string `json:"fio"`
	Hostname        string `json:"hostname"`
	OSName          string `json:"os_name"`
	ClientVersion   string `json:"client_version"`
	ReplaceExisting bool   `json:"replace_existing,omitempty"`
}

type RegistrationResponse struct {
	Success   bool   `json:"success"`
	ClientKey string `json:"client_key"`
	Code      string `json:"code"`
	Message   string `json:"message"`
}

func Register(serverURL, fio string) (*RegistrationResponse, error) {
	return register(serverURL, fio, false)
}

func RegisterReplacing(serverURL, fio string) (*RegistrationResponse, error) {
	return register(serverURL, fio, true)
}

func register(serverURL, fio string, replaceExisting bool) (*RegistrationResponse, error) {
	fio = strings.TrimSpace(fio)
	serverURL = strings.TrimRight(strings.TrimSpace(serverURL), "/")

	if fio == "" {
		return nil, fmt.Errorf("не указано ФИО сотрудника")
	}

	if err := ValidateServerAddress(serverURL); err != nil {
		return nil, err
	}

	hostname, err := os.Hostname()
	if err != nil {
		return nil, fmt.Errorf("не удалось определить имя компьютера: %w", err)
	}

	reqData := RegistrationRequest{
		FIO:             fio,
		Hostname:        hostname,
		OSName:          runtime.GOOS,
		ClientVersion:   ClientVersion,
		ReplaceExisting: replaceExisting,
	}

	body, err := json.Marshal(reqData)
	if err != nil {
		return nil, fmt.Errorf("ошибка подготовки запроса: %w", err)
	}

	client, err := newHTTPClient(15 * time.Second)
	if err != nil {
		return nil, err
	}

	resp, err := client.Post(
		serverURL+"/register",
		"application/json",
		bytes.NewReader(body),
	)
	if err != nil {
		return nil, fmt.Errorf("не удалось связаться с сервером: %w", err)
	}
	defer resp.Body.Close()

	var result RegistrationResponse

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("сервер вернул некорректный ответ")
	}

	if resp.StatusCode != 201 || !result.Success {
		if result.Code == "already_registered" {
			return nil, ErrAlreadyRegistered
		}

		if result.Message != "" {
			return nil, fmt.Errorf("%s", result.Message)
		}

		return nil, fmt.Errorf("ошибка регистрации: HTTP %d", resp.StatusCode)
	}

	if result.ClientKey == "" {
		return nil, fmt.Errorf("сервер не вернул ключ клиента")
	}

	return &result, nil
}

func ValidateServerAddress(serverURL string) error {
	u, err := url.Parse(serverURL)
	if err != nil {
		return fmt.Errorf("некорректный адрес сервера")
	}

	if u.Scheme != "https" || u.Hostname() == "" || u.User != nil {
		return fmt.Errorf("укажите корректный адрес сервера, начинающийся с https://")
	}

	return nil
}
