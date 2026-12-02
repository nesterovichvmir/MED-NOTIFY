package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"strings"
)

const (
	maxCounterRequestSize = 64 * 1024
	maxCounterUpdates     = 5000
)

type CounterUpdateRequest struct {
	Updates []CounterUpdate `json:"updates"`
}

type CounterUpdateResponse struct {
	Success    bool   `json:"success"`
	Status     string `json:"status"`
	Updated    int    `json:"updated"`
	Sent       int    `json:"sent"`
	Offline    int    `json:"offline"`
	SendFailed int    `json:"send_failed"`
}

type CounterHandler struct {
	db      *sql.DB
	manager *ConnectionManager
	token   string
}

func NewCounterHandler(
	db *sql.DB,
	manager *ConnectionManager,
	token string,
) *CounterHandler {
	return &CounterHandler{
		db:      db,
		manager: manager,
		token:   token,
	}
}

func (h *CounterHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")

	if r.Method != http.MethodPost {
		writeCounterResponse(w, http.StatusMethodNotAllowed, CounterUpdateResponse{
			Success: false,
			Status:  "method_not_allowed",
		})
		return
	}

	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	auth = strings.TrimPrefix(auth, "Bearer ")

	if h.token == "" || auth != h.token {
		writeCounterResponse(w, http.StatusUnauthorized, CounterUpdateResponse{
			Success: false,
			Status:  "unauthorized",
		})
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxCounterRequestSize)

	var request CounterUpdateRequest

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(&request); err != nil {
		writeCounterResponse(w, http.StatusBadRequest, CounterUpdateResponse{
			Success: false,
			Status:  "invalid_request",
		})
		return
	}

	var extra interface{}
	if err := decoder.Decode(&extra); err != io.EOF {
		writeCounterResponse(w, http.StatusBadRequest, CounterUpdateResponse{
			Success: false,
			Status:  "invalid_request",
		})
		return
	}

	if len(request.Updates) == 0 || len(request.Updates) > maxCounterUpdates {
		writeCounterResponse(w, http.StatusBadRequest, CounterUpdateResponse{
			Success: false,
			Status:  "invalid_updates_count",
		})
		return
	}

	seen := make(map[int64]struct{}, len(request.Updates))

	for _, update := range request.Updates {
		if update.ComputerID <= 0 || update.Count < 0 {
			writeCounterResponse(w, http.StatusBadRequest, CounterUpdateResponse{
				Success: false,
				Status:  "invalid_update",
			})
			return
		}

		if _, exists := seen[update.ComputerID]; exists {
			writeCounterResponse(w, http.StatusBadRequest, CounterUpdateResponse{
				Success: false,
				Status:  "duplicate_computer_id",
			})
			return
		}

		seen[update.ComputerID] = struct{}{}
	}

	// Сначала атомарно сохраняем весь пакет.
	// При ошибке ни один счётчик не должен обновиться.
	if err := UpdateCountersBatch(r.Context(), h.db, request.Updates); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			writeCounterResponse(w, http.StatusBadRequest, CounterUpdateResponse{
				Success: false,
				Status:  "inactive_or_unknown_computer",
			})
			return
		}

		log.Printf("Ошибка сохранения пакета счётчиков: %v", err)

		writeCounterResponse(w, http.StatusInternalServerError, CounterUpdateResponse{
			Success: false,
			Status:  "database_error",
		})
		return
	}

	response := CounterUpdateResponse{
		Success: true,
		Status:  "updated",
		Updated: len(request.Updates),
	}

	// Отправляем обновлённые значения подключённым компьютерам.
	// Если компьютер отключён, значение останется в SQLite
	// и будет отправлено при следующем подключении.
	for _, update := range request.Updates {
		client, ok := h.manager.Get(update.ComputerID)
		if !ok {
			response.Offline++
			continue
		}

		message := CounterUpdateMessage{
			Type:  "counter_update",
			Count: update.Count,
		}

		if err := client.Send(message); err != nil {
			response.SendFailed++
			log.Printf(
				"Не удалось отправить счётчик компьютеру %d: %v",
				update.ComputerID,
				err,
			)
			continue
		}

		response.Sent++
	}

	writeCounterResponse(w, http.StatusOK, response)
}

func writeCounterResponse(
	w http.ResponseWriter,
	statusCode int,
	response CounterUpdateResponse,
) {
	w.WriteHeader(statusCode)
	_ = json.NewEncoder(w).Encode(response)
}
