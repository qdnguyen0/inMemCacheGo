package handlers

import (
	"encoding/json"
	"net/http"
	"sync"

	"github.com/gorilla/websocket"
)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

type PubSub struct {
	mu          sync.RWMutex
	subscribers map[string]map[chan string]struct{}
}

func NewPubSub() *PubSub {
	return &PubSub{
		subscribers: make(map[string]map[chan string]struct{}),
	}
}

func (ps *PubSub) subscribe(channel string) chan string {
	ch := make(chan string, 16)
	ps.mu.Lock()
	if _, ok := ps.subscribers[channel]; !ok {
		ps.subscribers[channel] = make(map[chan string]struct{})
	}
	ps.subscribers[channel][ch] = struct{}{}
	ps.mu.Unlock()
	return ch
}

func (ps *PubSub) unsubscribe(channel string, ch chan string) {
	ps.mu.Lock()
	if subs, ok := ps.subscribers[channel]; ok {
		delete(subs, ch)
		if len(subs) == 0 {
			delete(ps.subscribers, channel)
		}
	}
	ps.mu.Unlock()
	close(ch)
}

func (ps *PubSub) Subscribe(w http.ResponseWriter, r *http.Request) {
	channel := r.PathValue("channel")

	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}

	ch := ps.subscribe(channel)
	done := make(chan struct{})

	// Read pump: detect client disconnect
	go func() {
		defer close(done)
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}()

	// Write pump: forward messages to WebSocket
	go func() {
		defer func() {
			ps.unsubscribe(channel, ch)
			conn.Close()
		}()
		for {
			select {
			case msg, ok := <-ch:
				if !ok {
					return
				}
				if err := conn.WriteMessage(websocket.TextMessage, []byte(msg)); err != nil {
					return
				}
			case <-done:
				return
			}
		}
	}()
}

func (ps *PubSub) Publish(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Channel string `json:"channel"`
		Message string `json:"message"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		http.Error(w, "invalid JSON", http.StatusBadRequest)
		return
	}

	ps.mu.RLock()
	subs := ps.subscribers[body.Channel]
	receivers := len(subs)
	for ch := range subs {
		select {
		case ch <- body.Message:
		default:
		}
	}
	ps.mu.RUnlock()

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]int{"receivers": receivers})
}
