package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"time"
)

const notificationAckTimeout = 10 * time.Second

type NotifyRequest struct {
	ComputerID int64  `json:"computer_id"`
	Title      string `json:"title"`
	Message    string `json:"message"`
}

type NotifyResponse struct {
	Success bool   `json:"success"`
	Status  string `json:"status"`
	ID      string `json:"id,omitempty"`
}

type NotificationHandler struct {
	manager *ConnectionManager
}

func NewNotificationHandler(manager *ConnectionManager) *NotificationHandler {
	return &NotificationHandler{
		manager: manager,
	}
}

func (h *NotificationHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")

	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		json.NewEncoder(w).Encode(NotifyResponse{
			Success: false,
			Status:  "method_not_allowed",
		})
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 16*1024)

	var request NotifyRequest

	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(&request); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(NotifyResponse{
			Success: false,
			Status:  "invalid_request",
		})
		return
	}

	if request.ComputerID <= 0 || request.Title == "" || request.Message == "" {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(NotifyResponse{
			Success: false,
			Status:  "invalid_request",
		})
		return
	}

	client, ok := h.manager.Get(request.ComputerID)
	if !ok {
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(NotifyResponse{
			Success: false,
			Status:  "client_offline",
		})
		return
	}

	id, err := generateNotificationID()
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		json.NewEncoder(w).Encode(NotifyResponse{
			Success: false,
			Status:  "internal_error",
		})
		return
	}

	ack := client.AddPending(id)
	defer client.RemovePending(id)

	notification := NotificationMessage{
		Type:      "notification",
		ID:        id,
		Title:     request.Title,
		Message:   request.Message,
		CreatedAt: time.Now(),
	}

	if err := client.Send(notification); err != nil {
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(NotifyResponse{
			Success: false,
			Status:  "send_failed",
			ID:      id,
		})
		return
	}

	select {
	case <-ack:
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(NotifyResponse{
			Success: true,
			Status:  "delivered",
			ID:      id,
		})

	case <-time.After(notificationAckTimeout):
		w.WriteHeader(http.StatusOK)
		json.NewEncoder(w).Encode(NotifyResponse{
			Success: false,
			Status:  "ack_timeout",
			ID:      id,
		})
	}
}

func generateNotificationID() (string, error) {
	var data [16]byte

	if _, err := rand.Read(data[:]); err != nil {
		return "", errors.New("не удалось создать ID уведомления")
	}

	return hex.EncodeToString(data[:]), nil
}
