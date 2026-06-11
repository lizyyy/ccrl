/*
 * Copyright (c) 2021 yedf. All rights reserved.
 * Use of this source code is governed by a BSD-style
 * license that can be found in the LICENSE file.
 */

package boltdb

import (
	"path"
	"strings"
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

func TestCleanupBranchWithGids_PrefixGids(t *testing.T) {
	t.Run("prefix-overlapping gids", func(t *testing.T) {
		g := ga.NewWithT(t)
		db, err := bolt.Open(path.Join(t.TempDir(), "./test.bolt"), 0666, &bolt.Options{Timeout: 1 * time.Second})
		g.Expect(err).ToNot(ga.HaveOccurred())
		defer db.Close()

		// GIDs "gid", "gid0", "gid10" are prefixes of each other
		err = db.Update(func(t *bolt.Tx) error {
			bucket, err := t.CreateBucketIfNotExists(bucketBranches)
			if err != nil {
				return err
			}

			// Branch keys: GID + "%03d" index
			keys := []string{
				"gid000", "gid001",   // branches for gid "gid"
				"gid0000", "gid0001", // branches for gid "gid0"
				"gid10000", "gid10001", // branches for gid "gid10"
			}
			datas := []storage.TransBranchStore{
				{Gid: "gid"}, {Gid: "gid"},
				{Gid: "gid0"}, {Gid: "gid0"},
				{Gid: "gid10"}, {Gid: "gid10"},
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

		// Cleanup only "gid" — must NOT touch "gid0" or "gid10"
		err = db.Update(func(t *bolt.Tx) error {
			cleanupBranchWithGids(t, map[string]struct{}{
				"gid": {},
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
		g.Expect(actualKeys).To(ga.Equal([]string{"gid0000", "gid0001", "gid10000", "gid10001"}))

		// Now cleanup "gid0" — must NOT touch "gid10"
		err = db.Update(func(t *bolt.Tx) error {
			cleanupBranchWithGids(t, map[string]struct{}{
				"gid0": {},
			})
			return nil
		})
		g.Expect(err).ToNot(ga.HaveOccurred())

		actualKeys = []string{}
		err = db.View(func(t *bolt.Tx) error {
			cursor := t.Bucket(bucketBranches).Cursor()
			for k, _ := cursor.First(); k != nil; k, _ = cursor.Next() {
				actualKeys = append(actualKeys, string(k))
			}
			return nil
		})
		g.Expect(err).ToNot(ga.HaveOccurred())
		g.Expect(actualKeys).To(ga.Equal([]string{"gid10000", "gid10001"}))
	})
}

func TestCleanupBranchWithGids_DashGids(t *testing.T) {
	t.Run("gids containing dashes", func(t *testing.T) {
		g := ga.NewWithT(t)
		db, err := bolt.Open(path.Join(t.TempDir(), "./test.bolt"), 0666, &bolt.Options{Timeout: 1 * time.Second})
		g.Expect(err).ToNot(ga.HaveOccurred())
		defer db.Close()

		// GIDs "gid-1", "gid-10", "gid-2" — similar with dashes
		err = db.Update(func(t *bolt.Tx) error {
			bucket, err := t.CreateBucketIfNotExists(bucketBranches)
			if err != nil {
				return err
			}

			keys := []string{
				"gid-1000", "gid-1001", "gid-1002", // branches for "gid-1"
				"gid-10000", "gid-10001", // branches for "gid-10"
				"gid-2000", // branch for "gid-2"
			}
			datas := []storage.TransBranchStore{
				{Gid: "gid-1"}, {Gid: "gid-1"}, {Gid: "gid-1"},
				{Gid: "gid-10"}, {Gid: "gid-10"},
				{Gid: "gid-2"},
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

		// Cleanup "gid-1" — must NOT touch "gid-10" or "gid-2"
		err = db.Update(func(t *bolt.Tx) error {
			cleanupBranchWithGids(t, map[string]struct{}{
				"gid-1": {},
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
		g.Expect(actualKeys).To(ga.Equal([]string{"gid-10000", "gid-10001", "gid-2000"}))
	})
}

func TestCleanupIndexWithGids_DashGids(t *testing.T) {
	t.Run("index cleanup with dash-containing gids", func(t *testing.T) {
		g := ga.NewWithT(t)
		db, err := bolt.Open(path.Join(t.TempDir(), "./test.bolt"), 0666, &bolt.Options{Timeout: 1 * time.Second})
		g.Expect(err).ToNot(ga.HaveOccurred())
		defer db.Close()

		// Index keys: "timestamp-gid", GIDs contain dashes
		err = db.Update(func(t *bolt.Tx) error {
			bucket, err := t.CreateBucketIfNotExists(bucketIndex)
			if err != nil {
				return err
			}

			keys := []string{
				"100-gid-1",  // index for gid "gid-1"
				"200-gid-10", // index for gid "gid-10"
				"300-gid-2",  // index for gid "gid-2"
				"400-gid-1",  // another index for gid "gid-1"
			}
			for _, k := range keys {
				// Index value is the gid portion (everything after the first "-")
				parts := strings.SplitN(k, "-", 2)
				err = bucket.Put([]byte(k), []byte(parts[1]))
				if err != nil {
					return err
				}
			}
			return nil
		})
		g.Expect(err).ToNot(ga.HaveOccurred())

		// Cleanup "gid-1" — must remove both "100-gid-1" and "400-gid-1"
		// but keep "200-gid-10" and "300-gid-2"
		err = db.Update(func(t *bolt.Tx) error {
			cleanupIndexWithGids(t, map[string]struct{}{
				"gid-1": {},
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
		g.Expect(actualKeys).To(ga.Equal([]string{"200-gid-10", "300-gid-2"}))
	})
}

func TestCleanupExpiredData_SimilarGids(t *testing.T) {
	t.Run("end-to-end cleanup with prefix and dash gids", func(t *testing.T) {
		g := ga.NewWithT(t)
		db, err := bolt.Open(path.Join(t.TempDir(), "./test.bolt"), 0666, &bolt.Options{Timeout: 1 * time.Second})
		g.Expect(err).ToNot(ga.HaveOccurred())
		defer db.Close()

		err = initializeBuckets(db)
		g.Expect(err).ToNot(ga.HaveOccurred())

		doneTime := time.Now().Add(-10 * time.Minute)

		// Setup: 4 GIDs — "gid" (finished), "gid0" (active), "gid-1" (rollback), "gid-10" (active)
		err = db.Update(func(t *bolt.Tx) error {
			// Global bucket
			gBucket := t.Bucket(bucketGlobal)
			globals := map[string]storage.TransGlobalStore{
				"gid":    {Gid: "gid", FinishTime: &doneTime},
				"gid0":   {Gid: "gid0"},
				"gid-1":  {Gid: "gid-1", RollbackTime: &doneTime},
				"gid-10": {Gid: "gid-10"},
			}
			for gid, gl := range globals {
				err = gBucket.Put([]byte(gid), dtmimp.MustMarshal(gl))
				if err != nil {
					return err
				}
			}

			// Branch bucket
			bBucket := t.Bucket(bucketBranches)
			branchKeys := []string{
				"gid000", "gid001",     // branches for "gid"
				"gid0000",              // branch for "gid0"
				"gid-1000", "gid-1001", // branches for "gid-1"
				"gid-10000", // branch for "gid-10"
			}
			branchDatas := []storage.TransBranchStore{
				{Gid: "gid"}, {Gid: "gid"},
				{Gid: "gid0"},
				{Gid: "gid-1"}, {Gid: "gid-1"},
				{Gid: "gid-10"},
			}
			for i, k := range branchKeys {
				err = bBucket.Put([]byte(k), dtmimp.MustMarshal(branchDatas[i]))
				if err != nil {
					return err
				}
			}

			// Index bucket
			iBucket := t.Bucket(bucketIndex)
			indexEntries := map[string]string{
				"1000-gid":    "gid",
				"2000-gid0":   "gid0",
				"3000-gid-1":  "gid-1",
				"4000-gid-10": "gid-10",
			}
			for k, v := range indexEntries {
				err = iBucket.Put([]byte(k), []byte(v))
				if err != nil {
					return err
				}
			}

			return nil
		})
		g.Expect(err).ToNot(ga.HaveOccurred())

		// Run cleanup with 1 minute expiry
		err = cleanupExpiredData(time.Minute, db)
		g.Expect(err).ToNot(ga.HaveOccurred())

		// Verify global bucket: only active GIDs remain
		actualGlobals := []string{}
		err = db.View(func(t *bolt.Tx) error {
			cursor := t.Bucket(bucketGlobal).Cursor()
			for k, _ := cursor.First(); k != nil; k, _ = cursor.Next() {
				actualGlobals = append(actualGlobals, string(k))
			}
			return nil
		})
		g.Expect(err).ToNot(ga.HaveOccurred())
		g.Expect(actualGlobals).To(ga.ConsistOf([]string{"gid0", "gid-10"}))

		// Verify branch bucket: only active GID branches remain
		actualBranches := []string{}
		err = db.View(func(t *bolt.Tx) error {
			cursor := t.Bucket(bucketBranches).Cursor()
			for k, _ := cursor.First(); k != nil; k, _ = cursor.Next() {
				actualBranches = append(actualBranches, string(k))
			}
			return nil
		})
		g.Expect(err).ToNot(ga.HaveOccurred())
		g.Expect(actualBranches).To(ga.ConsistOf([]string{"gid0000", "gid-10000"}))

		// Verify index bucket: only active GID index entries remain
		actualIndexes := []string{}
		err = db.View(func(t *bolt.Tx) error {
			cursor := t.Bucket(bucketIndex).Cursor()
			for k, _ := cursor.First(); k != nil; k, _ = cursor.Next() {
				actualIndexes = append(actualIndexes, string(k))
			}
			return nil
		})
		g.Expect(err).ToNot(ga.HaveOccurred())
		g.Expect(actualIndexes).To(ga.ConsistOf([]string{"2000-gid0", "4000-gid-10"}))
	})
}
