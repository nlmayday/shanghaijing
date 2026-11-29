package authredis

import "github.com/redis/go-redis/v9"

// Lua scripts (persist/README.md §6.2: multi-step checks are atomic). All
// times are Unix milliseconds passed in from platform/clock; Redis TIME is
// never used, so fake clocks work and TTLs only reclaim memory.

// tokenBucket: KEYS[1] bucket hash {tokens, ts_ms}.
// ARGV: now_ms, window_ms, rate_count, burst_count, ttl_ms.
// Refills rate_count tokens per window_ms linearly, whole tokens only; a
// missing bucket is full. Returns 1 when a token was taken, 0 otherwise.
var tokenBucket = redis.NewScript(`
local now = tonumber(ARGV[1])
local win = tonumber(ARGV[2])
local rate = tonumber(ARGV[3])
local burst = tonumber(ARGV[4])
local h = redis.call('HMGET', KEYS[1], 'tokens', 'ts_ms')
local tokens = tonumber(h[1])
local ts = tonumber(h[2])
if tokens == nil or ts == nil then
  tokens = burst
  ts = now
end
if now > ts then
  local add = math.floor((now - ts) * rate / win)
  if add > 0 then
    tokens = tokens + add
    ts = ts + math.floor(add * win / rate)
    if tokens >= burst then
      tokens = burst
      ts = now
    end
  end
end
local ok = 0
if tokens >= 1 then
  tokens = tokens - 1
  ok = 1
end
redis.call('HSET', KEYS[1], 'tokens', tokens, 'ts_ms', ts)
redis.call('PEXPIRE', KEYS[1], ARGV[5])
return ok
`)

// recordFailure: KEYS[1] failure zset, KEYS[2] lock string.
// ARGV: now_ms, window_ms, fail_count, lockout_ms, member.
// Returns 1 when this failure started a lockout.
var recordFailure = redis.NewScript(`
local now = tonumber(ARGV[1])
local win = tonumber(ARGV[2])
redis.call('ZREMRANGEBYSCORE', KEYS[1], '-inf', now - win)
redis.call('ZADD', KEYS[1], now, ARGV[5])
redis.call('PEXPIRE', KEYS[1], win)
if redis.call('ZCARD', KEYS[1]) >= tonumber(ARGV[3]) then
  redis.call('SET', KEYS[2], now + tonumber(ARGV[4]), 'PX', ARGV[4])
  redis.call('DEL', KEYS[1])
  return 1
end
return 0
`)

// slidingAdmit: KEYS[1] zset. ARGV: now_ms, window_ms, count, member.
// Admits and records the event when fewer than count events fall in the
// window; returns 1 when admitted.
var slidingAdmit = redis.NewScript(`
local now = tonumber(ARGV[1])
local win = tonumber(ARGV[2])
redis.call('ZREMRANGEBYSCORE', KEYS[1], '-inf', now - win)
if redis.call('ZCARD', KEYS[1]) >= tonumber(ARGV[3]) then
  return 0
end
redis.call('ZADD', KEYS[1], now, ARGV[4])
redis.call('PEXPIRE', KEYS[1], win)
return 1
`)
