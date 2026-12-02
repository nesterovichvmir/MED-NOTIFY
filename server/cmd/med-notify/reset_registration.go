package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"
)

type employeeResetter interface {
	ResetComputer(context.Context, string, int64) error
}

type resetRegistrationResponse struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
}

func resetRegistrationHandler(
	db *sql.DB,
	verifier employeeResetter,
	manager *ConnectionManager,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			writeResetJSON(w, http.StatusMethodNotAllowed, false,
				"Разрешён только метод POST")
			return
		}

		auth := strings.TrimSpace(r.Header.Get("Authorization"))
		if !strings.HasPrefix(auth, "Bearer ") {
			writeResetJSON(w, http.StatusUnauthorized, false,
				"Не указан ключ компьютера")
			return
		}

		clientKey := strings.TrimSpace(strings.TrimPrefix(auth, "Bearer "))
		if clientKey == "" {
			writeResetJSON(w, http.StatusUnauthorized, false,
				"Не указан ключ компьютера")
			return
		}

		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()

		computerID, valid, err := ValidateClientKey(ctx, db, clientKey)
		if err != nil {
			log.Printf("RESET: ошибка проверки ключа: %v", err)
			writeResetJSON(w, http.StatusInternalServerError, false,
				"Не удалось проверить регистрацию")
			return
		}

		if !valid {
			writeResetJSON(w, http.StatusUnauthorized, false,
				"Недействительный ключ компьютера")
			return
		}

		var fio string
		err = db.QueryRowContext(ctx, `
			SELECT fio
			FROM computers
			WHERE id = ? AND is_active = 1
		`, computerID).Scan(&fio)

		if errors.Is(err, sql.ErrNoRows) {
			writeResetJSON(w, http.StatusUnauthorized, false,
				"Регистрация компьютера не найдена")
			return
		}

		if err != nil {
			log.Printf("RESET: ошибка получения ФИО компьютера %d: %v",
				computerID, err)
			writeResetJSON(w, http.StatusInternalServerError, false,
				"Не удалось получить данные регистрации")
			return
		}

		if err := verifier.ResetComputer(ctx, fio, computerID); err != nil {
			log.Printf("RESET: n8n не очистил регистрацию компьютера %d: %v",
				computerID, err)
			writeResetJSON(w, http.StatusServiceUnavailable, false,
				"Не удалось сбросить регистрацию. Попробуйте позже")
			return
		}

		if err := DeleteComputer(ctx, db, computerID); err != nil {
			log.Printf("RESET: ошибка удаления компьютера %d: %v",
				computerID, err)
			writeResetJSON(w, http.StatusInternalServerError, false,
				"Не удалось завершить сброс регистрации")
			return
		}

		if client, ok := manager.Get(computerID); ok {
			client.writeMu.Lock()
			_ = client.Conn.Close()
			client.writeMu.Unlock()
		}

		log.Printf("RESET: регистрация компьютера %d (%s) сброшена",
			computerID, fio)

		writeResetJSON(w, http.StatusOK, true,
			"Регистрация компьютера успешно сброшена")
	}
}

func writeResetJSON(
	w http.ResponseWriter,
	status int,
	success bool,
	message string,
) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(resetRegistrationResponse{
		Success: success,
		Message: message,
	})
}
