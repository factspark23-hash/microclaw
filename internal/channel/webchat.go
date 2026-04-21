package channel

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sync"

	"github.com/gorilla/websocket"
)

type EventType string

const (
	EventMessage EventType = "message"
	EventTyping  EventType = "typing"
	EventError   EventType = "error"
	EventPing    EventType = "ping"
	EventPong    EventType = "pong"
)

type Event struct {
	Type    EventType `json:"type"`
	Content string    `json:"content,omitempty"`
	Sender  string    `json:"sender,omitempty"`
	Session string    `json:"session,omitempty"`
	Error   string    `json:"error,omitempty"`
}

type Handler func(sessionKey, message string) (string, error)

type Client struct {
	conn    *websocket.Conn
	session string
	send    chan []byte
}

type WebChat struct {
	mu       sync.RWMutex
	clients  map[*Client]bool
	handler  Handler
	upgrader websocket.Upgrader
}

func NewWebChat(handler Handler) *WebChat {
	return &WebChat{
		clients: make(map[*Client]bool),
		handler: handler,
		upgrader: websocket.Upgrader{
			CheckOrigin: func(r *http.Request) bool { return true },
		},
	}
}

func (w *WebChat) HandleWS(conn *websocket.Conn) {
	client := &Client{
		conn:    conn,
		session: fmt.Sprintf("ws-%p", conn),
		send:    make(chan []byte, 256),
	}

	w.mu.Lock()
	w.clients[client] = true
	w.mu.Unlock()

	// Read pump
	go w.readPump(client)
	// Write pump
	go w.writePump(client)

	// Send welcome
	welcome := Event{Type: EventMessage, Content: "🐾 Connected to microclaw. Send a message to start chatting!", Sender: "system"}
	data, _ := json.Marshal(welcome)
	client.send <- data
}

func (w *WebChat) readPump(client *Client) {
	defer func() {
		w.mu.Lock()
		delete(w.clients, client)
		w.mu.Unlock()
		client.conn.Close()
	}()

	for {
		_, message, err := client.conn.ReadMessage()
		if err != nil {
			break
		}

		var event Event
		if err := json.Unmarshal(message, &event); err != nil {
			continue
		}

		switch event.Type {
		case EventMessage:
			go w.handleMessage(client, event)
		case EventPing:
			pong := Event{Type: EventPong}
			data, _ := json.Marshal(pong)
			client.send <- data
		}
	}
}

func (w *WebChat) handleMessage(client *Client, event Event) {
	// Send typing indicator
	typing := Event{Type: EventTyping, Sender: "assistant"}
	data, _ := json.Marshal(typing)
	client.send <- data

	sessionKey := client.session
	if event.Session != "" {
		sessionKey = event.Session
	}

	response, err := w.handler(sessionKey, event.Content)
	if err != nil {
		errEvent := Event{Type: EventError, Error: err.Error()}
		data, _ := json.Marshal(errEvent)
		client.send <- data
		return
	}

	resp := Event{Type: EventMessage, Content: response, Sender: "assistant"}
	data, _ = json.Marshal(resp)
	client.send <- data
}

func (w *WebChat) writePump(client *Client) {
	for msg := range client.send {
		if err := client.conn.WriteMessage(websocket.TextMessage, msg); err != nil {
			break
		}
	}
}

func (w *WebChat) ClientCount() int {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return len(w.clients)
}
