# inMemCacheGo

An in-memory cache service written in Go, inspired by Redis. Supports strings, hashes, sorted sets, pub/sub, and key expiration with automatic cleanup.

## Getting Started

```bash
go run main.go
```

The server starts on **port 8080**.

## API Reference

### Strings

| Method | Endpoint | Body | Description |
|--------|----------|------|-------------|
| POST | `/set` | `{"key":"k","value":"v","ttl":60}` | Set a key (TTL in seconds, optional) |
| GET | `/get/{key}` | - | Get a key's value |
| DELETE | `/del/{key}` | - | Delete a key |
| POST | `/mset` | `{"pairs":{"k1":"v1","k2":"v2"}}` | Set multiple keys |
| POST | `/mget` | `{"keys":["k1","k2"]}` | Get multiple keys |

### Hashes

| Method | Endpoint | Body | Description |
|--------|----------|------|-------------|
| POST | `/hset` | `{"key":"k","fields":{"f1":"v1"}}` | Set hash fields |
| GET | `/hget/{key}/{field}` | - | Get a hash field |
| GET | `/hgetall/{key}` | - | Get all fields in a hash |
| DELETE | `/hdel/{key}/{field}` | - | Delete a hash field |

### Sorted Sets

| Method | Endpoint | Body | Description |
|--------|----------|------|-------------|
| POST | `/zadd` | `{"key":"k","members":{"m":1.0}}` | Add members with scores |
| GET | `/zrange/{key}` | - | Get members by rank range |
| GET | `/zscore/{key}/{member}` | - | Get a member's score |
| POST | `/zrem` | `{"key":"k","members":["m1","m2"]}` | Remove members |
| GET | `/zrangebyscore/{key}` | - | Get members by score range |

### Pub/Sub

| Method | Endpoint | Body | Description |
|--------|----------|------|-------------|
| GET | `/subscribe/{channel}` | - | Subscribe via WebSocket |
| POST | `/publish` | `{"channel":"ch","message":"msg"}` | Publish a message |

### Utility

| Method | Endpoint | Body | Description |
|--------|----------|------|-------------|
| GET | `/keys?pattern=*` | - | List keys matching a pattern |
| GET | `/ttl/{key}` | - | Get remaining TTL (-1 = no expiry, -2 = not found) |
| POST | `/expire` | `{"key":"k","ttl":60}` | Set TTL on an existing key (seconds) |
| GET | `/dbsize` | - | Get total number of keys |
| POST | `/flushall` | - | Delete all keys |

## Examples

### Strings

```bash
# Set a key
curl -X POST http://localhost:8080/set \
  -d '{"key":"greeting","value":"hello world"}'
# => {"status":"ok"}

# Set a key with a 60-second TTL
curl -X POST http://localhost:8080/set \
  -d '{"key":"session:abc","value":"user123","ttl":60}'
# => {"status":"ok"}

# Get a key
curl http://localhost:8080/get/greeting
# => {"value":"hello world"}

# Delete a key
curl -X DELETE http://localhost:8080/del/greeting
# => {"deleted":true}

# Set multiple keys at once
curl -X POST http://localhost:8080/mset \
  -d '{"pairs":{"city":"Seattle","country":"US","lang":"en"}}'
# => {"status":"ok"}

# Get multiple keys at once
curl -X POST http://localhost:8080/mget \
  -d '{"keys":["city","country","lang","missing"]}'
# => {"values":["Seattle","US","en",null]}
```

### Hashes

```bash
# Set multiple fields on a hash
curl -X POST http://localhost:8080/hset \
  -d '{"key":"user:1","fields":{"name":"Alice","email":"alice@example.com","age":"30"}}'
# => {"added":3}

# Get a single field
curl http://localhost:8080/hget/user:1/name
# => {"value":"Alice"}

# Get all fields
curl http://localhost:8080/hgetall/user:1
# => {"fields":{"age":"30","email":"alice@example.com","name":"Alice"}}

# Update an existing field (added=0 since the field already exists)
curl -X POST http://localhost:8080/hset \
  -d '{"key":"user:1","fields":{"age":"31"}}'
# => {"added":0}

# Delete a field
curl -X DELETE http://localhost:8080/hdel/user:1/email
# => {"deleted":true}
```

### Sorted Sets

```bash
# Add members with scores (e.g. a leaderboard)
curl -X POST http://localhost:8080/zadd \
  -d '{"key":"leaderboard","members":{"alice":100,"bob":85,"charlie":92}}'
# => {"added":3}

# Get all members sorted by score (ascending)
curl 'http://localhost:8080/zrange/leaderboard?start=0&stop=-1&withscores=true'
# => {"members":[{"member":"bob","score":85},{"member":"charlie","score":92},{"member":"alice","score":100}]}

# Get top 2 members (first two by rank)
curl 'http://localhost:8080/zrange/leaderboard?start=0&stop=1&withscores=true'
# => {"members":[{"member":"bob","score":85},{"member":"charlie","score":92}]}

# Get a specific member's score
curl http://localhost:8080/zscore/leaderboard/alice
# => {"score":100}

# Get members within a score range
curl 'http://localhost:8080/zrangebyscore/leaderboard?min=80&max=95&withscores=true'
# => {"members":[{"member":"bob","score":85},{"member":"charlie","score":92}]}

# Remove members
curl -X POST http://localhost:8080/zrem \
  -d '{"key":"leaderboard","members":["bob"]}'
# => {"removed":1}
```

### Pub/Sub

Pub/Sub uses WebSockets for subscriptions. You need two terminals:

**Terminal 1 -- Subscribe** (using [wscat](https://github.com/websockets/wscat)):

```bash
# Install wscat if you don't have it
npm install -g wscat

# Subscribe to a channel
wscat -c ws://localhost:8080/subscribe/notifications
```

**Terminal 2 -- Publish:**

```bash
# Publish a message
curl -X POST http://localhost:8080/publish \
  -d '{"channel":"notifications","message":"new order received"}'
# => {"receivers":1}

# Publish another
curl -X POST http://localhost:8080/publish \
  -d '{"channel":"notifications","message":"payment processed"}'
# => {"receivers":1}
```

Messages appear in real time in Terminal 1. The `receivers` count tells you how many subscribers received the message. Publishing to a channel with no subscribers returns `{"receivers":0}`.

### TTL / Expiration

```bash
# Set a key with a 10-second TTL
curl -X POST http://localhost:8080/set \
  -d '{"key":"temp","value":"expires soon","ttl":10}'
# => {"status":"ok"}

# Check remaining TTL
curl http://localhost:8080/ttl/temp
# => {"ttl":9}

# Add TTL to an existing key without one
curl -X POST http://localhost:8080/set \
  -d '{"key":"persistent","value":"data"}'
curl http://localhost:8080/ttl/persistent
# => {"ttl":-1}   (-1 means no expiry)

curl -X POST http://localhost:8080/expire \
  -d '{"key":"persistent","ttl":300}'
# => {"result":true}

curl http://localhost:8080/ttl/persistent
# => {"ttl":299}

# Check TTL on a non-existent key
curl http://localhost:8080/ttl/nonexistent
# => {"ttl":-2}   (-2 means key not found)
```

Expired keys are cleaned up automatically every 1 second by a background goroutine.

### Utility

```bash
# Check how many keys are stored
curl http://localhost:8080/dbsize
# => {"size":3}

# List all keys
curl http://localhost:8080/keys
# => {"keys":["user:1","leaderboard","persistent"]}

# List keys matching a pattern
curl 'http://localhost:8080/keys?pattern=user:*'
# => {"keys":["user:1"]}

# Delete everything
curl -X POST http://localhost:8080/flushall
# => {"status":"ok"}

curl http://localhost:8080/dbsize
# => {"size":0}
```
