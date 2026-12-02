package main

import (
	"context"
	"crypto/subtle"
	"crypto/tls"
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/gorilla/websocket"
)

const (
	listenAddress = ":8765"
	pingInterval  = 25 * time.Second
	pongWait      = 60 * time.Second
	writeWait     = 10 * time.Second
	maxMessage    = 4096
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  4096,
	WriteBufferSize: 4096,
	CheckOrigin: func(r *http.Request) bool {
		// Разрешаем подключения нативных клиентов без браузерного Origin.
		return r.Header.Get("Origin") == ""
	},
}

func main() {
	wsCtx, wsCancel := context.WithCancel(context.Background())
	defer wsCancel()

	var wsWG sync.WaitGroup
	var wsMu sync.Mutex
	shuttingDown := false

	n8nURL := os.Getenv("MED_NOTIFY_N8N_URL")
	if n8nURL == "" {
		log.Fatal("MED_NOTIFY_N8N_URL не задан")
	}

	n8nTimeoutValue := os.Getenv("MED_NOTIFY_N8N_TIMEOUT")
	if n8nTimeoutValue == "" {
		log.Fatal("MED_NOTIFY_N8N_TIMEOUT не задан")
	}

	n8nTimeout, err := time.ParseDuration(n8nTimeoutValue)
	if err != nil {
		log.Fatalf("Некорректный MED_NOTIFY_N8N_TIMEOUT: %v", err)
	}

	n8nVerifier, err := NewN8NVerifier(n8nURL, n8nTimeout)
	if err != nil {
		log.Fatalf("Не удалось настроить проверку сотрудников через n8n: %v", err)
	}

	token := os.Getenv("MED_NOTIFY_TEST_TOKEN")
	if token == "" {
		log.Fatal("MED_NOTIFY_TEST_TOKEN не задан")
	}

	counterToken := os.Getenv("MED_NOTIFY_COUNTER_TOKEN")
	if counterToken == "" {
		log.Fatal("MED_NOTIFY_COUNTER_TOKEN не задан")
	}

	db, err := openDatabase(context.Background())
	if err != nil {
		log.Fatalf("Не удалось подключить базу данных: %v", err)
	}
	defer db.Close()

	log.Println("База данных SQLite подключена")

	if err := InitDatabaseSchema(context.Background(), db); err != nil {
		log.Fatalf("Не удалось инициализировать схему базы данных: %v", err)
	}

	if err := InitCounterStorage(context.Background(), db); err != nil {
		log.Fatalf("Не удалось инициализировать хранилище счётчиков: %v", err)
	}

	log.Println("Хранилище счётчиков готово")

	manager := NewConnectionManager()

	mux := http.NewServeMux()
	mux.Handle("/notify", NewNotificationHandler(manager))
	mux.Handle("/counter/update", NewCounterHandler(db, manager, counterToken))
	mux.HandleFunc("/register", registrationHandler(db, n8nVerifier, manager))
	mux.HandleFunc("/reset-registration", resetRegistrationHandler(db, n8nVerifier, manager))
	mux.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {
		wsMu.Lock()
		if shuttingDown {
			wsMu.Unlock()
			http.Error(w, "Server shutting down", http.StatusServiceUnavailable)
			return
		}

		wsWG.Add(1)
		wsMu.Unlock()

		defer wsWG.Done()
		handleWebSocket(w, r, token, db, wsCtx, manager)
	})

	server := &http.Server{
		Addr:              listenAddress,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
		TLSConfig: &tls.Config{
			MinVersion: tls.VersionTLS12,
		},
	}

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		log.Printf("WSS сервер запускается на всех сетевых интерфейсах, порт %s", "8765")

		err := server.ListenAndServeTLS(
			"/opt/med-notify/certs/server.crt",
			"/opt/med-notify/certs/server.key",
		)

		if err != nil && err != http.ErrServerClosed {
			log.Fatalf("Ошибка запуска сервера: %v", err)
		}
	}()

	<-stop

	log.Println("Получен сигнал остановки")

	wsMu.Lock()
	shuttingDown = true
	wsMu.Unlock()

	wsCancel()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := server.Shutdown(ctx); err != nil {
		log.Printf("Ошибка завершения сервера: %v", err)
	}

	wsWG.Wait()
	log.Println("Все WebSocket-соединения завершены")

	log.Println("WSS сервер остановлен")
}

func handleWebSocket(
	w http.ResponseWriter,
	r *http.Request,
	token string,
	db *sql.DB,
	wsCtx context.Context,
	manager *ConnectionManager,
) {
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	auth = strings.TrimPrefix(auth, "Bearer ")

	// Временный общий токен сохраняется для тестирования.
	isTestToken := subtle.ConstantTimeCompare(
		[]byte(auth),
		[]byte(token),
	) == 1

	var computerID int64
	var clientConnection *ClientConnection

	// Если это не тестовый токен, проверяем индивидуальный ключ компьютера.
	if !isTestToken {
		id, valid, err := ValidateClientKey(r.Context(), db, auth)
		if err != nil {
			log.Printf("Ошибка проверки ключа компьютера: %v", err)
			http.Error(w, "Internal Server Error", http.StatusInternalServerError)
			return
		}

		if !valid {
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			log.Printf("Отклонено подключение с неверным ключом: %s", r.RemoteAddr)
			return
		}

		computerID = id
	}

	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		log.Printf("Ошибка WebSocket подключения: %v", err)
		return
	}
	defer conn.Close()

	// Обновляем время подключения только для зарегистрированного компьютера.
	if computerID > 0 {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		err := UpdateLastSeen(ctx, db, computerID)
		cancel()

		if err != nil {
			log.Printf(
				"Не удалось обновить время подключения компьютера %d: %v",
				computerID,
				err,
			)
			return
		}

		clientConnection = &ClientConnection{
			ComputerID: computerID,
			Conn:       conn,
		}

		manager.Add(clientConnection)
		defer manager.Remove(clientConnection)

		log.Printf("Зарегистрированный компьютер подключён, ID: %d", computerID)

		// Отправляем последнее сохранённое значение счётчика.
		ctx, cancel = context.WithTimeout(r.Context(), 5*time.Second)
		counter, err := GetCounter(ctx, db, computerID)
		cancel()

		if err != nil {
			log.Printf(
				"Не удалось получить счётчик компьютера %d: %v",
				computerID,
				err,
			)
			return
		}

		err = clientConnection.Send(CounterUpdateMessage{
			Type:  "counter_update",
			Count: counter,
		})
		if err != nil {
			log.Printf(
				"Не удалось отправить счётчик компьютеру %d: %v",
				computerID,
				err,
			)
			return
		}

		log.Printf(
			"Начальный счётчик отправлен компьютеру %d: %d",
			computerID,
			counter,
		)
	} else {
		log.Printf("Подключён тестовый клиент: %s", r.RemoteAddr)
	}

	conn.SetReadLimit(maxMessage)
	_ = conn.SetReadDeadline(time.Now().Add(pongWait))

	conn.SetPongHandler(func(string) error {
		return conn.SetReadDeadline(time.Now().Add(pongWait))
	})

	ticker := time.NewTicker(pingInterval)
	defer ticker.Stop()

	done := make(chan struct{})

	go func() {
		defer close(done)

		for {
			_, message, err := conn.ReadMessage()
			if err != nil {
				return
			}

			if clientConnection != nil {
				var ack AckMessage
				if json.Unmarshal(message, &ack) == nil &&
					ack.Type == "ack" && ack.ID != "" {
					clientConnection.ConfirmPending(ack.ID)
				}
			}
		}
	}()

	// При выходе из обработчика закрываем соединение и дожидаемся читателя.
	defer func() {
		_ = conn.Close()
		<-done
	}()

	for {
		select {
		case <-done:
			log.Printf("Клиент отключён: %s", r.RemoteAddr)
			return

		case <-wsCtx.Done():
			log.Printf(
				"Закрываем WebSocket клиента %s: остановка сервера",
				r.RemoteAddr,
			)

			closeMessage := websocket.FormatCloseMessage(
				websocket.CloseGoingAway,
				"Server shutting down",
			)

			_ = conn.WriteControl(
				websocket.CloseMessage,
				closeMessage,
				time.Now().Add(writeWait),
			)

			_ = conn.Close()
			<-done
			return

		case <-ticker.C:
			if clientConnection != nil {
				clientConnection.writeMu.Lock()
			}

			_ = conn.SetWriteDeadline(time.Now().Add(writeWait))
			err := conn.WriteMessage(websocket.PingMessage, nil)

			if clientConnection != nil {
				clientConnection.writeMu.Unlock()
			}

			if err != nil {
				log.Printf("Ошибка Ping для %s: %v", r.RemoteAddr, err)
				return
			}
		}
	}
}
