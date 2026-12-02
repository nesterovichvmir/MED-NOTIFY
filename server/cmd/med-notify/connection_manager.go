package main

import (
	"sync"

	"github.com/gorilla/websocket"
)

// ClientConnection — активное соединение зарегистрированного компьютера.
type ClientConnection struct {
	ComputerID int64
	Conn       *websocket.Conn

	writeMu sync.Mutex

	pendingMu sync.Mutex
	pending   map[string]chan struct{}
}

// ConnectionManager — хранилище активных подключений.
type ConnectionManager struct {
	mu      sync.RWMutex
	clients map[int64]*ClientConnection
}

func NewConnectionManager() *ConnectionManager {
	return &ConnectionManager{
		clients: make(map[int64]*ClientConnection),
	}
}

// Add регистрирует подключение компьютера.
// При повторном подключении заменяет предыдущее.
func (m *ConnectionManager) Add(client *ClientConnection) {
	m.mu.Lock()
	old := m.clients[client.ComputerID]
	m.clients[client.ComputerID] = client
	m.mu.Unlock()

	if old != nil && old != client {
		old.writeMu.Lock()
		_ = old.Conn.Close()
		old.writeMu.Unlock()
	}
}

// Remove удаляет подключение, только если оно всё ещё является текущим.
func (m *ConnectionManager) Remove(client *ClientConnection) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.clients[client.ComputerID] == client {
		delete(m.clients, client.ComputerID)
	}
}

// Get возвращает активное подключение компьютера.
func (m *ConnectionManager) Get(computerID int64) (*ClientConnection, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	client, ok := m.clients[computerID]
	return client, ok
}

// Send отправляет сообщение через WebSocket.
func (c *ClientConnection) Send(message interface{}) error {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()

	return c.Conn.WriteJSON(message)
}

// AddPending регистрирует ожидание подтверждения уведомления.
func (c *ClientConnection) AddPending(id string) chan struct{} {
	ch := make(chan struct{}, 1)

	c.pendingMu.Lock()
	if c.pending == nil {
		c.pending = make(map[string]chan struct{})
	}
	c.pending[id] = ch
	c.pendingMu.Unlock()

	return ch
}

// ConfirmPending передаёт подтверждение ожидающему запросу.
func (c *ClientConnection) ConfirmPending(id string) {
	c.pendingMu.Lock()
	ch, ok := c.pending[id]
	c.pendingMu.Unlock()

	if ok {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

// RemovePending удаляет ожидание подтверждения.
func (c *ClientConnection) RemovePending(id string) {
	c.pendingMu.Lock()
	delete(c.pending, id)
	c.pendingMu.Unlock()
}
