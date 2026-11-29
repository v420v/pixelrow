-- The Redis server: what a web app keeps beside its database, one of each type of key.
-- seed.sh empties the server before this runs. Nothing here is random, so every run leaves the same keys.
-- Keys that expire are given long enough that they are still there days later.

local day = 86400
local names = {'Aiko', 'Bruno', 'Chen', 'Dalia', 'Emeka', 'Freja', 'Gustavo', 'Hana', '美咲', '健太', 'Zoë', 'Łukasz'}
local plans = {'free', 'free', 'team', 'business'}
local pages = {'/', '/pricing', '/docs', '/docs/install', '/blog', '/login', '/settings'}

redis.call('SELECT', 0)

-- Hashes: a user each.
for i = 1, 400 do
    redis.call('HSET', 'user:' .. i,
        'id', i,
        'name', names[1 + i % #names],
        'email', 'user' .. i .. '@example.com',
        'plan', plans[1 + i % #plans],
        'signed_up', string.format('2023-%02d-%02dT09:00:00Z', 1 + i % 12, 1 + i % 28),
        'logins', (i * 37) % 900)
end

-- A hash with far more fields than fit in a cell.
for i = 1, 300 do
    redis.call('HSET', 'user:1:preferences', 'setting_' .. string.format('%03d', i), (i % 3 == 0) and 'on' or 'off')
end

-- Strings that expire: a session each, as JSON.
for i = 1, 600 do
    local user = 1 + (i * 7) % 400
    redis.call('SET', 'session:' .. string.format('%08x', i * 2654435761 % 4294967296),
        cjson.encode({user = user, ip = '203.0.113.' .. (i % 255), agent = (i % 2 == 0) and 'Firefox' or 'Safari', csrf = string.format('%06x', i * 7919 % 16777216)}),
        'EX', 30 * day + i * 60)
end

-- Strings: pages kept ready, some of them long.
for i, page in ipairs(pages) do
    redis.call('SET', 'cache:page:' .. page,
        '<!doctype html><title>' .. page .. '</title>' .. string.rep('<p>Rendered once and served from here until it expires.</p>', i * 30),
        'EX', 7 * day)
end
redis.call('SET', 'cache:config', cjson.encode({theme = 'dark', features = {'search', 'export', 'sso'}, limits = {requests = 1000, seats = 25}}))

-- Counters.
for i = 1, 120 do
    redis.call('SET', 'rate:api:203.0.113.' .. i, (i * 13) % 100, 'EX', 14 * day)
end
redis.call('SET', 'counter:signups', 18234)
redis.call('SET', 'counter:pageviews', 9812345)
redis.call('SET', 'counter:conversion', '0.0372')

-- Lists: work waiting to be done, oldest first.
for i = 1, 150 do
    redis.call('RPUSH', 'queue:emails', cjson.encode({to = 'user' .. (1 + i % 400) .. '@example.com', template = (i % 3 == 0) and 'invoice' or 'welcome', attempt = i % 4}))
end
for i = 1, 12 do
    redis.call('RPUSH', 'queue:exports', 'export-' .. i .. '.csv')
end
redis.call('RPUSH', 'recent:searches', 'sourdough', 'night trains', 'データベース', 'query plan', 'café')

-- Sets.
for i = 1, 90 do
    redis.call('SADD', 'online:users', 1 + (i * 11) % 400)
end
redis.call('SADD', 'tags:all', 'databases', 'postgresql', 'mysql', 'redis', 'cooking', 'travel', '日本語', 'long-read')
for i = 1, 40 do
    redis.call('SADD', 'followers:' .. i, 1 + (i * 3) % 400, 1 + (i * 5) % 400, 1 + (i * 7) % 400)
end

-- Sorted sets: members in the order of their scores.
for i = 1, 250 do
    redis.call('ZADD', 'leaderboard:weekly', (i * 7919) % 100000, 'user:' .. i)
    redis.call('ZADD', 'leaderboard:alltime', (i * 104729) % 5000000, 'user:' .. i)
end
for i, page in ipairs(pages) do
    redis.call('ZADD', 'trending:pages', 1000 / i + 0.5, page)
end

-- A stream: events in the order they happened, each with fields.
for i = 1, 500 do
    redis.call('XADD', 'events:activity', (1704067200000 + i * 61000) .. '-0',
        'user', 1 + (i * 3) % 400, 'action', ({'login', 'view', 'search', 'export', 'logout'})[1 + i % 5], 'page', pages[1 + i % #pages])
end

-- Other things a string holds: bits, a count of distinct things, bytes that are not text, and nothing.
for i = 1, 400, 3 do
    redis.call('SETBIT', 'active:2024-06-01', i, 1)
end
for i = 1, 3000 do
    redis.call('PFADD', 'visitors:2024-06', 'visitor-' .. (i % 1900))
end
redis.call('SET', 'blob:thumbnail', '\137PNG\r\n\026\n\000\000\000\rIHDR\000\000\000\016\000\000\000\016')
redis.call('SET', 'empty', '')
redis.call('SET', 'motd', 'Welcome back! 🎉\nMaintenance on Sunday, 02:00 to 03:00 UTC.')
redis.call('SET', 'feature:dark-mode', 'on')
redis.call('SET', 'feature:new-editor', 'off')
redis.call('SET', 'feature:beta signup', 'on')
redis.call('SET', 'lock:nightly-report', 'worker-3', 'EX', 2 * day)

-- Places: members of a sorted set whose scores are where they are.
redis.call('GEOADD', 'stores:locations', 139.6917, 35.6895, 'tokyo', 13.4050, 52.5200, 'berlin', -97.7431, 30.2672, 'austin', 3.3792, 6.5244, 'lagos')

-- Another database, as an app keeps its jobs apart from its cache.
redis.call('SELECT', 1)
for i = 1, 60 do
    redis.call('HSET', 'job:' .. i, 'kind', ({'email', 'export', 'thumbnail'})[1 + i % 3], 'state', ({'done', 'done', 'failed', 'waiting'})[1 + i % 4], 'attempts', i % 4)
    redis.call('ZADD', 'jobs:schedule', 1717200000 + i * 300, 'job:' .. i)
end
redis.call('SET', 'jobs:paused', '0')

redis.call('SELECT', 0)
return 'seeded'
