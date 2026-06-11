/*
 * Copyright (c) 2021 yedf. All rights reserved.
 * Use of this source code is governed by a BSD-style
 * license that can be found in the LICENSE file.
 */

package dtmsvr

import (
	"os"
	"testing"
	"time"

	"github.com/dtm-labs/dtm/client/dtmcli"
	"github.com/dtm-labs/dtm/client/dtmcli/dtmimp"
	"github.com/dtm-labs/dtm/dtmsvr/storage"
	"github.com/dtm-labs/dtm/dtmutil"
	"github.com/stretchr/testify/assert"
)

// setupBoltStore configures the in-process BoltDB storage for unit tests and
// returns a cleanup function that removes the database file.
func setupBoltStore(t *testing.T) func() {
	t.Helper()
	conf.Store.Driver = "boltdb"
	conf.Store.DataExpire = 604800
	conf.RetryInterval = 10
	conf.TimeoutToFail = 35
	// Ensure each test gets a fresh database.
	_ = os.Remove("./dtm.bolt")
	GetStore().PopulateData(false)
	return func() { _ = os.Remove("./dtm.bolt") }
}

// createPreparedTCCTrans creates a TCC global transaction in "prepared" status
// with one cancel/confirm branch pair.  Returns the TransGlobal.
func createPreparedTCCTrans(t *testing.T, gid string) *TransGlobal {
	t.Helper()
	now := time.Now()
	nextCron := dtmutil.GetNextTime(conf.RetryInterval)
	tg := &TransGlobal{TransGlobalStore: storage.TransGlobalStore{
		ModelBase: dtmutil.ModelBase{
			CreateTime: &now,
			UpdateTime: &now,
		},
		Gid:              gid,
		TransType:        "tcc",
		Status:           dtmcli.StatusPrepared,
		NextCronInterval: conf.RetryInterval,
		NextCronTime:     nextCron,
	}}
	branches := []TransBranch{
		{ModelBase: dtmutil.ModelBase{CreateTime: &now, UpdateTime: &now}, Gid: gid, BranchID: "01", Op: dtmimp.OpCancel, URL: "", Status: dtmcli.StatusPrepared},
		{ModelBase: dtmutil.ModelBase{CreateTime: &now, UpdateTime: &now}, Gid: gid, BranchID: "01", Op: dtmimp.OpConfirm, URL: "", Status: dtmcli.StatusPrepared},
	}
	err := GetStore().MaySaveNewTrans(&tg.TransGlobalStore, branches)
	assert.NoError(t, err)
	return tg
}

// TestCompareAndChangeStatus_CAS verifies that CompareAndChangeStatus only
// succeeds when the current status in storage matches oldStatus, and returns
// ErrNotFound otherwise.
func TestCompareAndChangeStatus_CAS(t *testing.T) {
	cleanup := setupBoltStore(t)
	defer cleanup()

	gid := "test-cas-001"
	tg := createPreparedTCCTrans(t, gid)

	// CAS prepared -> aborting should succeed.
	err := GetStore().CompareAndChangeStatus(&tg.TransGlobalStore, dtmcli.StatusPrepared, dtmcli.StatusAborting,
		[]string{"status", "update_time"}, false)
	assert.NoError(t, err)

	// Verify the in-memory object was updated.
	assert.Equal(t, dtmcli.StatusAborting, tg.TransGlobalStore.Status)

	// Verify storage was updated.
	dbt := GetStore().FindTransGlobalStore(gid)
	assert.Equal(t, dtmcli.StatusAborting, dbt.Status)

	// CAS prepared -> submitted should FAIL because current is "aborting".
	tg2 := GetTransGlobal(gid) // loads with Status = "aborting"
	// Simulate a stale caller that thinks the status is still "prepared".
	err = GetStore().CompareAndChangeStatus(&tg2.TransGlobalStore, dtmcli.StatusPrepared, dtmcli.StatusSubmitted,
		[]string{"status", "update_time"}, false)
	assert.ErrorIs(t, err, storage.ErrNotFound, "CAS with wrong expected status must fail")

	// On CAS failure the in-memory status is rolled back to oldStatus (the
	// parameter, i.e. "prepared"), NOT the DB value.  The caller must re-read
	// from storage to learn the actual current status.
	assert.Equal(t, dtmcli.StatusPrepared, tg2.TransGlobalStore.Status)

	// Verify storage was NOT changed.
	dbt = GetStore().FindTransGlobalStore(gid)
	assert.Equal(t, dtmcli.StatusAborting, dbt.Status)
}

// TestSvcSubmit_RejectsAfterTimeoutAbort is the core regression test for the
// race condition where a late submit arrives after the timeout cron has already
// moved the global transaction to "aborting".  Before the fix, svcSubmit would
// overwrite "aborting" back to "submitted", causing confirms to execute on a
// transaction that should be cancelled.
func TestSvcSubmit_RejectsAfterTimeoutAbort(t *testing.T) {
	cleanup := setupBoltStore(t)
	defer cleanup()

	gid := "test-late-submit-001"

	// Step 1: Create a TCC transaction in "prepared" state with one branch pair.
	createPreparedTCCTrans(t, gid)

	// Step 2: Simulate the timeout cron: change status prepared -> aborting.
	dbt := GetTransGlobal(gid)
	dbt.changeStatus(dtmcli.StatusAborting, withRollbackReason("Timeout after 35 seconds"))

	// Verify the transaction is now aborting.
	assert.Equal(t, dtmcli.StatusAborting, getTestTransStatus(gid))

	// Step 3: Simulate a late submit request.  The client sends a submit for a
	// transaction that was prepared, but the cron has already moved it to
	// aborting.
	submitTrans := &TransGlobal{TransGlobalStore: storage.TransGlobalStore{
		Gid:       gid,
		TransType: "tcc",
	}}
	result := svcSubmit(submitTrans)

	// Step 4: The submit MUST be rejected (return an error wrapping ErrFailure).
	err, ok := result.(error)
	assert.True(t, ok, "svcSubmit should return an error for late submit")
	assert.ErrorIs(t, err, dtmcli.ErrFailure, "late submit must be rejected")

	// Step 5: Verify the global status is still "aborting" (NOT overwritten to
	// "submitted").
	assert.Equal(t, dtmcli.StatusAborting, getTestTransStatus(gid))
}

// TestSvcSubmit_RejectsAfterFailed verifies that a late submit is also rejected
// when the transaction has already reached the terminal "failed" state.
func TestSvcSubmit_RejectsAfterFailed(t *testing.T) {
	cleanup := setupBoltStore(t)
	defer cleanup()

	gid := "test-late-submit-002"
	createPreparedTCCTrans(t, gid)

	// Move the transaction to "failed" (simulating a completed abort).
	dbt := GetTransGlobal(gid)
	dbt.changeStatus(dtmcli.StatusAborting)
	dbt.changeStatus(dtmcli.StatusFailed)
	assert.Equal(t, dtmcli.StatusFailed, getTestTransStatus(gid))

	// Late submit must be rejected.
	submitTrans := &TransGlobal{TransGlobalStore: storage.TransGlobalStore{
		Gid:       gid,
		TransType: "tcc",
	}}
	result := svcSubmit(submitTrans)
	err, ok := result.(error)
	assert.True(t, ok, "svcSubmit should return an error for late submit on failed trans")
	assert.ErrorIs(t, err, dtmcli.ErrFailure)

	// Status must still be "failed".
	assert.Equal(t, dtmcli.StatusFailed, getTestTransStatus(gid))
}

// TestSvcSubmit_NormalSubmitStillWorks verifies that the normal submit path
// (prepared -> submitted) continues to work correctly after the fix.
func TestSvcSubmit_NormalSubmitStillWorks(t *testing.T) {
	cleanup := setupBoltStore(t)
	defer cleanup()

	gid := "test-normal-submit-001"
	createPreparedTCCTrans(t, gid)
	assert.Equal(t, dtmcli.StatusPrepared, getTestTransStatus(gid))

	// Normal submit: saveNew returns ErrUniqueConflict (trans already exists),
	// then CompareAndChangeStatus prepared -> submitted succeeds.
	submitTrans := &TransGlobal{TransGlobalStore: storage.TransGlobalStore{
		Gid:       gid,
		TransType: "tcc",
	}}
	// Use WaitResult so Process blocks until done.
	submitTrans.WaitResult = true
	result := svcSubmit(submitTrans)

	// Since the branches have empty URLs, execBranch returns success for each.
	// The transaction should transition to "succeed".
	assert.Nil(t, result, "normal submit should succeed, got: %v", result)
	assert.Equal(t, dtmcli.StatusSucceed, getTestTransStatus(gid))
}

// TestTCCProcessOnce_DefensiveRefetch verifies the defensive re-fetch inside
// ProcessOnce: when the in-memory status is "submitted" but the DB has been
// concurrently changed to "aborting", ProcessOnce should detect the change and
// switch to the cancel path instead of executing confirms.
func TestTCCProcessOnce_DefensiveRefetch(t *testing.T) {
	cleanup := setupBoltStore(t)
	defer cleanup()

	gid := "test-process-refetch-001"
	createPreparedTCCTrans(t, gid)

	// Simulate: svcSubmit CAS changed status to "submitted" in the DB.
	dbt := GetTransGlobal(gid)
	dbt.changeStatus(dtmcli.StatusSubmitted)
	assert.Equal(t, dtmcli.StatusSubmitted, getTestTransStatus(gid))

	// Simulate: between the CAS and ProcessOnce, a concurrent cron changes the
	// DB status to "aborting".
	dbt2 := GetTransGlobal(gid)
	dbt2.changeStatus(dtmcli.StatusAborting, withRollbackReason("Timeout after 35 seconds"))
	assert.Equal(t, dtmcli.StatusAborting, getTestTransStatus(gid))

	// Now ProcessOnce is called with the stale "submitted" in-memory status.
	// Load the full trans from DB and override the in-memory status to simulate
	// a stale object that was loaded before the cron changed the DB.
	staleTrans := GetTransGlobal(gid)
	staleTrans.Status = dtmcli.StatusSubmitted // stale! DB is actually "aborting"
	processor := &transTccProcessor{TransGlobal: staleTrans}

	// The branches have empty URLs, so execBranch returns success.
	branches := GetStore().FindBranches(gid)

	// ProcessOnce should detect the stale status via re-fetch and switch to cancel.
	err := processor.ProcessOnce(nil, branches)
	// The cancel branches have empty URLs, so they succeed.
	assert.NoError(t, err)

	// Final status should be "failed" (cancel path completed), NOT "succeed".
	assert.Equal(t, dtmcli.StatusFailed, getTestTransStatus(gid))
}

func getTestTransStatus(gid string) string {
	return GetStore().FindTransGlobalStore(gid).Status
}
