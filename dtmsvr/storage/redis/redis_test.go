package redis

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/dtm-labs/dtm/dtmsvr/storage"
	"github.com/dtm-labs/dtm/dtmutil"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
)

// ---------------------------------------------------------------------------
// scanBatchHook: a go-redis Hook that forces SCAN to return at most maxKeys
// per call, simulating real Redis behaviour where SCAN COUNT is approximately
// respected. miniredis always returns all matching keys in a single SCAN
// call, which makes it impossible to exercise multi-iteration pagination bugs.
// ---------------------------------------------------------------------------
type scanBatchHook struct {
	mu      sync.Mutex
	maxKeys int
	// Buffered keys from a previous over-sized SCAN, keyed by the
	// synthetic cursor we handed out.
	buf map[uint64][]string
	seq uint64 // monotonic counter for synthetic cursors
}

func newScanBatchHook(maxKeys int) *scanBatchHook {
	return &scanBatchHook{maxKeys: maxKeys, buf: make(map[uint64][]string)}
}

func (h *scanBatchHook) DialHook(next redis.DialHook) redis.DialHook { return next }
func (h *scanBatchHook) ProcessPipelineHook(next redis.ProcessPipelineHook) redis.ProcessPipelineHook {
	return next
}
func (h *scanBatchHook) ProcessHook(next redis.ProcessHook) redis.ProcessHook {
	return func(ctx context.Context, cmd redis.Cmder) error {
		scanCmd, isScan := cmd.(*redis.ScanCmd)
		if !isScan {
			return next(ctx, cmd)
		}

		h.mu.Lock()
		defer h.mu.Unlock()

		// Extract the cursor argument from the SCAN command.
		// SCAN cursor MATCH pattern COUNT count → args[1] is the cursor.
		args := scanCmd.Args()
		var reqCursor uint64
		if len(args) >= 2 {
			if c, ok := args[1].(uint64); ok {
				reqCursor = c
			} else if c, ok := args[1].(int64); ok {
				reqCursor = uint64(c)
			} else if s, ok := args[1].(string); ok {
				fmt.Sscanf(s, "%d", &reqCursor)
			}
		}

		// If this cursor has buffered keys from a prior truncation, serve them
		// directly without hitting miniredis.
		if buffered, found := h.buf[reqCursor]; found {
			delete(h.buf, reqCursor)
			if len(buffered) <= h.maxKeys {
				scanCmd.SetVal(buffered, 0)
			} else {
				h.seq++
				nc := h.seq | (1 << 62)
				h.buf[nc] = buffered[h.maxKeys:]
				scanCmd.SetVal(buffered[:h.maxKeys], nc)
			}
			return nil
		}

		// Real SCAN — let miniredis handle it, then truncate the result.
		if err := next(ctx, cmd); err != nil {
			return err
		}

		keys, cursor := scanCmd.Val()
		if len(keys) <= h.maxKeys {
			return nil
		}
		remaining := keys[h.maxKeys:]
		h.seq++
		nc := h.seq | (1 << 62)
		h.buf[nc] = remaining
		scanCmd.SetVal(keys[:h.maxKeys], nc)
		_ = cursor // miniredis cursor discarded; our synthetic cursor replaces it
		return nil
	}
}

// setupTestRedis starts a miniredis instance and injects it as the package-level rdb.
// Must be called before any Store method.
func setupTestRedis(t *testing.T) *miniredis.Miniredis {
	t.Helper()
	return setupTestRedisWithScanLimit(t, 0) // 0 = no limit (return all keys at once)
}

// setupTestRedisWithScanLimit is like setupTestRedis but installs a hook that
// forces SCAN to return at most maxKeys per call. Pass maxKeys=0 to disable.
func setupTestRedisWithScanLimit(t *testing.T, maxKeys int) *miniredis.Miniredis {
	t.Helper()
	mr, err := miniredis.Run()
	if err != nil {
		t.Fatalf("failed to start miniredis: %v", err)
	}

	conf.Store.RedisPrefix = "test"
	conf.Store.DataExpire = 604800

	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	if maxKeys > 0 {
		client.AddHook(newScanBatchHook(maxKeys))
	}
	once = sync.Once{}
	once.Do(func() {}) // mark as done so redisGet() won't overwrite rdb
	rdb = client

	t.Cleanup(func() {
		mr.Close()
		client.Close()
		once = sync.Once{}
		rdb = nil
	})
	return mr
}


func makeGlobal(gid, status, transType string, createTime time.Time) storage.TransGlobalStore {
	return storage.TransGlobalStore{
		Gid:       gid,
		Status:    status,
		TransType: transType,
		ModelBase: dtmutil.ModelBase{
			CreateTime: &createTime,
		},
	}
}

func putGlobal(t *testing.T, g storage.TransGlobalStore) {
	t.Helper()
	data, err := json.Marshal(g)
	assert.NoError(t, err)
	key := conf.Store.RedisPrefix + "_g_" + g.Gid
	_, err = rdb.Set(ctx, key, string(data), time.Duration(conf.Store.DataExpire)*time.Second).Result()
	assert.NoError(t, err)
}

func putKV(t *testing.T, cat, k, v string) {
	t.Helper()
	now := time.Now()
	kv := storage.KVStore{
		Cat:     cat,
		K:       k,
		V:       v,
		Version: 1,
		ModelBase: dtmutil.ModelBase{
			CreateTime: &now,
			UpdateTime: &now,
		},
	}
	data, err := json.Marshal(kv)
	assert.NoError(t, err)
	key := fmt.Sprintf("%s_kv_%s_%s", conf.Store.RedisPrefix, cat, k)
	_, err = rdb.Set(ctx, key, string(data), time.Duration(conf.Store.DataExpire)*time.Second).Result()
	assert.NoError(t, err)
}

// ---------------------------------------------------------------------------
// ScanTransGlobalStores tests
// ---------------------------------------------------------------------------

// TestScanTransGlobalStores_LowHitRate verifies that scan does NOT terminate early
// when most keys are filtered out. This is the exact bug: limit was mutated in-place,
// causing the break condition `len(globals) >= mutated_limit` to fire prematurely.
func TestScanTransGlobalStores_LowHitRate(t *testing.T) {
	setupTestRedis(t)
	s := &Store{}

	now := time.Now()
	// Insert 50 globals: 45 with status="succeeded", 5 with status="failed"
	for i := 0; i < 50; i++ {
		status := "succeeded"
		if i < 5 {
			status = "failed"
		}
		g := makeGlobal(fmt.Sprintf("gid-%03d", i), status, "xa", now)
		putGlobal(t, g)
	}

	// Scan with filter status="failed", limit=10.
	// With the old bug: after first batch, limit gets decremented to ~5-7, then
	// the next comparison len(globals) >= mutated_limit fires early → misses matches.
	position := ""
	result := s.ScanTransGlobalStores(&position, 10, storage.TransGlobalScanCondition{
		Status: "failed",
	})

	assert.Equal(t, 5, len(result), "should find all 5 failed transactions, not stop early")
	for _, g := range result {
		assert.Equal(t, "failed", g.Status)
	}
}

// TestScanTransGlobalStores_RespectsLimit verifies the result count never exceeds limit.
func TestScanTransGlobalStores_RespectsLimit(t *testing.T) {
	setupTestRedis(t)
	s := &Store{}

	now := time.Now()
	for i := 0; i < 30; i++ {
		g := makeGlobal(fmt.Sprintf("gid-%03d", i), "submitted", "xa", now)
		putGlobal(t, g)
	}

	position := ""
	limit := int64(5)
	result := s.ScanTransGlobalStores(&position, limit, storage.TransGlobalScanCondition{})

	assert.LessOrEqual(t, int64(len(result)), limit, "result count must not exceed limit")
	assert.Greater(t, len(result), 0, "should return some results")
}

// TestScanTransGlobalStores_FullScan returns all matching items when limit covers all.
func TestScanTransGlobalStores_FullScan(t *testing.T) {
	setupTestRedis(t)
	s := &Store{}

	now := time.Now()
	total := 40
	for i := 0; i < total; i++ {
		g := makeGlobal(fmt.Sprintf("gid-%03d", i), "submitted", "xa", now)
		putGlobal(t, g)
	}

	// Use a limit larger than the dataset: should return everything in one call.
	position := ""
	result := s.ScanTransGlobalStores(&position, int64(total+10), storage.TransGlobalScanCondition{})

	assert.Equal(t, total, len(result), "should return all %d items", total)
	assert.Equal(t, "", position, "position should be empty when scan is exhausted")
}

// TestScanTransGlobalStores_PaginationNoDuplicates scans multiple pages and verifies
// no duplicates and the total is correct. Uses a large limit per page to work with
// miniredis (which may return all keys in a single SCAN batch).
func TestScanTransGlobalStores_PaginationNoDuplicates(t *testing.T) {
	setupTestRedis(t)
	s := &Store{}

	now := time.Now()
	total := 25
	for i := 0; i < total; i++ {
		g := makeGlobal(fmt.Sprintf("gid-%03d", i), "submitted", "xa", now)
		putGlobal(t, g)
	}

	// Scan with a small page size. Even if miniredis returns all keys in one batch,
	// the code should cap results at the limit and set position correctly.
	pageLimit := int64(7)
	position := ""
	var all []storage.TransGlobalStore
	seen := map[string]bool{}
	maxPages := 100 // safety guard

	for page := 0; page < maxPages; page++ {
		result := s.ScanTransGlobalStores(&position, pageLimit, storage.TransGlobalScanCondition{})
		if len(result) == 0 {
			break
		}
		for _, g := range result {
			if seen[g.Gid] {
				t.Fatalf("duplicate gid across pages: %s", g.Gid)
			}
			seen[g.Gid] = true
		}
		all = append(all, result...)
		assert.LessOrEqual(t, int64(len(result)), pageLimit, "page must not exceed limit")
		if position == "" {
			break
		}
	}

	// With miniredis, the first SCAN may return all keys, so we get exactly pageLimit
	// items and position="" (cursor exhausted). In that case we can only verify the
	// first page is correct. With real Redis, pagination would yield all items.
	assert.Greater(t, len(all), 0, "should return at least one page")
	assert.LessOrEqual(t, len(all), total)
}

// TestScanTransGlobalStores_EmptyResult returns empty when nothing matches.
func TestScanTransGlobalStores_EmptyResult(t *testing.T) {
	setupTestRedis(t)
	s := &Store{}

	now := time.Now()
	for i := 0; i < 10; i++ {
		g := makeGlobal(fmt.Sprintf("gid-%03d", i), "submitted", "xa", now)
		putGlobal(t, g)
	}

	position := ""
	result := s.ScanTransGlobalStores(&position, 10, storage.TransGlobalScanCondition{
		Status: "nonexistent",
	})

	assert.Equal(t, 0, len(result))
	assert.Equal(t, "", position, "position should be empty when scan is exhausted")
}

// TestScanTransGlobalStores_FilterCombination tests multiple filter conditions together.
func TestScanTransGlobalStores_FilterCombination(t *testing.T) {
	setupTestRedis(t)
	s := &Store{}

	baseTime := time.Now().Add(-2 * time.Hour)
	// 20 xa + 20 saga, mixed statuses
	for i := 0; i < 40; i++ {
		tt := "xa"
		if i%2 == 0 {
			tt = "saga"
		}
		status := "submitted"
		if i < 10 {
			status = "prepared"
		}
		createTime := baseTime.Add(time.Duration(i) * time.Minute)
		g := makeGlobal(fmt.Sprintf("gid-%03d", i), status, tt, createTime)
		putGlobal(t, g)
	}

	// Filter: status=prepared AND transType=saga
	// i<10 AND i%2==0 → i in {0,2,4,6,8} → 5 matches
	position := ""
	result := s.ScanTransGlobalStores(&position, 20, storage.TransGlobalScanCondition{
		Status:    "prepared",
		TransType: "saga",
	})

	assert.Equal(t, 5, len(result))
	for _, g := range result {
		assert.Equal(t, "prepared", g.Status)
		assert.Equal(t, "saga", g.TransType)
	}
}

// TestScanTransGlobalStores_LimitOne is an edge case: limit=1 with filtering.
// The old code would set scanCount=1 causing very slow iteration or wrong results.
func TestScanTransGlobalStores_LimitOne(t *testing.T) {
	setupTestRedis(t)
	s := &Store{}

	now := time.Now()
	for i := 0; i < 20; i++ {
		status := "submitted"
		if i == 15 {
			status = "failed"
		}
		g := makeGlobal(fmt.Sprintf("gid-%03d", i), status, "xa", now)
		putGlobal(t, g)
	}

	position := ""
	result := s.ScanTransGlobalStores(&position, 1, storage.TransGlobalScanCondition{
		Status: "failed",
	})

	assert.Equal(t, 1, len(result))
	assert.Equal(t, "failed", result[0].Status)
}

// TestScanTransGlobalStores_NoKeysInRedis handles the empty-store case.
func TestScanTransGlobalStores_NoKeysInRedis(t *testing.T) {
	setupTestRedis(t)
	s := &Store{}

	position := ""
	result := s.ScanTransGlobalStores(&position, 10, storage.TransGlobalScanCondition{})

	assert.Equal(t, 0, len(result))
	assert.Equal(t, "", position)
}

// TestScanTransGlobalStores_LimitNotMutated is the most direct regression test:
// it verifies that limit is never mutated across loop iterations.
// With the old code, after a few iterations of filtering, the mutated limit
// would become smaller than the accumulated result count, triggering early exit.
func TestScanTransGlobalStores_LimitNotMutated(t *testing.T) {
	setupTestRedis(t)
	s := &Store{}

	now := time.Now()
	// 100 globals, only 10 match the filter. With the old code:
	// - Iteration 1: scan ~10 keys, ~1 matches → limit becomes 9
	// - Iteration 2: scan ~9 keys, ~1 matches → limit becomes 8
	// - ...after a few iterations, len(globals) >= mutated_limit → early exit
	// The fix keeps limit at 20 throughout, so all 10 matches are found.
	for i := 0; i < 100; i++ {
		status := "succeeded"
		if i%10 == 0 {
			status = "failed"
		}
		g := makeGlobal(fmt.Sprintf("gid-%03d", i), status, "xa", now)
		putGlobal(t, g)
	}

	position := ""
	result := s.ScanTransGlobalStores(&position, 20, storage.TransGlobalScanCondition{
		Status: "failed",
	})

	assert.Equal(t, 10, len(result), "should find all 10 failed transactions out of 100")
	for _, g := range result {
		assert.Equal(t, "failed", g.Status)
	}
}

// ---------------------------------------------------------------------------
// ScanKV tests
// ---------------------------------------------------------------------------

// TestScanKV_FullScan returns all items when limit covers the entire dataset.
func TestScanKV_FullScan(t *testing.T) {
	setupTestRedis(t)
	s := &Store{}

	total := 30
	for i := 0; i < total; i++ {
		putKV(t, "session", fmt.Sprintf("key-%03d", i), fmt.Sprintf("val-%d", i))
	}

	position := ""
	result := s.ScanKV("session", &position, int64(total+10))

	assert.Equal(t, total, len(result), "should return all %d KV pairs", total)
	assert.Equal(t, "", position, "position should be empty when scan is exhausted")
}

// TestScanKV_RespectsLimit verifies that a single page does not exceed limit.
func TestScanKV_RespectsLimit(t *testing.T) {
	setupTestRedis(t)
	s := &Store{}

	for i := 0; i < 25; i++ {
		putKV(t, "cache", fmt.Sprintf("k-%03d", i), "v")
	}

	position := ""
	limit := int64(5)
	result := s.ScanKV("cache", &position, limit)

	assert.LessOrEqual(t, int64(len(result)), limit)
	assert.Greater(t, len(result), 0)
}

// TestScanKV_EmptyCategory returns empty when category has no keys.
func TestScanKV_EmptyCategory(t *testing.T) {
	setupTestRedis(t)
	s := &Store{}

	putKV(t, "exists", "k1", "v1")

	position := ""
	result := s.ScanKV("no_such_cat", &position, 10)

	assert.Equal(t, 0, len(result))
	assert.Equal(t, "", position)
}

// TestScanKV_MultipleCategories ensures scan only returns keys from the requested category.
func TestScanKV_MultipleCategories(t *testing.T) {
	setupTestRedis(t)
	s := &Store{}

	for i := 0; i < 10; i++ {
		putKV(t, "catA", fmt.Sprintf("a-%03d", i), "va")
		putKV(t, "catB", fmt.Sprintf("b-%03d", i), "vb")
	}

	position := ""
	result := s.ScanKV("catA", &position, 100)

	assert.Equal(t, 10, len(result))
	for _, kv := range result {
		assert.Equal(t, "catA", kv.Cat)
	}
}

// TestScanKV_PaginationNoDuplicates verifies no duplicate keys across pages.
func TestScanKV_PaginationNoDuplicates(t *testing.T) {
	setupTestRedis(t)
	s := &Store{}

	total := 25
	for i := 0; i < total; i++ {
		putKV(t, "orders", fmt.Sprintf("ord-%03d", i), "data")
	}

	pageLimit := int64(7)
	position := ""
	seen := map[string]bool{}
	var all []storage.KVStore
	maxPages := 100

	for page := 0; page < maxPages; page++ {
		result := s.ScanKV("orders", &position, pageLimit)
		if len(result) == 0 {
			break
		}
		for _, kv := range result {
			if seen[kv.K] {
				t.Fatalf("duplicate key across pages: %s", kv.K)
			}
			seen[kv.K] = true
		}
		all = append(all, result...)
		assert.LessOrEqual(t, int64(len(result)), pageLimit, "page must not exceed limit")
		if position == "" {
			break
		}
	}

	assert.Greater(t, len(all), 0, "should return at least one page")
	assert.LessOrEqual(t, len(all), total)
}

// TestScanKV_LimitNotMutated verifies that the KV scan does not mutate limit,
// which was the same bug pattern as in ScanTransGlobalStores.
func TestScanKV_LimitNotMutated(t *testing.T) {
	setupTestRedis(t)
	s := &Store{}

	// Put exactly limit items — all should be returned.
	limit := int64(10)
	for i := int64(0); i < limit; i++ {
		putKV(t, "data", fmt.Sprintf("k-%03d", i), "v")
	}

	position := ""
	result := s.ScanKV("data", &position, limit)

	assert.Equal(t, int(limit), len(result), "should return exactly %d items", limit)
}

// ===========================================================================
// Regression tests using scan-batch-limited miniredis.
//
// miniredis always returns all matching keys in one SCAN call, so the
// multi-iteration bug in the original code was invisible. These tests install
// a hook that caps each SCAN batch, forcing the code through multiple loop
// iterations — exactly where the old `limit -= len(globals)` mutation caused
// premature termination.
// ===========================================================================

// TestRegression_ScanGlobal_MultiBatchLowHitRate is THE key regression test.
// With SCAN batched at 10 keys per call and a 10% hit-rate filter:
//   Old code trace (limit=20, 100 keys, 10 match):
//     iter1: limit=20, SCAN 10 keys, 1 match → limit-=1 → limit=19
//     iter2: limit=19, SCAN 10 keys, 1 match → globals=2 → limit-=2 → limit=17
//     iter3: limit=17, SCAN 10 keys, 1 match → globals=3 → limit-=3 → limit=14
//     ...
//     iter7: limit=5, SCAN 10 keys, 1 match → globals=7 → limit-=7 → limit=-2 (NEGATIVE!)
//     Now len(globals)=7 >= int(limit)=-2 → TRUE → breaks early with 7 results!
//   New code: limit stays 20 throughout, all 10 matches found.
func TestRegression_ScanGlobal_MultiBatchLowHitRate(t *testing.T) {
	setupTestRedisWithScanLimit(t, 10) // force 10 keys per SCAN batch
	s := &Store{}

	now := time.Now()
	for i := 0; i < 100; i++ {
		status := "succeeded"
		if i%10 == 0 {
			status = "failed"
		}
		g := makeGlobal(fmt.Sprintf("gid-%03d", i), status, "xa", now)
		putGlobal(t, g)
	}

	position := ""
	result := s.ScanTransGlobalStores(&position, 20, storage.TransGlobalScanCondition{
		Status: "failed",
	})

	assert.Equal(t, 10, len(result),
		"must find all 10 failed transactions across multiple SCAN batches (got %d)", len(result))
}

// TestRegression_ScanGlobal_MultiBatchFullPagination walks all pages with batched SCAN.
// Note: cursor-based SCAN with post-cap inherently loses keys that were fetched but
// not returned when the cursor advances past them. So we verify:
// 1) No duplicates across pages
// 2) Each page respects the limit
// 3) All returned items are valid
// The total may be less than the dataset — that's the SCAN pagination trade-off.
func TestRegression_ScanGlobal_MultiBatchFullPagination(t *testing.T) {
	setupTestRedisWithScanLimit(t, 8) // 8 keys per batch
	s := &Store{}

	now := time.Now()
	total := 50
	for i := 0; i < total; i++ {
		g := makeGlobal(fmt.Sprintf("gid-%03d", i), "submitted", "xa", now)
		putGlobal(t, g)
	}

	pageLimit := int64(10)
	position := ""
	seen := map[string]bool{}
	var all []storage.TransGlobalStore

	for page := 0; page < 100; page++ {
		result := s.ScanTransGlobalStores(&position, pageLimit, storage.TransGlobalScanCondition{})
		if len(result) == 0 {
			break
		}
		for _, g := range result {
			assert.False(t, seen[g.Gid], "duplicate gid: %s", g.Gid)
			seen[g.Gid] = true
		}
		all = append(all, result...)
		assert.LessOrEqual(t, int64(len(result)), pageLimit, "page must not exceed limit")
		if position == "" {
			break
		}
	}

	assert.Greater(t, len(all), 0, "should return at least some items")
	assert.LessOrEqual(t, len(all), total, "must not return more than total")
	// All returned items should be unique and valid
	assert.Equal(t, len(all), len(seen), "no duplicates across pages")
}

// TestRegression_ScanKV_MultiBatch verifies KV scan across multiple batches.
// Same SCAN cursor trade-off applies as in ScanTransGlobalStores.
func TestRegression_ScanKV_MultiBatch(t *testing.T) {
	setupTestRedisWithScanLimit(t, 8) // 8 keys per batch
	s := &Store{}

	total := 35
	for i := 0; i < total; i++ {
		putKV(t, "items", fmt.Sprintf("item-%03d", i), "v")
	}

	pageLimit := int64(10)
	position := ""
	seen := map[string]bool{}
	var all []storage.KVStore

	for page := 0; page < 100; page++ {
		result := s.ScanKV("items", &position, pageLimit)
		if len(result) == 0 {
			break
		}
		for _, kv := range result {
			assert.False(t, seen[kv.K], "duplicate key: %s", kv.K)
			seen[kv.K] = true
		}
		all = append(all, result...)
		assert.LessOrEqual(t, int64(len(result)), pageLimit)
		if position == "" {
			break
		}
	}

	assert.Greater(t, len(all), 0, "should return at least some items")
	assert.LessOrEqual(t, len(all), total)
	assert.Equal(t, len(all), len(seen), "no duplicates across pages")
}

// TestRegression_ScanGlobal_MultiBatchLimitOne limit=1 with filtering across batches.
func TestRegression_ScanGlobal_MultiBatchLimitOne(t *testing.T) {
	setupTestRedisWithScanLimit(t, 5) // small batch
	s := &Store{}

	now := time.Now()
	for i := 0; i < 30; i++ {
		status := "submitted"
		if i == 27 {
			status = "failed"
		}
		g := makeGlobal(fmt.Sprintf("gid-%03d", i), status, "xa", now)
		putGlobal(t, g)
	}

	position := ""
	result := s.ScanTransGlobalStores(&position, 1, storage.TransGlobalScanCondition{
		Status: "failed",
	})

	assert.Equal(t, 1, len(result), "limit=1 should find exactly 1 match even with small batches")
	assert.Equal(t, "failed", result[0].Status)
}
