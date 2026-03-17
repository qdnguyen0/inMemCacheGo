package handlers

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/qdnguyen/inmemcache/store"
)

type Handlers struct {
	store *store.Store
}

func NewHandlers(s *store.Store) *Handlers {
	return &Handlers{store: s}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func (h *Handlers) Set(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Key   string `json:"key"`
		Value string `json:"value"`
		TTL   int    `json:"ttl"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Key == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
		return
	}
	var ttl *time.Duration
	if req.TTL > 0 {
		d := time.Duration(req.TTL) * time.Second
		ttl = &d
	}
	h.store.Set(req.Key, req.Value, ttl)
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handlers) Get(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	val, ok := h.store.Get(key)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"value": val})
}

func (h *Handlers) Del(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	deleted := h.store.Del(key)
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": deleted})
}

func (h *Handlers) MSet(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Pairs map[string]string `json:"pairs"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Pairs == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
		return
	}
	h.store.MSet(req.Pairs)
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handlers) MGet(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Keys []string `json:"keys"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Keys == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
		return
	}
	values := h.store.MGet(req.Keys)
	writeJSON(w, http.StatusOK, map[string]any{"values": values})
}
