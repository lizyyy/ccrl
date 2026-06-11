-- apply a rate limit by key
-- first check "long ban key" exists, when check request rate limit
-- if the request rate is too high, ban it with a long time.
--
-- returns {banned, current_count, window_ttl, ban_ttl}

local LONG_BAN_KEY = KEYS[1];
local RATE_KEY = KEYS[2];

local LONG_TIME = ARGV[1];
local TIME_WINDOW = ARGV[2];
local COUNT = ARGV[3];

local long_ban = redis.call('EXISTS', LONG_BAN_KEY)

if long_ban == 1 then
  local ban_ttl = redis.call('TTL', LONG_BAN_KEY)
  return {1, 0, 0, ban_ttl}
end

local current = redis.call("incr", RATE_KEY)
if current == 1 then
  redis.call("expire", RATE_KEY, tonumber(TIME_WINDOW))
end

if current <= tonumber(COUNT) then
  local window_ttl = redis.call('TTL', RATE_KEY)
  return {0, current, window_ttl, 0}
end

redis.call("set", LONG_BAN_KEY, 1, 'ex', tonumber(LONG_TIME))
return {1, current, 0, tonumber(LONG_TIME)}
