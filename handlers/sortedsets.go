package handlers

import (
	"encoding/json"
	"math"
	"net/http"
	"strconv"

	"github.com/qdnguyen/inmemcache/store"
)

func (h *Handlers) ZAdd(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Key     string             `json:"key"`
		Members map[string]float64 `json:"members"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Key == "" || req.Members == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
		return
	}
	added := h.store.ZAdd(req.Key, req.Members)
	writeJSON(w, http.StatusOK, map[string]int{"added": added})
}

func (h *Handlers) ZRange(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	q := r.URL.Query()

	start := 0
	if s := q.Get("start"); s != "" {
		if v, err := strconv.Atoi(s); err == nil {
			start = v
		}
	}

	stop := -1
	if s := q.Get("stop"); s != "" {
		if v, err := strconv.Atoi(s); err == nil {
			stop = v
		}
	}

	withScores := q.Get("withscores") == "true"

	members, _ := h.store.ZRange(key, start, stop, withScores)
	if members == nil {
		members = []store.ScoredMember{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"members": members})
}

func (h *Handlers) ZScore(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	member := r.PathValue("member")

	score, ok := h.store.ZScore(key, member)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]float64{"score": score})
}

func (h *Handlers) ZRem(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Key     string   `json:"key"`
		Members []string `json:"members"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Key == "" || req.Members == nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
		return
	}
	removed := h.store.ZRem(req.Key, req.Members)
	writeJSON(w, http.StatusOK, map[string]int{"removed": removed})
}

func (h *Handlers) ZRangeByScore(w http.ResponseWriter, r *http.Request) {
	key := r.PathValue("key")
	q := r.URL.Query()

	min := -math.MaxFloat64
	if s := q.Get("min"); s != "" {
		if v, err := strconv.ParseFloat(s, 64); err == nil {
			min = v
		}
	}

	max := math.MaxFloat64
	if s := q.Get("max"); s != "" {
		if v, err := strconv.ParseFloat(s, 64); err == nil {
			max = v
		}
	}

	withScores := q.Get("withscores") == "true"

	members, _ := h.store.ZRangeByScore(key, min, max, withScores)
	if members == nil {
		members = []store.ScoredMember{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"members": members})
}
