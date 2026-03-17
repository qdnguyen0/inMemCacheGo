package store

import (
	"path/filepath"
	"sort"
	"sync"
	"time"
)

type ValueType int

const (
	TypeString ValueType = iota
	TypeHash
	TypeSortedSet
)

type Entry struct {
	Type      ValueType
	Value     string            // for string type
	Hash      map[string]string // for hash type
	SortedSet *SortedSet        // for sorted set type
	ExpiresAt *time.Time        // nil means no expiry
}

func (e *Entry) IsExpired() bool {
	if e.ExpiresAt == nil {
		return false
	}
	return time.Now().After(*e.ExpiresAt)
}

type Store struct {
	mu   sync.RWMutex
	data map[string]*Entry
}

func New() *Store {
	return &Store{
		data: make(map[string]*Entry),
	}
}

// StartCleanup starts a background goroutine that purges expired keys.
func (s *Store) StartCleanup(interval time.Duration) chan struct{} {
	stop := make(chan struct{})
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				s.cleanup()
			case <-stop:
				return
			}
		}
	}()
	return stop
}

func (s *Store) cleanup() {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	for k, e := range s.data {
		if e.ExpiresAt != nil && now.After(*e.ExpiresAt) {
			delete(s.data, k)
		}
	}
}

// --- String operations ---

func (s *Store) Set(key, value string, ttl *time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry := &Entry{Type: TypeString, Value: value}
	if ttl != nil {
		exp := time.Now().Add(*ttl)
		entry.ExpiresAt = &exp
	}
	s.data[key] = entry
}

func (s *Store) Get(key string) (string, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	e, ok := s.data[key]
	if !ok || e.IsExpired() || e.Type != TypeString {
		return "", false
	}
	return e.Value, true
}

func (s *Store) Del(key string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.data[key]
	if !ok {
		return false
	}
	delete(s.data, key)
	return true
}

func (s *Store) MSet(pairs map[string]string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for k, v := range pairs {
		s.data[k] = &Entry{Type: TypeString, Value: v}
	}
}

func (s *Store) MGet(keys []string) map[string]*string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	result := make(map[string]*string, len(keys))
	for _, k := range keys {
		e, ok := s.data[k]
		if ok && !e.IsExpired() && e.Type == TypeString {
			v := e.Value
			result[k] = &v
		} else {
			result[k] = nil
		}
	}
	return result
}

// --- Hash operations ---

func (s *Store) HSet(key string, fields map[string]string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.data[key]
	if !ok || e.IsExpired() || e.Type != TypeHash {
		e = &Entry{Type: TypeHash, Hash: make(map[string]string)}
		s.data[key] = e
	}
	added := 0
	for f, v := range fields {
		if _, exists := e.Hash[f]; !exists {
			added++
		}
		e.Hash[f] = v
	}
	return added
}

func (s *Store) HGet(key, field string) (string, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	e, ok := s.data[key]
	if !ok || e.IsExpired() || e.Type != TypeHash {
		return "", false
	}
	v, ok := e.Hash[field]
	return v, ok
}

func (s *Store) HGetAll(key string) (map[string]string, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	e, ok := s.data[key]
	if !ok || e.IsExpired() || e.Type != TypeHash {
		return nil, false
	}
	result := make(map[string]string, len(e.Hash))
	for k, v := range e.Hash {
		result[k] = v
	}
	return result, true
}

func (s *Store) HDel(key, field string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.data[key]
	if !ok || e.IsExpired() || e.Type != TypeHash {
		return false
	}
	_, ok = e.Hash[field]
	if ok {
		delete(e.Hash, field)
		if len(e.Hash) == 0 {
			delete(s.data, key)
		}
	}
	return ok
}

// --- Sorted set operations ---

func (s *Store) ZAdd(key string, members map[string]float64) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.data[key]
	if !ok || e.IsExpired() || e.Type != TypeSortedSet {
		e = &Entry{Type: TypeSortedSet, SortedSet: NewSortedSet()}
		s.data[key] = e
	}
	added := 0
	for member, score := range members {
		if e.SortedSet.Add(member, score) {
			added++
		}
	}
	return added
}

func (s *Store) ZRange(key string, start, stop int, withScores bool) ([]ScoredMember, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	e, ok := s.data[key]
	if !ok || e.IsExpired() || e.Type != TypeSortedSet {
		return nil, false
	}
	return e.SortedSet.Range(start, stop, withScores), true
}

func (s *Store) ZScore(key, member string) (float64, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	e, ok := s.data[key]
	if !ok || e.IsExpired() || e.Type != TypeSortedSet {
		return 0, false
	}
	return e.SortedSet.Score(member)
}

func (s *Store) ZRem(key string, members []string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.data[key]
	if !ok || e.IsExpired() || e.Type != TypeSortedSet {
		return 0
	}
	removed := 0
	for _, m := range members {
		if e.SortedSet.Remove(m) {
			removed++
		}
	}
	if e.SortedSet.Len() == 0 {
		delete(s.data, key)
	}
	return removed
}

func (s *Store) ZRangeByScore(key string, min, max float64, withScores bool) ([]ScoredMember, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	e, ok := s.data[key]
	if !ok || e.IsExpired() || e.Type != TypeSortedSet {
		return nil, false
	}
	return e.SortedSet.RangeByScore(min, max, withScores), true
}

// --- Utility operations ---

func (s *Store) Keys(pattern string) []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var keys []string
	for k, e := range s.data {
		if e.IsExpired() {
			continue
		}
		matched, err := filepath.Match(pattern, k)
		if err == nil && matched {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	return keys
}

func (s *Store) TTL(key string) int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	e, ok := s.data[key]
	if !ok || e.IsExpired() {
		return -2
	}
	if e.ExpiresAt == nil {
		return -1
	}
	remaining := time.Until(*e.ExpiresAt).Seconds()
	if remaining <= 0 {
		return -2
	}
	return int(remaining)
}

func (s *Store) Expire(key string, ttl time.Duration) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.data[key]
	if !ok || e.IsExpired() {
		return false
	}
	exp := time.Now().Add(ttl)
	e.ExpiresAt = &exp
	return true
}

func (s *Store) DBSize() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	count := 0
	for _, e := range s.data {
		if !e.IsExpired() {
			count++
		}
	}
	return count
}

func (s *Store) FlushAll() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.data = make(map[string]*Entry)
}
