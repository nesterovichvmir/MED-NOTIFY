package connection

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"med-notify-client/internal/certificate"

	"github.com/gorilla/websocket"
)

type NotificationMessage struct {
	Type      string    `json:"type"`
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	Message   string    `json:"message"`
	CreatedAt time.Time `json:"created_at"`
}

type CounterUpdateMessage struct {
	Type  string `json:"type"`
	Count int    `json:"count"`
}

type AckMessage struct {
	Type string `json:"type"`
	ID   string `json:"id"`
}

func RunWebSocket(
	ctx context.Context,
	serverURL string,
	clientKey string,
	onNotification func(NotificationMessage) error,
	onConnected ...func(),
) error {
	return RunWebSocketWithCounter(
		ctx,
		serverURL,
		clientKey,
		onNotification,
		nil,
		onConnected...,
	)
}

func RunWebSocketWithCounter(
	ctx context.Context,
	serverURL string,
	clientKey string,
	onNotification func(NotificationMessage) error,
	onCounterUpdate func(int),
	onConnected ...func(),
) error {
	if clientKey == "" {
		return fmt.Errorf("ключ клиента не указан")
	}

	if onNotification == nil {
		return fmt.Errorf("обработчик уведомлений не задан")
	}

	u, err := url.Parse(strings.TrimRight(serverURL, "/"))
	if err != nil {
		return fmt.Errorf("некорректный адрес сервера: %w", err)
	}

	if u.Scheme != "https" || u.Hostname() == "" {
		return fmt.Errorf("для подключения требуется HTTPS-адрес сервера")
	}

	u.Scheme = "wss"
	u.Path = "/ws"
	u.RawPath = ""
	u.RawQuery = ""
	u.Fragment = ""

	tlsConfig, err := certificate.TLSConfig()
	if err != nil {
		return fmt.Errorf("не удалось настроить TLS: %w", err)
	}

	header := http.Header{}
	header.Set("Authorization", "Bearer "+clientKey)

	dialer := websocket.Dialer{
		HandshakeTimeout: 10 * time.Second,
		TLSClientConfig:  tlsConfig,
	}

	conn, response, err := dialer.DialContext(ctx, u.String(), header)
	if err != nil {
		if response != nil {
			return fmt.Errorf(
				"ошибка подключения WebSocket: HTTP %d",
				response.StatusCode,
			)
		}

		return fmt.Errorf("не удалось подключиться к серверу: %w", err)
	}

	defer conn.Close()

	if len(onConnected) > 0 && onConnected[0] != nil {
		onConnected[0]()
	}

	conn.SetReadLimit(1024 * 1024)

	const clientPongWait = 70 * time.Second

	if err := conn.SetReadDeadline(time.Now().Add(clientPongWait)); err != nil {
		return fmt.Errorf("failed to set WebSocket read deadline: %w", err)
	}

	conn.SetPongHandler(func(string) error {
		return conn.SetReadDeadline(time.Now().Add(clientPongWait))
	})

	stopClose := context.AfterFunc(ctx, func() {
		_ = conn.Close()
	})
	defer stopClose()

	workerCtx, stopWorker := context.WithCancel(ctx)
	defer stopWorker()

	notifications := make(chan NotificationMessage, 1)
	workerErr := make(chan error, 1)

	go func() {
		for {
			select {
			case <-workerCtx.Done():
				return

			case notification, ok := <-notifications:
				if !ok {
					return
				}

				if err := onNotification(notification); err != nil {
					continue
				}

				ack := AckMessage{
					Type: "ack",
					ID:   notification.ID,
				}

				if err := conn.SetWriteDeadline(time.Now().Add(10 * time.Second)); err != nil {
					select {
					case workerErr <- fmt.Errorf("failed to set acknowledgement write deadline: %w", err):
					default:
					}
					_ = conn.Close()
					return
				}

				if err := conn.WriteJSON(ack); err != nil {
					select {
					case workerErr <- fmt.Errorf("failed to send acknowledgement: %w", err):
					default:
					}
					_ = conn.Close()
					return
				}
			}
		}
	}()

	for {
		select {
		case err := <-workerErr:
			return err
		default:
		}

		_, data, err := conn.ReadMessage()
		if err != nil {
			select {
			case workerErr := <-workerErr:
				return workerErr
			default:
			}

			if ctx.Err() != nil {
				return ctx.Err()
			}

			return fmt.Errorf("connection to server interrupted: %w", err)
		}

		var envelope struct {
			Type string `json:"type"`
		}

		if err := json.Unmarshal(data, &envelope); err != nil {
			continue
		}

		switch envelope.Type {
		case "notification":
			var notification NotificationMessage

			if err := json.Unmarshal(data, &notification); err != nil {
				continue
			}

			if notification.ID == "" {
				continue
			}

			select {
			case notifications <- notification:
			case err := <-workerErr:
				return err
			case <-ctx.Done():
				return ctx.Err()
			}

		case "counter_update":
			var update CounterUpdateMessage

			if err := json.Unmarshal(data, &update); err != nil {
				continue
			}

			if update.Count < 0 {
				continue
			}

			if onCounterUpdate != nil {
				onCounterUpdate(update.Count)
			}
		}
	}
}
