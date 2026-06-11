-- apply a rate limit by key
-- first check "long ban key" exists, when check request rate limit
-- if the request rate is too high, ban it with a long time.
--
-- Returns an array: {banned, current, ttl}
--   banned:  1 if request is rejected, 0 if allowed
--   current: number of requests in the current window (0 when long-banned)
--   ttl:     seconds until the relevant key expires
--            (long-ban TTL when banned, rate-window TTL when allowed)

local LONG_BAN_KEY = KEYS[1];
local RATE_KEY = KEYS[2];

local LONG_TIME = ARGV[1];
local TIME_WINDOW = ARGV[2];
local COUNT = ARGV[3];

local long_ban = redis.call('EXISTS', LONG_BAN_KEY)

if long_ban == 1 then
  local ttl = redis.call('TTL', LONG_BAN_KEY)
  return {1, 0, ttl}
end

local current = redis.call("incr", RATE_KEY)
if current == 1 then
  redis.call("expire", RATE_KEY, tonumber(TIME_WINDOW))
end

local rate_ttl = redis.call('TTL', RATE_KEY)

if current <= tonumber(COUNT) then
  return {0, current, rate_ttl}
end

redis.call("set", LONG_BAN_KEY, 1, 'ex', tonumber(LONG_TIME))
return {1, current, tonumber(LONG_TIME)}
