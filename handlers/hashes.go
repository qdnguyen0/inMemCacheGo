package handlers

import (
	"encoding/json"
	"net/http"
)

func (h *Handlers) HSet(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Key    string            `json:"key"`
		Fields map[string]string `json:"fields"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Key == "" || req.Fields == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
		return
	}
	added := h.store.HSet(req.Key, req.Fields)
	writeJSON(w, http.StatusOK, map[string]int{"added": added})
}

func (h *Handlers) HGet(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	field := r.PathValue("field")
	val, ok := h.store.HGet(key, field)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"value": val})
}

func (h *Handlers) HGetAll(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	fields, ok := h.store.HGetAll(key)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"fields": fields})
}

func (h *Handlers) HDel(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	field := r.PathValue("field")
	deleted := h.store.HDel(key, field)
	writeJSON(w, http.StatusOK, map[string]bool{"deleted": deleted})
}
