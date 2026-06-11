package redis

import (
	"fmt"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/dtm-labs/dtm/client/dtmcli/dtmimp"
	"github.com/dtm-labs/dtm/dtmsvr/storage"
	"github.com/dtm-labs/dtm/dtmutil"
	goredis "github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
)

func setupTestRedis(t *testing.T) {
	t.Helper()
	mr := miniredis.RunT(t)
	once.Do(func() {}) // consume once so redisGet won't override our client
	rdb = goredis.NewClient(&goredis.Options{Addr: mr.Addr()})
	conf.Store.RedisPrefix = "test"
	conf.Store.DataExpire = 3600
}

// injectNoiseKeys inserts non-matching keys to force SCAN into multiple iterations.
func injectNoiseKeys(t *testing.T, count int) {
	t.Helper()
	r := redisGet()
	for i := 0; i < count; i++ {
		err := r.Set(ctx, fmt.Sprintf("test_noise_%d", i), "x", 0).Err()
		assert.NoError(t, err)
	}
}

func seedGlobals(t *testing.T, count int, status, transType string) {
	t.Helper()
	r := redisGet()
	for i := 0; i < count; i++ {
		now := time.Now()
		gid := fmt.Sprintf("%s_%s_%03d", status, transType, i)
		g := storage.TransGlobalStore{
			ModelBase:  dtmutil.ModelBase{CreateTime: &now, UpdateTime: &now},
			Gid:       gid,
			TransType: transType,
			Status:    status,
		}
		key := conf.Store.RedisPrefix + "_g_" + gid
		err := r.Set(ctx, key, dtmimp.MustMarshalString(g), 0).Err()
		assert.NoError(t, err)
	}
}

func seedKVs(t *testing.T, cat string, count int) {
	t.Helper()
	r := redisGet()
	for i := 0; i < count; i++ {
		now := time.Now()
		kv := storage.KVStore{
			ModelBase: dtmutil.ModelBase{CreateTime: &now, UpdateTime: &now},
			Cat:      cat,
			K:        fmt.Sprintf("key_%03d", i),
			V:        fmt.Sprintf("val_%03d", i),
			Version:  1,
		}
		key := fmt.Sprintf("%s_kv_%s_%s", conf.Store.RedisPrefix, cat, kv.K)
		err := r.Set(ctx, key, dtmimp.MustMarshalString(kv), 0).Err()
		assert.NoError(t, err)
	}
}

// TestScanTransGlobalStores_FilterDoesNotShrinkLimit verifies that applying
// filter conditions does not cause fewer results than limit when enough
// matching records exist.  Noise keys force SCAN into multiple rounds,
// which triggers the old bug where `limit` was decremented by the
// cumulative collected count on every iteration.
func TestScanTransGlobalStores_FilterDoesNotShrinkLimit(t *testing.T) {
	setupTestRedis(t)
	s := &Store{}

	injectNoiseKeys(t, 200)
	seedGlobals(t, 10, "submitted", "saga")
	seedGlobals(t, 10, "succeed", "saga")

	pos := ""
	results := s.ScanTransGlobalStores(&pos, 8, storage.TransGlobalScanCondition{
		Status: "submitted",
	})

	assert.Equal(t, 8, len(results), "should return exactly limit results when enough matching records exist")
	for _, g := range results {
		assert.Equal(t, "submitted", g.Status)
	}
}

// TestScanTransGlobalStores_ResultsCappedAtLimit verifies that when SCAN
// returns more keys than limit in a single round (as miniredis does),
// the result set is correctly capped at limit.
func TestScanTransGlobalStores_ResultsCappedAtLimit(t *testing.T) {
	setupTestRedis(t)
	s := &Store{}

	seedGlobals(t, 20, "submitted", "saga")

	pos := ""
	results := s.ScanTransGlobalStores(&pos, 5, storage.TransGlobalScanCondition{})

	assert.Equal(t, 5, len(results), "results should be capped at limit even when SCAN returns all keys")
}

// TestScanTransGlobalStores_ResultsCappedWithFilter verifies that the cap
// applies after filtering: with 20 matching and 20 non-matching records,
// requesting limit=7 with a filter must return exactly 7.
func TestScanTransGlobalStores_ResultsCappedWithFilter(t *testing.T) {
	setupTestRedis(t)
	s := &Store{}

	seedGlobals(t, 20, "submitted", "saga")
	seedGlobals(t, 20, "succeed", "saga")

	pos := ""
	results := s.ScanTransGlobalStores(&pos, 7, storage.TransGlobalScanCondition{
		Status: "submitted",
	})

	assert.Equal(t, 7, len(results), "should return exactly limit matching records")
	for _, g := range results {
		assert.Equal(t, "submitted", g.Status)
	}
}

// TestScanTransGlobalStores_LimitExceedsTotal verifies that when limit is
// larger than the total number of records, all records are returned and
// position is reset to empty.
func TestScanTransGlobalStores_LimitExceedsTotal(t *testing.T) {
	setupTestRedis(t)
	s := &Store{}

	seedGlobals(t, 3, "submitted", "saga")

	pos := ""
	results := s.ScanTransGlobalStores(&pos, 10, storage.TransGlobalScanCondition{})

	assert.Equal(t, 3, len(results))
	assert.Equal(t, "", pos, "position should be empty when all records are returned")
}

// TestScanTransGlobalStores_Empty verifies empty scan on empty store.
func TestScanTransGlobalStores_Empty(t *testing.T) {
	setupTestRedis(t)
	s := &Store{}

	pos := ""
	results := s.ScanTransGlobalStores(&pos, 10, storage.TransGlobalScanCondition{})

	assert.Equal(t, 0, len(results))
	assert.Equal(t, "", pos)
}

// TestScanTransGlobalStores_MultipleFiltersWithNoise verifies that combining
// multiple filter conditions with noise keys returns the correct count.
func TestScanTransGlobalStores_MultipleFiltersWithNoise(t *testing.T) {
	setupTestRedis(t)
	s := &Store{}

	injectNoiseKeys(t, 200)
	seedGlobals(t, 8, "submitted", "saga")
	seedGlobals(t, 8, "submitted", "tcc")
	seedGlobals(t, 8, "succeed", "saga")

	pos := ""
	results := s.ScanTransGlobalStores(&pos, 6, storage.TransGlobalScanCondition{
		Status:    "submitted",
		TransType: "saga",
	})

	assert.Equal(t, 6, len(results), "should return limit results when enough matching records exist")
	for _, g := range results {
		assert.Equal(t, "submitted", g.Status)
		assert.Equal(t, "saga", g.TransType)
	}
}

// TestScanKV_FilterDoesNotShrinkLimit verifies ScanKV pagination with noise.
func TestScanKV_FilterDoesNotShrinkLimit(t *testing.T) {
	setupTestRedis(t)
	s := &Store{}

	injectNoiseKeys(t, 200)
	seedKVs(t, "mycat", 15)

	pos := ""
	results := s.ScanKV("mycat", &pos, 10)

	assert.Equal(t, 10, len(results), "should return exactly limit KV records")
}

// TestScanKV_ResultsCappedAtLimit verifies that ScanKV caps results at limit
// when SCAN returns all matching keys in one round.
func TestScanKV_ResultsCappedAtLimit(t *testing.T) {
	setupTestRedis(t)
	s := &Store{}

	seedKVs(t, "mycat", 15)

	pos := ""
	results := s.ScanKV("mycat", &pos, 5)

	assert.Equal(t, 5, len(results), "results should be capped at limit")
}

// TestScanKV_Empty verifies empty scan on empty store.
func TestScanKV_Empty(t *testing.T) {
	setupTestRedis(t)
	s := &Store{}

	pos := ""
	results := s.ScanKV("mycat", &pos, 10)

	assert.Equal(t, 0, len(results))
	assert.Equal(t, "", pos)
}
