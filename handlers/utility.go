package handlers

import (
	"encoding/json"
	"net/http"
	"time"
)

func (h *Handlers) Keys(w http.ResponseWriter, r *http.Request) {
	pattern := r.URL.Query().Get("pattern")
	if pattern == "" {
		pattern = "*"
	}
	keys := h.store.Keys(pattern)
	if keys == nil {
		keys = []string{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"keys": keys})
}

func (h *Handlers) TTL(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	ttl := h.store.TTL(key)
	writeJSON(w, http.StatusOK, map[string]int{"ttl": ttl})
}

func (h *Handlers) Expire(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Key string `json:"key"`
		TTL int    `json:"ttl"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
		return
	}
	result := h.store.Expire(req.Key, time.Duration(req.TTL)*time.Second)
	writeJSON(w, http.StatusOK, map[string]bool{"result": result})
}

func (h *Handlers) DBSize(w http.ResponseWriter, r *http.Request) {
	size := h.store.DBSize()
	writeJSON(w, http.StatusOK, map[string]int{"size": size})
}

func (h *Handlers) FlushAll(w http.ResponseWriter, r *http.Request) {
	h.store.FlushAll()
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}
