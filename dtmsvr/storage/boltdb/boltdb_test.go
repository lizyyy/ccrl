/*
 * Copyright (c) 2021 yedf. All rights reserved.
 * Use of this source code is governed by a BSD-style
 * license that can be found in the LICENSE file.
 */

package boltdb

import (
	"path"
	"testing"
	"time"

	ga "github.com/onsi/gomega"
	bolt "go.etcd.io/bbolt"

	"github.com/dtm-labs/dtm/client/dtmcli/dtmimp"
	"github.com/dtm-labs/dtm/dtmsvr/storage"
)

func TestInitializeBuckets(t *testing.T) {
	t.Run("normal test", func(t *testing.T) {
		g := ga.NewWithT(t)
		db, err := bolt.Open(path.Join(t.TempDir(), "./test.bolt"), 0666, &bolt.Options{Timeout: 1 * time.Second})
		g.Expect(err).ToNot(ga.HaveOccurred())
		defer db.Close()

		err = initializeBuckets(db)
		g.Expect(err).ToNot(ga.HaveOccurred())

		actualBuckets := [][]byte{}
		err = db.View(func(t *bolt.Tx) error {
			return t.ForEach(func(name []byte, _ *bolt.Bucket) error {
				actualBuckets = append(actualBuckets, name)
				return nil
			})
		})
		g.Expect(err).ToNot(ga.HaveOccurred())

		g.Expect(actualBuckets).To(ga.Equal(allBuckets))
	})
}

func TestCleanupExpiredData(t *testing.T) {
	t.Run("negative expired seconds", func(t *testing.T) {
		g := ga.NewWithT(t)
		db, err := bolt.Open(path.Join(t.TempDir(), "./test.bolt"), 0666, &bolt.Options{Timeout: 1 * time.Second})
		g.Expect(err).ToNot(ga.HaveOccurred())
		defer db.Close()

		err = cleanupExpiredData(-1*time.Second, db)
		g.Expect(err).ToNot(ga.HaveOccurred())
	})

	t.Run("nil global bucket", func(t *testing.T) {
		g := ga.NewWithT(t)
		db, err := bolt.Open(path.Join(t.TempDir(), "./test.bolt"), 0666, &bolt.Options{Timeout: 1 * time.Second})
		g.Expect(err).ToNot(ga.HaveOccurred())
		defer db.Close()

		err = cleanupExpiredData(time.Second, db)
		g.Expect(err).ToNot(ga.HaveOccurred())
	})

	t.Run("normal test", func(t *testing.T) {
		g := ga.NewWithT(t)
		db, err := bolt.Open(path.Join(t.TempDir(), "./test.bolt"), 0666, &bolt.Options{Timeout: 1 * time.Second})
		g.Expect(err).ToNot(ga.HaveOccurred())
		defer db.Close()

		// Initialize data
		err = initializeBuckets(db)
		g.Expect(err).ToNot(ga.HaveOccurred())

		err = db.Update(func(t *bolt.Tx) error {
			doneTime := time.Now().Add(-10 * time.Minute)

			gids := []string{"gid0", "gid1", "gid2"}
			gidDatas := []storage.TransGlobalStore{
				{}, // not finished
				{
					FinishTime: &doneTime,
				},
				{
					RollbackTime: &doneTime,
				},
			}
			bucket := t.Bucket(bucketGlobal)
			for i := 0; i < len(gids); i++ {
				err = bucket.Put([]byte(gids[i]), dtmimp.MustMarshal(gidDatas[i]))
				if err != nil {
					return err
				}
			}

			return nil
		})
		g.Expect(err).ToNot(ga.HaveOccurred())

		err = cleanupExpiredData(time.Minute, db)
		g.Expect(err).ToNot(ga.HaveOccurred())

		actualGids := []string{}
		err = db.View(func(t *bolt.Tx) error {
			cursor := t.Bucket(bucketGlobal).Cursor()
			for k, _ := cursor.First(); k != nil; k, _ = cursor.Next() {
				actualGids = append(actualGids, string(k))
			}
			return nil
		})
		g.Expect(err).ToNot(ga.HaveOccurred())
		g.Expect(actualGids).To(ga.Equal([]string{"gid0"}))
	})
}

func TestCleanupGlobalWithGids(t *testing.T) {
	t.Run("nil bucket", func(t *testing.T) {
		g := ga.NewWithT(t)
		db, err := bolt.Open(path.Join(t.TempDir(), "./test.bolt"), 0666, &bolt.Options{Timeout: 1 * time.Second})
		g.Expect(err).ToNot(ga.HaveOccurred())
		defer db.Close()

		err = db.Update(func(t *bolt.Tx) error {
			cleanupGlobalWithGids(t, nil)
			return nil
		})
		g.Expect(err).ToNot(ga.HaveOccurred())
	})

	t.Run("normal test", func(t *testing.T) {
		g := ga.NewWithT(t)
		db, err := bolt.Open(path.Join(t.TempDir(), "./test.bolt"), 0666, &bolt.Options{Timeout: 1 * time.Second})
		g.Expect(err).ToNot(ga.HaveOccurred())
		defer db.Close()

		// Initialize data
		err = db.Update(func(t *bolt.Tx) error {
			bucket, err := t.CreateBucketIfNotExists(bucketGlobal)
			if err != nil {
				return err
			}

			keys := []string{"k1", "k2", "k3"}
			datas := []string{"data1", "data2", "data3"}
			for i := 0; i < len(keys); i++ {
				err = bucket.Put([]byte(keys[i]), []byte(datas[i]))
				if err != nil {
					return err
				}
			}

			return nil
		})
		g.Expect(err).ToNot(ga.HaveOccurred())

		err = db.Update(func(t *bolt.Tx) error {
			cleanupGlobalWithGids(t, map[string]struct{}{
				"k1": {},
				"k2": {},
			})
			return nil
		})
		g.Expect(err).ToNot(ga.HaveOccurred())

		actualGids := []string{}
		err = db.View(func(t *bolt.Tx) error {
			cursor := t.Bucket(bucketGlobal).Cursor()
			for k, _ := cursor.First(); k != nil; k, _ = cursor.Next() {
				actualGids = append(actualGids, string(k))
			}
			return nil
		})
		g.Expect(err).ToNot(ga.HaveOccurred())
		g.Expect(actualGids).To(ga.Equal([]string{"k3"}))
	})
}

func TestCleanupBranchWithGids(t *testing.T) {
	t.Run("nil bucket", func(t *testing.T) {
		g := ga.NewWithT(t)
		db, err := bolt.Open(path.Join(t.TempDir(), "./test.bolt"), 0666, &bolt.Options{Timeout: 1 * time.Second})
		g.Expect(err).ToNot(ga.HaveOccurred())
		defer db.Close()

		err = db.Update(func(t *bolt.Tx) error {
			cleanupBranchWithGids(t, nil)
			return nil
		})
		g.Expect(err).ToNot(ga.HaveOccurred())
	})

	t.Run("normal test", func(t *testing.T) {
		g := ga.NewWithT(t)
		db, err := bolt.Open(path.Join(t.TempDir(), "./test.bolt"), 0666, &bolt.Options{Timeout: 1 * time.Second})
		g.Expect(err).ToNot(ga.HaveOccurred())
		defer db.Close()

		// Initialize data
		err = db.Update(func(t *bolt.Tx) error {
			bucket, err := t.CreateBucketIfNotExists(bucketBranches)
			if err != nil {
				return err
			}

			keys := []string{"a", "gid001", "gid002", "gid101", "gid201", "z"}
			datas := []storage.TransBranchStore{
				{
					Gid: "a",
				},
				{
					Gid: "gid0",
				},
				{
					Gid: "gid0",
				},
				{
					Gid: "gid1",
				},
				{
					Gid: "gid2",
				},
				{
					Gid: "z",
				},
			}
			for i := 0; i < len(keys); i++ {
				err = bucket.Put([]byte(keys[i]), dtmimp.MustMarshal(datas[i]))
				if err != nil {
					return err
				}
			}

			return nil
		})
		g.Expect(err).ToNot(ga.HaveOccurred())

		err = db.Update(func(t *bolt.Tx) error {
			cleanupBranchWithGids(t, map[string]struct{}{
				"gid0": {},
				"gid1": {},
			})
			return nil
		})
		g.Expect(err).ToNot(ga.HaveOccurred())

		actualKeys := []string{}
		err = db.View(func(t *bolt.Tx) error {
			cursor := t.Bucket(bucketBranches).Cursor()
			for k, _ := cursor.First(); k != nil; k, _ = cursor.Next() {
				actualKeys = append(actualKeys, string(k))
			}
			return nil
		})
		g.Expect(err).ToNot(ga.HaveOccurred())
		g.Expect(actualKeys).To(ga.Equal([]string{"a", "gid201", "z"}))
	})
}

func TestCleanupIndexWithGids(t *testing.T) {
	t.Run("nil bucket", func(t *testing.T) {
		g := ga.NewWithT(t)
		db, err := bolt.Open(path.Join(t.TempDir(), "./test.bolt"), 0666, &bolt.Options{Timeout: 1 * time.Second})
		g.Expect(err).ToNot(ga.HaveOccurred())
		defer db.Close()

		err = db.Update(func(t *bolt.Tx) error {
			cleanupIndexWithGids(t, nil)
			return nil
		})
		g.Expect(err).ToNot(ga.HaveOccurred())
	})

	t.Run("normal test", func(t *testing.T) {
		g := ga.NewWithT(t)
		db, err := bolt.Open(path.Join(t.TempDir(), "./test.bolt"), 0666, &bolt.Options{Timeout: 1 * time.Second})
		g.Expect(err).ToNot(ga.HaveOccurred())
		defer db.Close()

		// Initialize data
		err = db.Update(func(t *bolt.Tx) error {
			bucket, err := t.CreateBucketIfNotExists(bucketIndex)
			if err != nil {
				return err
			}

			keys := []string{"a", "0-gid0", "1-gid0", "2-gid1", "3-gid2", "z"}
			datas := []storage.TransBranchStore{
				{
					Gid: "a",
				},
				{
					Gid: "gid0",
				},
				{
					Gid: "gid0",
				},
				{
					Gid: "gid1",
				},
				{
					Gid: "gid2",
				},
				{
					Gid: "z",
				},
			}
			for i := 0; i < len(keys); i++ {
				err = bucket.Put([]byte(keys[i]), dtmimp.MustMarshal(datas[i]))
				if err != nil {
					return err
				}
			}

			return nil
		})
		g.Expect(err).ToNot(ga.HaveOccurred())

		err = db.Update(func(t *bolt.Tx) error {
			cleanupIndexWithGids(t, map[string]struct{}{
				"gid0": {},
				"gid1": {},
			})
			return nil
		})
		g.Expect(err).ToNot(ga.HaveOccurred())

		actualKeys := []string{}
		err = db.View(func(t *bolt.Tx) error {
			cursor := t.Bucket(bucketIndex).Cursor()
			for k, _ := cursor.First(); k != nil; k, _ = cursor.Next() {
				actualKeys = append(actualKeys, string(k))
			}
			return nil
		})
		g.Expect(err).ToNot(ga.HaveOccurred())
		g.Expect(actualKeys).To(ga.Equal([]string{"3-gid2", "a", "z"}))
	})
}

func TestCleanupBranchWithGids_OverlappingGidPrefix(t *testing.T) {
	g := ga.NewWithT(t)
	db, err := bolt.Open(path.Join(t.TempDir(), "./test.bolt"), 0666, &bolt.Options{Timeout: 1 * time.Second})
	g.Expect(err).ToNot(ga.HaveOccurred())
	defer db.Close()

	// gid "abc" branches: abc000, abc001
	// gid "abc0" branches: abc0000, abc0001
	// Byte-sorted order: abc000, abc0000, abc0001, abc001
	// The old code would break at abc0000 and miss abc001.
	err = db.Update(func(t *bolt.Tx) error {
		bucket, err := t.CreateBucketIfNotExists(bucketBranches)
		if err != nil {
			return err
		}
		entries := []struct {
			key string
			gid string
		}{
			{"abc000", "abc"},
			{"abc001", "abc"},
			{"abc0000", "abc0"},
			{"abc0001", "abc0"},
		}
		for _, e := range entries {
			err = bucket.Put([]byte(e.key), dtmimp.MustMarshal(storage.TransBranchStore{Gid: e.gid}))
			if err != nil {
				return err
			}
		}
		return nil
	})
	g.Expect(err).ToNot(ga.HaveOccurred())

	// Cleanup only gid "abc" — "abc0" branches must survive
	err = db.Update(func(t *bolt.Tx) error {
		cleanupBranchWithGids(t, map[string]struct{}{
			"abc": {},
		})
		return nil
	})
	g.Expect(err).ToNot(ga.HaveOccurred())

	remaining := []string{}
	err = db.View(func(t *bolt.Tx) error {
		c := t.Bucket(bucketBranches).Cursor()
		for k, _ := c.First(); k != nil; k, _ = c.Next() {
			remaining = append(remaining, string(k))
		}
		return nil
	})
	g.Expect(err).ToNot(ga.HaveOccurred())
	g.Expect(remaining).To(ga.Equal([]string{"abc0000", "abc0001"}))
}

func TestGetBranches_OverlappingGidPrefix(t *testing.T) {
	g := ga.NewWithT(t)
	db, err := bolt.Open(path.Join(t.TempDir(), "./test.bolt"), 0666, &bolt.Options{Timeout: 1 * time.Second})
	g.Expect(err).ToNot(ga.HaveOccurred())
	defer db.Close()

	err = db.Update(func(t *bolt.Tx) error {
		bucket, err := t.CreateBucketIfNotExists(bucketBranches)
		if err != nil {
			return err
		}
		entries := []struct {
			key      string
			gid      string
			branchID string
		}{
			{"abc000", "abc", "01"},
			{"abc001", "abc", "02"},
			{"abc0000", "abc0", "01"},
			{"abc0001", "abc0", "02"},
		}
		for _, e := range entries {
			err = bucket.Put([]byte(e.key), dtmimp.MustMarshal(storage.TransBranchStore{
				Gid:      e.gid,
				BranchID: e.branchID,
			}))
			if err != nil {
				return err
			}
		}
		return nil
	})
	g.Expect(err).ToNot(ga.HaveOccurred())

	// tGetBranches("abc") should return exactly 2 branches, not stop early
	err = db.View(func(t *bolt.Tx) error {
		branches := tGetBranches(t, "abc")
		g.Expect(branches).To(ga.HaveLen(2))
		g.Expect(branches[0].BranchID).To(ga.Equal("01"))
		g.Expect(branches[1].BranchID).To(ga.Equal("02"))

		// tGetBranches("abc0") should also return exactly 2
		branches0 := tGetBranches(t, "abc0")
		g.Expect(branches0).To(ga.HaveLen(2))
		return nil
	})
	g.Expect(err).ToNot(ga.HaveOccurred())
}

func TestCleanupIndexWithGids_GidContainingDash(t *testing.T) {
	g := ga.NewWithT(t)
	db, err := bolt.Open(path.Join(t.TempDir(), "./test.bolt"), 0666, &bolt.Options{Timeout: 1 * time.Second})
	g.Expect(err).ToNot(ga.HaveOccurred())
	defer db.Close()

	err = db.Update(func(t *bolt.Tx) error {
		bucket, err := t.CreateBucketIfNotExists(bucketIndex)
		if err != nil {
			return err
		}
		// gid with dashes (UUID-like): "a-b-c"
		// index key = "100-a-b-c"
		entries := []struct {
			key string
			gid string
		}{
			{"100-a-b-c", "a-b-c"},
			{"200-normal", "normal"},
			{"300-x-y", "x-y"},
		}
		for _, e := range entries {
			err = bucket.Put([]byte(e.key), []byte(e.gid))
			if err != nil {
				return err
			}
		}
		return nil
	})
	g.Expect(err).ToNot(ga.HaveOccurred())

	err = db.Update(func(t *bolt.Tx) error {
		cleanupIndexWithGids(t, map[string]struct{}{
			"a-b-c": {},
		})
		return nil
	})
	g.Expect(err).ToNot(ga.HaveOccurred())

	remaining := []string{}
	err = db.View(func(t *bolt.Tx) error {
		c := t.Bucket(bucketIndex).Cursor()
		for k, _ := c.First(); k != nil; k, _ = c.Next() {
			remaining = append(remaining, string(k))
		}
		return nil
	})
	g.Expect(err).ToNot(ga.HaveOccurred())
	g.Expect(remaining).To(ga.Equal([]string{"200-normal", "300-x-y"}))
}
