package main

import (
	"log"
	"net/http"
	"time"

	"github.com/qdnguyen/inmemcache/handlers"
	"github.com/qdnguyen/inmemcache/store"
)

func NewServer(s *store.Store) *http.ServeMux {
	h := handlers.NewHandlers(s)
	ps := handlers.NewPubSub()

	mux := http.NewServeMux()

	// String routes
	mux.HandleFunc("POST /set", h.Set)
	mux.HandleFunc("GET /get/{key}", h.Get)
	mux.HandleFunc("DELETE /del/{key}", h.Del)
	mux.HandleFunc("POST /mset", h.MSet)
	mux.HandleFunc("POST /mget", h.MGet)

	// Hash routes
	mux.HandleFunc("POST /hset", h.HSet)
	mux.HandleFunc("GET /hget/{key}/{field}", h.HGet)
	mux.HandleFunc("GET /hgetall/{key}", h.HGetAll)
	mux.HandleFunc("DELETE /hdel/{key}/{field}", h.HDel)

	// Sorted set routes
	mux.HandleFunc("POST /zadd", h.ZAdd)
	mux.HandleFunc("GET /zrange/{key}", h.ZRange)
	mux.HandleFunc("GET /zscore/{key}/{member}", h.ZScore)
	mux.HandleFunc("POST /zrem", h.ZRem)
	mux.HandleFunc("GET /zrangebyscore/{key}", h.ZRangeByScore)

	// PubSub routes
	mux.HandleFunc("GET /subscribe/{channel}", ps.Subscribe)
	mux.HandleFunc("POST /publish", ps.Publish)

	// Utility routes
	mux.HandleFunc("GET /keys", h.Keys)
	mux.HandleFunc("GET /ttl/{key}", h.TTL)
	mux.HandleFunc("POST /expire", h.Expire)
	mux.HandleFunc("GET /dbsize", h.DBSize)
	mux.HandleFunc("POST /flushall", h.FlushAll)

	return mux
}

func main() {
	s := store.New()
	s.StartCleanup(1 * time.Second)

	mux := NewServer(s)

	log.Println("Starting server on :8080")
	if err := http.ListenAndServe(":8080", mux); err != nil {
		log.Fatal(err)
	}
}
