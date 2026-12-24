package dbclient

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"

	"sshpanel/internal/apperr"
)

const maxRedisStringPreviewBytes = 1024 * 1024 // 1 MB

func (m *Manager) RedisOverview(ctx context.Context, connID string, dbIndex int) (RedisOverview, error) {
	c, _, err := m.getRedisClient(ctx, connID, dbIndex)
	if err != nil {
		return RedisOverview{}, err
	}
	info, err := c.Info(ctx).Result()
	if err != nil {
		return RedisOverview{}, err
	}

	ov := RedisOverview{
		Version:         parseRedisInfoField(info, "redis_version"),
		Mode:            parseRedisInfoField(info, "redis_mode"),
		UsedMemoryHuman: parseRedisInfoField(info, "used_memory_human"),
		MaxMemoryHuman:  parseRedisInfoField(info, "maxmemory_human"),
		DBs:             []RedisDBInfo{},
	}
	ov.UptimeSec, _ = strconv.ParseInt(parseRedisInfoField(info, "uptime_in_seconds"), 10, 64)
	ov.ConnectedClients, _ = strconv.Atoi(parseRedisInfoField(info, "connected_clients"))
	ov.UsedMemory, _ = strconv.ParseInt(parseRedisInfoField(info, "used_memory"), 10, 64)
	ov.MaxMemory, _ = strconv.ParseInt(parseRedisInfoField(info, "maxmemory"), 10, 64)
	ov.OpsPerSec, _ = strconv.ParseInt(parseRedisInfoField(info, "instantaneous_ops_per_sec"), 10, 64)

	if ov.MaxMemory > 0 {
		ov.MemPct = int((ov.UsedMemory * 100) / ov.MaxMemory)
		if ov.MemPct > 100 {
			ov.MemPct = 100
		}
	}

	hits, _ := strconv.ParseFloat(parseRedisInfoField(info, "keyspace_hits"), 64)
	misses, _ := strconv.ParseFloat(parseRedisInfoField(info, "keyspace_misses"), 64)
	if hits+misses > 0 {
		ov.HitRate = (hits * 100) / (hits + misses)
	}

	// Parse keyspace section: db0:keys=123,expires=4,avg_ttl=...
	for _, line := range strings.Split(info, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "db") || !strings.Contains(line, ":keys=") {
			continue
		}
		colon := strings.IndexByte(line, ':')
		if colon <= 2 {
			continue
		}
		idx, err := strconv.Atoi(line[2:colon])
		if err != nil {
			continue
		}
		var dbInfo RedisDBInfo
		dbInfo.Index = idx
		for _, kv := range strings.Split(line[colon+1:], ",") {
			if strings.HasPrefix(kv, "keys=") {
				dbInfo.Keys, _ = strconv.ParseInt(strings.TrimPrefix(kv, "keys="), 10, 64)
			} else if strings.HasPrefix(kv, "expires=") {
				dbInfo.Expires, _ = strconv.ParseInt(strings.TrimPrefix(kv, "expires="), 10, 64)
			}
		}
		ov.TotalKeys += dbInfo.Keys
		ov.DBs = append(ov.DBs, dbInfo)
	}
	sort.Slice(ov.DBs, func(i, j int) bool { return ov.DBs[i].Index < ov.DBs[j].Index })
	return ov, nil
}

func (m *Manager) RedisScanKeys(ctx context.Context, connID string, dbIndex int, pattern string, cursor uint64, count int64) (RedisScanResult, error) {
	c, _, err := m.getRedisClient(ctx, connID, dbIndex)
	if err != nil {
		return RedisScanResult{}, err
	}
	if strings.TrimSpace(pattern) == "" {
		pattern = "*"
	}
	if count <= 0 || count > 500 {
		count = 200
	}

	var keys []string
	nextCursor := cursor
	// Run up to 5 SCAN iterations if sparse pattern returns very few keys per batch.
	for i := 0; i < 5 && int64(len(keys)) < count; i++ {
		batch, nc, err := c.Scan(ctx, nextCursor, pattern, count).Result()
		if err != nil {
			return RedisScanResult{}, err
		}
		keys = append(keys, batch...)
		nextCursor = nc
		if nextCursor == 0 {
			break
		}
	}

	out := RedisScanResult{
		Cursor: nextCursor,
		Done:   nextCursor == 0,
		Keys:   make([]RedisKeyMeta, 0, len(keys)),
	}
	if len(keys) == 0 {
		return out, nil
	}

	// Single pipeline round-trip to fetch TYPE and TTL for all scanned keys.
	pipe := c.Pipeline()
	typeCmds := make([]*redis.StatusCmd, len(keys))
	ttlCmds := make([]*redis.DurationCmd, len(keys))
	for i, k := range keys {
		typeCmds[i] = pipe.Type(ctx, k)
		ttlCmds[i] = pipe.TTL(ctx, k)
	}
	_, _ = pipe.Exec(ctx)

	for i, k := range keys {
		tp, _ := typeCmds[i].Result()
		ttlDur, _ := ttlCmds[i].Result()
		ttlSec := int64(-1)
		if ttlDur == -2 {
			ttlSec = -2
		} else if ttlDur >= 0 {
			ttlSec = int64(ttlDur.Seconds())
		}
		out.Keys = append(out.Keys, RedisKeyMeta{
			Key:    k,
			Type:   tp,
			TTLSec: ttlSec,
		})
	}
	return out, nil
}

func (m *Manager) RedisGetKey(ctx context.Context, connID string, dbIndex int, key string) (RedisKeyValue, error) {
	c, _, err := m.getRedisClient(ctx, connID, dbIndex)
	if err != nil {
		return RedisKeyValue{}, err
	}
	tp, err := c.Type(ctx, key).Result()
	if err != nil {
		return RedisKeyValue{}, err
	}
	if tp == "none" {
		return RedisKeyValue{}, apperr.New("dbclient.redis_key_missing", `key "{key}" does not exist or has expired`, "key", key)
	}
	ttlDur, _ := c.TTL(ctx, key).Result()
	ttlSec := int64(-1)
	if ttlDur >= 0 {
		ttlSec = int64(ttlDur.Seconds())
	}

	res := RedisKeyValue{
		Key:    key,
		Type:   tp,
		TTLSec: ttlSec,
	}

	switch tp {
	case "string":
		sz, _ := c.StrLen(ctx, key).Result()
		res.Size = sz
		if sz > maxRedisStringPreviewBytes {
			val, err := c.GetRange(ctx, key, 0, 65535).Result()
			if err != nil {
				return res, err
			}
			res.StringVal = val
			res.Truncated = true
		} else {
			val, err := c.Get(ctx, key).Result()
			if err != nil {
				return res, err
			}
			res.StringVal = val
		}

	case "hash":
		sz, _ := c.HLen(ctx, key).Result()
		res.Size = sz
		res.HashVal = make(map[string]string)
		var cur uint64
		for len(res.HashVal) < 500 {
			kvs, nc, err := c.HScan(ctx, key, cur, "*", 200).Result()
			if err != nil {
				return res, err
			}
			for i := 0; i+1 < len(kvs); i += 2 {
				res.HashVal[kvs[i]] = kvs[i+1]
			}
			cur = nc
			if cur == 0 {
				break
			}
		}
		res.Truncated = int64(len(res.HashVal)) < sz

	case "list":
		sz, _ := c.LLen(ctx, key).Result()
		res.Size = sz
		vals, err := c.LRange(ctx, key, 0, 499).Result()
		if err != nil {
			return res, err
		}
		res.ListVal = vals
		res.Truncated = sz > int64(len(vals))

	case "set":
		sz, _ := c.SCard(ctx, key).Result()
		res.Size = sz
		var members []string
		var cur uint64
		for len(members) < 500 {
			batch, nc, err := c.SScan(ctx, key, cur, "*", 200).Result()
			if err != nil {
				return res, err
			}
			members = append(members, batch...)
			cur = nc
			if cur == 0 {
				break
			}
		}
		res.SetVal = members
		res.Truncated = int64(len(members)) < sz

	case "zset":
		sz, _ := c.ZCard(ctx, key).Result()
		res.Size = sz
		zs, err := c.ZRangeWithScores(ctx, key, 0, 499).Result()
		if err != nil {
			return res, err
		}
		res.ZSetVal = make([]RedisZSetItem, 0, len(zs))
		for _, item := range zs {
			res.ZSetVal = append(res.ZSetVal, RedisZSetItem{
				Member: fmt.Sprint(item.Member),
				Score:  item.Score,
			})
		}
		res.Truncated = sz > int64(len(zs))
	}

	return res, nil
}

func (m *Manager) RedisSetString(ctx context.Context, connID string, dbIndex int, key, value string, ttlSec int64, keepTTL bool) error {
	c, _, err := m.getRedisClient(ctx, connID, dbIndex)
	if err != nil {
		return err
	}
	if keepTTL {
		return c.Set(ctx, key, value, redis.KeepTTL).Err()
	}
	var exp time.Duration
	if ttlSec > 0 {
		exp = time.Duration(ttlSec) * time.Second
	}
	return c.Set(ctx, key, value, exp).Err()
}

func (m *Manager) RedisMutateCollection(ctx context.Context, connID string, dbIndex int, op RedisCollectionOp) error {
	c, _, err := m.getRedisClient(ctx, connID, dbIndex)
	if err != nil {
		return err
	}
	switch op.Type {
	case "hash":
		if op.Action == "remove" {
			return c.HDel(ctx, op.Key, op.Field).Err()
		}
		return c.HSet(ctx, op.Key, op.Field, op.Value).Err()
	case "list":
		switch op.Action {
		case "add":
			return c.RPush(ctx, op.Key, op.Value).Err()
		case "set_index":
			return c.LSet(ctx, op.Key, op.Index, op.Value).Err()
		case "remove_index":
			// Atomically replace element at exact index with a unique sentinel and remove it,
			// avoiding deleting the wrong element when the list contains duplicate values.
			lua := `local t = redis.call("TIME")
local sentinel = "__SP_DEL_" .. t[1] .. "_" .. t[2] .. "_" .. ARGV[1] .. "__"
redis.call("LSET", KEYS[1], tonumber(ARGV[1]), sentinel)
return redis.call("LREM", KEYS[1], 1, sentinel)`
			return c.Eval(ctx, lua, []string{op.Key}, op.Index).Err()
		case "remove":
			return c.LRem(ctx, op.Key, 1, op.Value).Err()
		}
	case "set":
		if op.Action == "remove" {
			return c.SRem(ctx, op.Key, op.Value).Err()
		}
		return c.SAdd(ctx, op.Key, op.Value).Err()
	case "zset":
		if op.Action == "remove" {
			return c.ZRem(ctx, op.Key, op.Value).Err()
		}
		return c.ZAdd(ctx, op.Key, redis.Z{Score: op.Score, Member: op.Value}).Err()
	}
	return apperr.New("dbclient.redis_op_unsupported", "unsupported collection operation: {type}/{action}", "type", op.Type, "action", op.Action)
}

func (m *Manager) RedisSetTTL(ctx context.Context, connID string, dbIndex int, key string, ttlSec int64) error {
	c, _, err := m.getRedisClient(ctx, connID, dbIndex)
	if err != nil {
		return err
	}
	if ttlSec < 0 {
		return c.Persist(ctx, key).Err()
	}
	return c.Expire(ctx, key, time.Duration(ttlSec)*time.Second).Err()
}

func (m *Manager) RedisDeleteKeys(ctx context.Context, connID string, dbIndex int, keys []string) (int64, error) {
	if len(keys) == 0 {
		return 0, nil
	}
	c, _, err := m.getRedisClient(ctx, connID, dbIndex)
	if err != nil {
		return 0, err
	}
	n, err := c.Unlink(ctx, keys...).Result()
	if err != nil {
		return c.Del(ctx, keys...).Result()
	}
	return n, nil
}

func escapeRedisGlob(s string) string {
	var b strings.Builder
	b.Grow(len(s) + 4)
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '\\' || c == '*' || c == '?' || c == '[' || c == ']' {
			b.WriteByte('\\')
		}
		b.WriteByte(c)
	}
	return b.String()
}

func (m *Manager) RedisDeletePrefix(ctx context.Context, connID string, dbIndex int, prefix string) (int64, error) {
	prefix = strings.TrimSpace(prefix)
	trimmedWildcard := strings.TrimRight(prefix, "*")
	if trimmedWildcard == "" || trimmedWildcard == "?" {
		return 0, apperr.New("dbclient.redis_prefix_required", "specify a concrete prefix; use FLUSHDB to clear the whole database")
	}
	c, _, err := m.getRedisClient(ctx, connID, dbIndex)
	if err != nil {
		return 0, err
	}
	pattern := escapeRedisGlob(trimmedWildcard) + "*"
	var total int64
	var cur uint64
	for {
		batch, nc, err := c.Scan(ctx, cur, pattern, 200).Result()
		if err != nil {
			return total, err
		}
		if len(batch) > 0 {
			n, uerr := c.Unlink(ctx, batch...).Result()
			if uerr != nil {
				n, _ = c.Del(ctx, batch...).Result()
			}
			total += n
		}
		cur = nc
		if cur == 0 {
			break
		}
	}
	return total, nil
}

func (m *Manager) RedisExecCommand(ctx context.Context, connID string, dbIndex int, cmdLine string) (RedisCmdResult, error) {
	tokens, err := splitShellArgs(cmdLine)
	if err != nil {
		return RedisCmdResult{}, err
	}
	if len(tokens) == 0 {
		return RedisCmdResult{}, apperr.New("dbclient.redis_cmd_empty", "command is empty")
	}
	c, _, err := m.getRedisClient(ctx, connID, dbIndex)
	if err != nil {
		return RedisCmdResult{}, err
	}
	args := make([]any, len(tokens))
	for i, tok := range tokens {
		args[i] = tok
	}
	t0 := time.Now()
	val, err := c.Do(ctx, args...).Result()
	dur := time.Since(t0).Milliseconds()
	if err != nil {
		if errors.Is(err, redis.Nil) {
			return RedisCmdResult{Output: "(nil)", DurationMs: dur}, nil
		}
		return RedisCmdResult{Output: "(error) " + err.Error(), DurationMs: dur}, err
	}
	return RedisCmdResult{
		Output:     formatRedisVal(val, 0),
		DurationMs: dur,
	}, nil
}

func parseRedisInfoField(info, key string) string {
	prefix := key + ":"
	for _, line := range strings.Split(info, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, prefix) {
			return strings.TrimSpace(strings.TrimPrefix(line, prefix))
		}
	}
	return ""
}

func splitShellArgs(line string) ([]string, error) {
	var args []string
	var cur strings.Builder
	var quote rune
	inToken := false
	runes := []rune(line)
	for i := 0; i < len(runes); i++ {
		ch := runes[i]
		if quote != 0 {
			if ch == '\\' && quote == '"' && i+1 < len(runes) {
				i++
				cur.WriteRune(runes[i])
				continue
			}
			if ch == quote {
				quote = 0
				continue
			}
			cur.WriteRune(ch)
			continue
		}
		switch ch {
		case '"', '\'':
			quote = ch
			inToken = true
		case ' ', '\t', '\r', '\n':
			if inToken {
				args = append(args, cur.String())
				cur.Reset()
				inToken = false
			}
		default:
			cur.WriteRune(ch)
			inToken = true
		}
	}
	if quote != 0 {
		return nil, apperr.New("dbclient.redis_unclosed_quote", "the command has an unclosed quote")
	}
	if inToken {
		args = append(args, cur.String())
	}
	return args, nil
}

func formatRedisVal(v any, depth int) string {
	if v == nil {
		return "(nil)"
	}
	indent := strings.Repeat("  ", depth)
	switch x := v.(type) {
	case string:
		return x
	case []byte:
		return string(x)
	case int64, float64, bool:
		return fmt.Sprint(x)
	case []any:
		if len(x) == 0 {
			return "(empty array)"
		}
		var sb strings.Builder
		for i, item := range x {
			if i > 0 {
				sb.WriteByte('\n')
			}
			sb.WriteString(fmt.Sprintf("%s%d) %s", indent, i+1, formatRedisVal(item, depth+1)))
		}
		return sb.String()
	case map[any]any:
		var sb strings.Builder
		i := 0
		for k, val := range x {
			if i > 0 {
				sb.WriteByte('\n')
			}
			sb.WriteString(fmt.Sprintf("%s%v => %s", indent, k, formatRedisVal(val, depth+1)))
			i++
		}
		return sb.String()
	default:
		return fmt.Sprint(x)
	}
}
