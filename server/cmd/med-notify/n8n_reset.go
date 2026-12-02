package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
)

type employeeResetRequest struct {
	FIO        string `json:"fio"`
	ComputerID int64  `json:"computer_id"`
	Action     string `json:"action"`
}

type employeeResetResponse struct {
	Found      *bool  `json:"found"`
	FIO        string `json:"fio"`
	ComputerID int64  `json:"computer_id"`
	Action     string `json:"action"`
}

// ResetComputer просит n8n очистить регистрацию компьютера.
func (v *N8NVerifier) ResetComputer(
	ctx context.Context,
	fio string,
	computerID int64,
) error {
	if fio == "" || computerID <= 0 {
		return errors.New("некорректные данные для сброса регистрации")
	}

	requestData := employeeResetRequest{
		FIO:        fio,
		ComputerID: computerID,
		Action:     "reset",
	}

	body, err := json.Marshal(requestData)
	if err != nil {
		return fmt.Errorf("ошибка формирования запроса сброса: %w", err)
	}

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		v.webhookURL,
		bytes.NewReader(body),
	)
	if err != nil {
		return fmt.Errorf("ошибка создания запроса сброса: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")

	resp, err := v.client.Do(req)
	if err != nil {
		return fmt.Errorf("ошибка обращения к n8n: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("n8n вернул HTTP %d при сбросе регистрации", resp.StatusCode)
	}

	responseBody, err := io.ReadAll(
		io.LimitReader(resp.Body, maxN8NResponseSize),
	)
	if err != nil {
		return fmt.Errorf("ошибка чтения ответа n8n: %w", err)
	}

	var result employeeResetResponse
	if err := json.Unmarshal(responseBody, &result); err != nil {
		return fmt.Errorf("некорректный ответ n8n: %w", err)
	}

	if result.Found == nil || !*result.Found {
		return errors.New("n8n не подтвердил сотрудника для сброса")
	}

	if result.FIO != fio {
		return errors.New("n8n вернул другое ФИО")
	}

	if result.Action != "reset" {
		return errors.New("n8n не подтвердил действие сброса")
	}

	if result.ComputerID != computerID {
		return errors.New("n8n вернул другой ID компьютера")
	}

	return nil
}
