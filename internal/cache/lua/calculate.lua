local function calc_z(sum, sum_sq, n, value, window_size)
    if n < window_size then
        return 0, false
    end
    local mean = sum / n
    local variance = math.max(0, sum_sq / n - mean * mean)
    local stddev = math.sqrt(variance)
    if stddev < 0.5 then
        return 0, false
    end
    local z = (value - mean) / stddev
    return z, math.abs(z) > 2
end

local value = cjson.decode(ARGV[1])
local max_len = tonumber(ARGV[2])
local ttl = tonumber(ARGV[3])

local cpu = tonumber(value.CPU)
local rps = tonumber(value.RPS)
if not cpu or not rps then
    return redis.error_reply('Invalid CPU or RPS')
end

local meta = redis.call('HMGET', KEYS[3],
    'sum_CPU', 'sum_sq_CPU', 'sum_RPS', 'sum_sq_RPS')
local sum_cpu    = tonumber(meta[1]) or 0
local sum_sq_cpu = tonumber(meta[2]) or 0
local sum_rps    = tonumber(meta[3]) or 0
local sum_sq_rps = tonumber(meta[4]) or 0

local n_cpu = redis.call('LLEN', KEYS[1])
local n_rps = redis.call('LLEN', KEYS[2])

local z_cpu, anom_cpu = calc_z(sum_cpu, sum_sq_cpu, n_cpu, cpu, max_len)
local z_rps, anom_rps = calc_z(sum_rps, sum_sq_rps, n_rps, rps, max_len)

if not anom_cpu then
    if n_cpu >= max_len then
        local old = redis.call('LINDEX', KEYS[1], max_len - 1)
        if old then
            old = tonumber(old)
            sum_cpu    = sum_cpu    - old
            sum_sq_cpu = sum_sq_cpu - old * old
        end
    end
    redis.call('LPUSH', KEYS[1], cpu)
    redis.call('LTRIM', KEYS[1], 0, max_len - 1)
    sum_cpu    = sum_cpu    + cpu
    sum_sq_cpu = sum_sq_cpu + cpu * cpu
end

if not anom_rps then
    if n_rps >= max_len then
        local old = redis.call('LINDEX', KEYS[2], max_len - 1)
        if old then
            old = tonumber(old)
            sum_rps    = sum_rps    - old
            sum_sq_rps = sum_sq_rps - old * old
        end
    end
    redis.call('LPUSH', KEYS[2], rps)
    redis.call('LTRIM', KEYS[2], 0, max_len - 1)
    sum_rps    = sum_rps    + rps
    sum_sq_rps = sum_sq_rps + rps * rps
end

redis.call('HSET', KEYS[3],
    'sum_CPU', sum_cpu,
    'sum_sq_CPU', sum_sq_cpu,
    'sum_RPS', sum_rps,
    'sum_sq_RPS', sum_sq_rps,
    'z_cpu', z_cpu,
    'z_rps', z_rps,
    'anom_cpu', anom_cpu and 1 or 0,
    'anom_rps', anom_rps and 1 or 0)

if ttl and ttl > 0 then
    redis.call('EXPIRE', KEYS[1], ttl)
    redis.call('EXPIRE', KEYS[2], ttl)
    redis.call('EXPIRE', KEYS[3], ttl)
end

return cjson.encode({
    sum_CPU = sum_cpu,
    sum_RPS = sum_rps,
    sum_sq_CPU = sum_sq_cpu,
    sum_sq_RPS = sum_sq_rps,
    last_zscore_CPU = z_cpu,
    last_zscore_RPS = z_rps,
    last_is_anomaly_CPU = anom_cpu,
    last_is_anomaly_RPS = anom_rps,
    len_CPU = redis.call('LLEN', KEYS[1]),
    len_RPS = redis.call('LLEN', KEYS[2]),
})