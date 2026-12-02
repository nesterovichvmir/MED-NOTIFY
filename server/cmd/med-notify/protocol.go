package main

import "time"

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
