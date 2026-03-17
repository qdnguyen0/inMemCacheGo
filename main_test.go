package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"github.com/qdnguyen/inmemcache/store"
)

func setupServer(t *testing.T) (*httptest.Server, *store.Store) {
	t.Helper()
	s := store.New()
	mux := NewServer(s)
	ts := httptest.NewServer(mux)
	t.Cleanup(ts.Close)
	return ts, s
}

func postJSON(t *testing.T, url string, body any) *http.Response {
	t.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	resp, err := http.Post(url, "application/json", bytes.NewReader(data))
	if err != nil {
		t.Fatalf("POST %s: %v", url, err)
	}
	return resp
}

func decodeJSON(t *testing.T, resp *http.Response, v any) {
	t.Helper()
	defer resp.Body.Close()
	if err := json.NewDecoder(resp.Body).Decode(v); err != nil {
		t.Fatalf("decode JSON: %v", err)
	}
}

// --- String operations ---

func TestSet(t *testing.T) {
	ts, _ := setupServer(t)

	resp := postJSON(t, ts.URL+"/set", map[string]any{"key": "foo", "value": "bar"})
	if resp.StatusCode != http.StatusOK {
		t.Errorf("expected 200, got %d", resp.StatusCode)
	}
	var result map[string]string
	decodeJSON(t, resp, &result)
	if result["status"] != "ok" {
		t.Errorf("expected status ok, got %q", result["status"])
	}
}

func TestSetInvalidRequest(t *testing.T) {
	ts, _ := setupServer(t)

	resp := postJSON(t, ts.URL+"/set", map[string]any{"value": "bar"})
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", resp.StatusCode)
	}
}

func TestGet(t *testing.T) {
	ts, _ := setupServer(t)

	postJSON(t, ts.URL+"/set", map[string]any{"key": "hello", "value": "world"}).Body.Close()

	resp, err := http.Get(ts.URL + "/get/hello")
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Errorf("expected 200, got %d", resp.StatusCode)
	}
	var result map[string]string
	decodeJSON(t, resp, &result)
	if result["value"] != "world" {
		t.Errorf("expected 'world', got %q", result["value"])
	}
}

func TestGetMissing(t *testing.T) {
	ts, _ := setupServer(t)

	resp, err := http.Get(ts.URL + "/get/nonexistent")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("expected 404, got %d", resp.StatusCode)
	}
}

func TestDel(t *testing.T) {
	ts, _ := setupServer(t)

	postJSON(t, ts.URL+"/set", map[string]any{"key": "delme", "value": "v"}).Body.Close()

	req, _ := http.NewRequest(http.MethodDelete, ts.URL+"/del/delme", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var result map[string]bool
	decodeJSON(t, resp, &result)
	if !result["deleted"] {
		t.Error("expected deleted=true")
	}

	// Second delete should return deleted=false
	req2, _ := http.NewRequest(http.MethodDelete, ts.URL+"/del/delme", nil)
	resp2, err := http.DefaultClient.Do(req2)
	if err != nil {
		t.Fatal(err)
	}
	var result2 map[string]bool
	decodeJSON(t, resp2, &result2)
	if result2["deleted"] {
		t.Error("expected deleted=false for missing key")
	}
}

func TestMSet(t *testing.T) {
	ts, _ := setupServer(t)

	resp := postJSON(t, ts.URL+"/mset", map[string]any{
		"pairs": map[string]string{"a": "1", "b": "2", "c": "3"},
	})
	if resp.StatusCode != http.StatusOK {
		t.Errorf("expected 200, got %d", resp.StatusCode)
	}
	resp.Body.Close()
}

func TestMSetInvalidRequest(t *testing.T) {
	ts, _ := setupServer(t)

	resp := postJSON(t, ts.URL+"/mset", map[string]any{"wrong": "field"})
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", resp.StatusCode)
	}
}

func TestMGet(t *testing.T) {
	ts, _ := setupServer(t)

	postJSON(t, ts.URL+"/mset", map[string]any{
		"pairs": map[string]string{"x": "10", "y": "20"},
	}).Body.Close()

	resp := postJSON(t, ts.URL+"/mget", map[string]any{"keys": []string{"x", "y", "z"}})
	if resp.StatusCode != http.StatusOK {
		t.Errorf("expected 200, got %d", resp.StatusCode)
	}
	var result map[string]any
	decodeJSON(t, resp, &result)
	values, ok := result["values"].(map[string]any)
	if !ok {
		t.Fatal("expected values map")
	}
	if values["x"] == nil || values["y"] == nil {
		t.Error("expected x and y to be non-nil")
	}
	if values["z"] != nil {
		t.Errorf("expected z to be nil, got %v", values["z"])
	}
}

func TestTTLExpiry(t *testing.T) {
	ts, _ := setupServer(t)

	postJSON(t, ts.URL+"/set", map[string]any{"key": "ttlkey", "value": "v", "ttl": 1}).Body.Close()

	// Should exist immediately
	resp, _ := http.Get(ts.URL + "/get/ttlkey")
	if resp.StatusCode != http.StatusOK {
		t.Errorf("expected 200 before expiry, got %d", resp.StatusCode)
	}
	resp.Body.Close()

	// Wait for expiry
	time.Sleep(1100 * time.Millisecond)

	resp2, _ := http.Get(ts.URL + "/get/ttlkey")
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusNotFound {
		t.Errorf("expected 404 after expiry, got %d", resp2.StatusCode)
	}
}

func TestSetGetRoundtrip(t *testing.T) {
	ts, _ := setupServer(t)

	tests := []struct {
		key   string
		value string
	}{
		{"simple", "value"},
		{"with-dash", "value-2"},
		{"num", "12345"},
		{"empty_val", ""},
	}

	for _, tc := range tests {
		t.Run(fmt.Sprintf("key=%s", tc.key), func(t *testing.T) {
			postJSON(t, ts.URL+"/set", map[string]any{"key": tc.key, "value": tc.value}).Body.Close()
			resp, _ := http.Get(ts.URL + "/get/" + tc.key)
			var result map[string]string
			decodeJSON(t, resp, &result)
			if result["value"] != tc.value {
				t.Errorf("expected %q, got %q", tc.value, result["value"])
			}
		})
	}
}

// --- Hash operations ---

func TestHSet(t *testing.T) {
	ts, _ := setupServer(t)

	resp := postJSON(t, ts.URL+"/hset", map[string]any{
		"key":    "user:1",
		"fields": map[string]string{"name": "Alice", "age": "30"},
	})
	if resp.StatusCode != http.StatusOK {
		t.Errorf("expected 200, got %d", resp.StatusCode)
	}
	var result map[string]int
	decodeJSON(t, resp, &result)
	if result["added"] != 2 {
		t.Errorf("expected added=2, got %d", result["added"])
	}
}

func TestHSetInvalidRequest(t *testing.T) {
	ts, _ := setupServer(t)

	resp := postJSON(t, ts.URL+"/hset", map[string]any{"key": "k"})
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", resp.StatusCode)
	}
}

func TestHSetDuplicateFields(t *testing.T) {
	ts, _ := setupServer(t)

	postJSON(t, ts.URL+"/hset", map[string]any{
		"key":    "user:2",
		"fields": map[string]string{"name": "Bob"},
	}).Body.Close()

	// Update existing field — added count should be 0
	resp := postJSON(t, ts.URL+"/hset", map[string]any{
		"key":    "user:2",
		"fields": map[string]string{"name": "Bobby"},
	})
	var result map[string]int
	decodeJSON(t, resp, &result)
	if result["added"] != 0 {
		t.Errorf("expected added=0 for update, got %d", result["added"])
	}
}

func TestHGet(t *testing.T) {
	ts, _ := setupServer(t)

	postJSON(t, ts.URL+"/hset", map[string]any{
		"key":    "user:3",
		"fields": map[string]string{"city": "NY"},
	}).Body.Close()

	resp, _ := http.Get(ts.URL + "/hget/user:3/city")
	if resp.StatusCode != http.StatusOK {
		t.Errorf("expected 200, got %d", resp.StatusCode)
	}
	var result map[string]string
	decodeJSON(t, resp, &result)
	if result["value"] != "NY" {
		t.Errorf("expected NY, got %q", result["value"])
	}
}

func TestHGetMissingKey(t *testing.T) {
	ts, _ := setupServer(t)

	resp, _ := http.Get(ts.URL + "/hget/nokey/field")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("expected 404, got %d", resp.StatusCode)
	}
}

func TestHGetMissingField(t *testing.T) {
	ts, _ := setupServer(t)

	postJSON(t, ts.URL+"/hset", map[string]any{
		"key":    "user:4",
		"fields": map[string]string{"x": "1"},
	}).Body.Close()

	resp, _ := http.Get(ts.URL + "/hget/user:4/missing")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("expected 404, got %d", resp.StatusCode)
	}
}

func TestHGetAll(t *testing.T) {
	ts, _ := setupServer(t)

	postJSON(t, ts.URL+"/hset", map[string]any{
		"key":    "profile",
		"fields": map[string]string{"a": "1", "b": "2"},
	}).Body.Close()

	resp, _ := http.Get(ts.URL + "/hgetall/profile")
	if resp.StatusCode != http.StatusOK {
		t.Errorf("expected 200, got %d", resp.StatusCode)
	}
	var result map[string]any
	decodeJSON(t, resp, &result)
	fields, ok := result["fields"].(map[string]any)
	if !ok {
		t.Fatal("expected fields map")
	}
	if fields["a"] != "1" || fields["b"] != "2" {
		t.Errorf("unexpected fields: %v", fields)
	}
}

func TestHGetAllMissing(t *testing.T) {
	ts, _ := setupServer(t)

	resp, _ := http.Get(ts.URL + "/hgetall/nohash")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("expected 404, got %d", resp.StatusCode)
	}
}

func TestHDel(t *testing.T) {
	ts, _ := setupServer(t)

	postJSON(t, ts.URL+"/hset", map[string]any{
		"key":    "myhash",
		"fields": map[string]string{"f1": "v1", "f2": "v2"},
	}).Body.Close()

	req, _ := http.NewRequest(http.MethodDelete, ts.URL+"/hdel/myhash/f1", nil)
	resp, _ := http.DefaultClient.Do(req)
	var result map[string]bool
	decodeJSON(t, resp, &result)
	if !result["deleted"] {
		t.Error("expected deleted=true")
	}

	// Verify f1 is gone
	resp2, _ := http.Get(ts.URL + "/hget/myhash/f1")
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusNotFound {
		t.Errorf("expected 404 after hdel, got %d", resp2.StatusCode)
	}
}

func TestHDelLastFieldRemovesKey(t *testing.T) {
	ts, _ := setupServer(t)

	postJSON(t, ts.URL+"/hset", map[string]any{
		"key":    "onefield",
		"fields": map[string]string{"only": "one"},
	}).Body.Close()

	req, _ := http.NewRequest(http.MethodDelete, ts.URL+"/hdel/onefield/only", nil)
	resp, _ := http.DefaultClient.Do(req)
	var result map[string]bool
	decodeJSON(t, resp, &result)
	if !result["deleted"] {
		t.Error("expected deleted=true")
	}

	// Key should be gone entirely
	resp2, _ := http.Get(ts.URL + "/hgetall/onefield")
	defer resp2.Body.Close()
	if resp2.StatusCode != http.StatusNotFound {
		t.Errorf("expected 404 after removing last field, got %d", resp2.StatusCode)
	}
}

// --- Sorted set operations ---

func TestZAdd(t *testing.T) {
	ts, _ := setupServer(t)

	resp := postJSON(t, ts.URL+"/zadd", map[string]any{
		"key":     "scores",
		"members": map[string]float64{"alice": 100, "bob": 200},
	})
	if resp.StatusCode != http.StatusOK {
		t.Errorf("expected 200, got %d", resp.StatusCode)
	}
	var result map[string]int
	decodeJSON(t, resp, &result)
	if result["added"] != 2 {
		t.Errorf("expected added=2, got %d", result["added"])
	}
}

func TestZAddInvalidRequest(t *testing.T) {
	ts, _ := setupServer(t)

	resp := postJSON(t, ts.URL+"/zadd", map[string]any{"key": "k"})
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("expected 400, got %d", resp.StatusCode)
	}
}

func TestZAddUpdateScore(t *testing.T) {
	ts, _ := setupServer(t)

	postJSON(t, ts.URL+"/zadd", map[string]any{
		"key":     "zscore_update",
		"members": map[string]float64{"member": 1.0},
	}).Body.Close()

	// Same member with different score — should not count as new
	resp := postJSON(t, ts.URL+"/zadd", map[string]any{
		"key":     "zscore_update",
		"members": map[string]float64{"member": 99.0},
	})
	var result map[string]int
	decodeJSON(t, resp, &result)
	if result["added"] != 0 {
		t.Errorf("expected added=0 for update, got %d", result["added"])
	}

	// Verify new score
	resp2, _ := http.Get(ts.URL + "/zscore/zscore_update/member")
	var scoreResult map[string]float64
	decodeJSON(t, resp2, &scoreResult)
	if scoreResult["score"] != 99.0 {
		t.Errorf("expected score 99.0, got %v", scoreResult["score"])
	}
}

func TestZRange(t *testing.T) {
	ts, _ := setupServer(t)

	postJSON(t, ts.URL+"/zadd", map[string]any{
		"key":     "zr",
		"members": map[string]float64{"a": 1, "b": 2, "c": 3},
	}).Body.Close()

	resp, _ := http.Get(ts.URL + "/zrange/zr?start=0&stop=-1")
	if resp.StatusCode != http.StatusOK {
		t.Errorf("expected 200, got %d", resp.StatusCode)
	}
	var result map[string]any
	decodeJSON(t, resp, &result)
	members, ok := result["members"].([]any)
	if !ok {
		t.Fatal("expected members array")
	}
	if len(members) != 3 {
		t.Errorf("expected 3 members, got %d", len(members))
	}
}

func TestZRangeWithScores(t *testing.T) {
	ts, _ := setupServer(t)

	postJSON(t, ts.URL+"/zadd", map[string]any{
		"key":     "zrws",
		"members": map[string]float64{"x": 5, "y": 10},
	}).Body.Close()

	resp, _ := http.Get(ts.URL + "/zrange/zrws?start=0&stop=1&withscores=true")
	var result map[string]any
	decodeJSON(t, resp, &result)
	members := result["members"].([]any)
	if len(members) != 2 {
		t.Fatalf("expected 2 members, got %d", len(members))
	}
	// First member (lower score) should be x with score 5
	first := members[0].(map[string]any)
	if first["member"] != "x" {
		t.Errorf("expected first member x, got %v", first["member"])
	}
	if first["score"].(float64) != 5 {
		t.Errorf("expected score 5, got %v", first["score"])
	}
}

func TestZRangeNegativeIndices(t *testing.T) {
	ts, _ := setupServer(t)

	postJSON(t, ts.URL+"/zadd", map[string]any{
		"key":     "zni",
		"members": map[string]float64{"a": 1, "b": 2, "c": 3},
	}).Body.Close()

	// start=0 stop=-1 should return all
	resp, _ := http.Get(ts.URL + "/zrange/zni?start=0&stop=-1")
	var result map[string]any
	decodeJSON(t, resp, &result)
	members := result["members"].([]any)
	if len(members) != 3 {
		t.Errorf("expected 3 members with stop=-1, got %d", len(members))
	}

	// start=-1 stop=-1 should return last element
	resp2, _ := http.Get(ts.URL + "/zrange/zni?start=-1&stop=-1")
	var result2 map[string]any
	decodeJSON(t, resp2, &result2)
	members2 := result2["members"].([]any)
	if len(members2) != 1 {
		t.Fatalf("expected 1 member with start=-1 stop=-1, got %d", len(members2))
	}
	last := members2[0].(map[string]any)
	if last["member"] != "c" {
		t.Errorf("expected last member c, got %v", last["member"])
	}
}

func TestZRangeEmpty(t *testing.T) {
	ts, _ := setupServer(t)

	resp, _ := http.Get(ts.URL + "/zrange/nokey?start=0&stop=-1")
	var result map[string]any
	decodeJSON(t, resp, &result)
	members := result["members"].([]any)
	if len(members) != 0 {
		t.Errorf("expected empty members, got %d", len(members))
	}
}

func TestZScore(t *testing.T) {
	ts, _ := setupServer(t)

	postJSON(t, ts.URL+"/zadd", map[string]any{
		"key":     "zs",
		"members": map[string]float64{"player": 42.5},
	}).Body.Close()

	resp, _ := http.Get(ts.URL + "/zscore/zs/player")
	if resp.StatusCode != http.StatusOK {
		t.Errorf("expected 200, got %d", resp.StatusCode)
	}
	var result map[string]float64
	decodeJSON(t, resp, &result)
	if result["score"] != 42.5 {
		t.Errorf("expected 42.5, got %v", result["score"])
	}
}

func TestZScoreMissing(t *testing.T) {
	ts, _ := setupServer(t)

	resp, _ := http.Get(ts.URL + "/zscore/nozset/member")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("expected 404, got %d", resp.StatusCode)
	}
}

func TestZRem(t *testing.T) {
	ts, _ := setupServer(t)

	postJSON(t, ts.URL+"/zadd", map[string]any{
		"key":     "zrem_test",
		"members": map[string]float64{"m1": 1, "m2": 2, "m3": 3},
	}).Body.Close()

	resp := postJSON(t, ts.URL+"/zrem", map[string]any{
		"key":     "zrem_test",
		"members": []string{"m1", "m2"},
	})
	var result map[string]int
	decodeJSON(t, resp, &result)
	if result["removed"] != 2 {
		t.Errorf("expected removed=2, got %d", result["removed"])
	}
}

func TestZRemLastMemberRemovesKey(t *testing.T) {
	ts, _ := setupServer(t)

	postJSON(t, ts.URL+"/zadd", map[string]any{
		"key":     "onemem",
		"members": map[string]float64{"only": 1},
	}).Body.Close()

	postJSON(t, ts.URL+"/zrem", map[string]any{
		"key":     "onemem",
		"members": []string{"only"},
	}).Body.Close()

	resp, _ := http.Get(ts.URL + "/zscore/onemem/only")
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("expected 404 after removing last member, got %d", resp.StatusCode)
	}
}

func TestZRangeByScore(t *testing.T) {
	ts, _ := setupServer(t)

	postJSON(t, ts.URL+"/zadd", map[string]any{
		"key":     "zbs",
		"members": map[string]float64{"a": 1, "b": 5, "c": 10, "d": 15},
	}).Body.Close()

	resp, _ := http.Get(ts.URL + "/zrangebyscore/zbs?min=1&max=10&withscores=true")
	if resp.StatusCode != http.StatusOK {
		t.Errorf("expected 200, got %d", resp.StatusCode)
	}
	var result map[string]any
	decodeJSON(t, resp, &result)
	members := result["members"].([]any)
	if len(members) != 3 {
		t.Errorf("expected 3 members (a,b,c), got %d", len(members))
	}
}

func TestZRangeByScoreEmpty(t *testing.T) {
	ts, _ := setupServer(t)

	resp, _ := http.Get(ts.URL + "/zrangebyscore/nozset?min=0&max=100")
	var result map[string]any
	decodeJSON(t, resp, &result)
	members := result["members"].([]any)
	if len(members) != 0 {
		t.Errorf("expected empty members, got %d", len(members))
	}
}

// --- Pub/Sub operations ---

func TestPubSub(t *testing.T) {
	ts, _ := setupServer(t)

	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/subscribe/testchan"
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("WebSocket dial: %v", err)
	}
	defer conn.Close()

	// Small delay to ensure subscription is registered
	time.Sleep(50 * time.Millisecond)

	pubResp := postJSON(t, ts.URL+"/publish", map[string]string{
		"channel": "testchan",
		"message": "hello ws",
	})
	var pubResult map[string]int
	decodeJSON(t, pubResp, &pubResult)
	if pubResult["receivers"] != 1 {
		t.Errorf("expected 1 receiver, got %d", pubResult["receivers"])
	}

	conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, msg, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("ReadMessage: %v", err)
	}
	if string(msg) != "hello ws" {
		t.Errorf("expected 'hello ws', got %q", string(msg))
	}
}

func TestPublishNoSubscribers(t *testing.T) {
	ts, _ := setupServer(t)

	resp := postJSON(t, ts.URL+"/publish", map[string]string{
		"channel": "emptychan",
		"message": "nobody here",
	})
	var result map[string]int
	decodeJSON(t, resp, &result)
	if result["receivers"] != 0 {
		t.Errorf("expected 0 receivers, got %d", result["receivers"])
	}
}

func TestMultiplePubSubSubscribers(t *testing.T) {
	ts, _ := setupServer(t)

	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "/subscribe/multichan"

	conn1, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("WebSocket dial 1: %v", err)
	}
	defer conn1.Close()

	conn2, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("WebSocket dial 2: %v", err)
	}
	defer conn2.Close()

	time.Sleep(50 * time.Millisecond)

	resp := postJSON(t, ts.URL+"/publish", map[string]string{
		"channel": "multichan",
		"message": "broadcast",
	})
	var pubResult map[string]int
	decodeJSON(t, resp, &pubResult)
	if pubResult["receivers"] != 2 {
		t.Errorf("expected 2 receivers, got %d", pubResult["receivers"])
	}

	deadline := time.Now().Add(2 * time.Second)
	conn1.SetReadDeadline(deadline)
	conn2.SetReadDeadline(deadline)

	_, msg1, err := conn1.ReadMessage()
	if err != nil || string(msg1) != "broadcast" {
		t.Errorf("conn1: expected 'broadcast', got %q err=%v", msg1, err)
	}
	_, msg2, err := conn2.ReadMessage()
	if err != nil || string(msg2) != "broadcast" {
		t.Errorf("conn2: expected 'broadcast', got %q err=%v", msg2, err)
	}
}

// --- Utility operations ---

func TestKeys(t *testing.T) {
	ts, _ := setupServer(t)

	postJSON(t, ts.URL+"/mset", map[string]any{
		"pairs": map[string]string{"user:1": "a", "user:2": "b", "other": "c"},
	}).Body.Close()

	// All keys (default pattern)
	resp, _ := http.Get(ts.URL + "/keys")
	var result map[string]any
	decodeJSON(t, resp, &result)
	allKeys := result["keys"].([]any)
	if len(allKeys) != 3 {
		t.Errorf("expected 3 keys, got %d", len(allKeys))
	}

	// Pattern filter
	resp2, _ := http.Get(ts.URL + "/keys?pattern=user:*")
	var result2 map[string]any
	decodeJSON(t, resp2, &result2)
	userKeys := result2["keys"].([]any)
	if len(userKeys) != 2 {
		t.Errorf("expected 2 user:* keys, got %d", len(userKeys))
	}
}

func TestKeysEmpty(t *testing.T) {
	ts, _ := setupServer(t)

	resp, _ := http.Get(ts.URL + "/keys")
	var result map[string]any
	decodeJSON(t, resp, &result)
	keys := result["keys"].([]any)
	if len(keys) != 0 {
		t.Errorf("expected empty keys, got %d", len(keys))
	}
}

func TestTTLExistingWithExpiry(t *testing.T) {
	ts, _ := setupServer(t)

	postJSON(t, ts.URL+"/set", map[string]any{"key": "ttl1", "value": "v", "ttl": 60}).Body.Close()

	resp, _ := http.Get(ts.URL + "/ttl/ttl1")
	var result map[string]int
	decodeJSON(t, resp, &result)
	if result["ttl"] <= 0 {
		t.Errorf("expected positive TTL, got %d", result["ttl"])
	}
}

func TestTTLExistingNoExpiry(t *testing.T) {
	ts, _ := setupServer(t)

	postJSON(t, ts.URL+"/set", map[string]any{"key": "ttl2", "value": "v"}).Body.Close()

	resp, _ := http.Get(ts.URL + "/ttl/ttl2")
	var result map[string]int
	decodeJSON(t, resp, &result)
	if result["ttl"] != -1 {
		t.Errorf("expected -1 for no expiry, got %d", result["ttl"])
	}
}

func TestTTLMissingKey(t *testing.T) {
	ts, _ := setupServer(t)

	resp, _ := http.Get(ts.URL + "/ttl/nosuchkey")
	var result map[string]int
	decodeJSON(t, resp, &result)
	if result["ttl"] != -2 {
		t.Errorf("expected -2 for missing key, got %d", result["ttl"])
	}
}

func TestExpire(t *testing.T) {
	ts, _ := setupServer(t)

	postJSON(t, ts.URL+"/set", map[string]any{"key": "expkey", "value": "v"}).Body.Close()

	resp := postJSON(t, ts.URL+"/expire", map[string]any{"key": "expkey", "ttl": 60})
	var result map[string]bool
	decodeJSON(t, resp, &result)
	if !result["result"] {
		t.Error("expected result=true")
	}

	// Verify TTL is now set
	resp2, _ := http.Get(ts.URL + "/ttl/expkey")
	var ttlResult map[string]int
	decodeJSON(t, resp2, &ttlResult)
	if ttlResult["ttl"] <= 0 {
		t.Errorf("expected positive TTL after expire, got %d", ttlResult["ttl"])
	}
}

func TestExpireMissingKey(t *testing.T) {
	ts, _ := setupServer(t)

	resp := postJSON(t, ts.URL+"/expire", map[string]any{"key": "ghost", "ttl": 60})
	var result map[string]bool
	decodeJSON(t, resp, &result)
	if result["result"] {
		t.Error("expected result=false for missing key")
	}
}

func TestDBSize(t *testing.T) {
	ts, _ := setupServer(t)

	postJSON(t, ts.URL+"/mset", map[string]any{
		"pairs": map[string]string{"k1": "v1", "k2": "v2"},
	}).Body.Close()

	resp, _ := http.Get(ts.URL + "/dbsize")
	var result map[string]int
	decodeJSON(t, resp, &result)
	if result["size"] != 2 {
		t.Errorf("expected size=2, got %d", result["size"])
	}
}

func TestDBSizeEmpty(t *testing.T) {
	ts, _ := setupServer(t)

	resp, _ := http.Get(ts.URL + "/dbsize")
	var result map[string]int
	decodeJSON(t, resp, &result)
	if result["size"] != 0 {
		t.Errorf("expected size=0, got %d", result["size"])
	}
}

func TestFlushAll(t *testing.T) {
	ts, _ := setupServer(t)

	postJSON(t, ts.URL+"/mset", map[string]any{
		"pairs": map[string]string{"a": "1", "b": "2", "c": "3"},
	}).Body.Close()

	resp := postJSON(t, ts.URL+"/flushall", map[string]any{})
	if resp.StatusCode != http.StatusOK {
		t.Errorf("expected 200, got %d", resp.StatusCode)
	}
	var flush map[string]string
	decodeJSON(t, resp, &flush)
	if flush["status"] != "ok" {
		t.Errorf("expected status ok, got %q", flush["status"])
	}

	resp2, _ := http.Get(ts.URL + "/dbsize")
	var size map[string]int
	decodeJSON(t, resp2, &size)
	if size["size"] != 0 {
		t.Errorf("expected size=0 after flushall, got %d", size["size"])
	}
}
