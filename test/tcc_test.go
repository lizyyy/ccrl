/*
 * Copyright (c) 2021 yedf. All rights reserved.
 * Use of this source code is governed by a BSD-style
 * license that can be found in the LICENSE file.
 */

package test

import (
	"fmt"
	"testing"
	"time"

	"github.com/dtm-labs/dtm/client/dtmcli"
	"github.com/dtm-labs/dtm/client/dtmcli/dtmimp"
	"github.com/dtm-labs/dtm/dtmutil"
	"github.com/dtm-labs/dtm/test/busi"
	"github.com/go-resty/resty/v2"
	"github.com/stretchr/testify/assert"
)

func TestTccNormal(t *testing.T) {
	req := busi.GenReqHTTP(30, false, false)
	gid := dtmimp.GetFuncName()
	err := dtmcli.TccGlobalTransaction(dtmutil.DefaultHTTPServer, gid, func(tcc *dtmcli.Tcc) (*resty.Response, error) {
		_, err := tcc.CallBranch(req, Busi+"/TransOut", Busi+"/TransOutConfirm", Busi+"/TransOutRevert")
		assert.Nil(t, err)
		return tcc.CallBranch(req, Busi+"/TransIn", Busi+"/TransInConfirm", Busi+"/TransInRevert")
	})
	assert.Nil(t, err)
	waitTransProcessed(gid)
	assert.Equal(t, StatusSucceed, getTransStatus(gid))
	assert.Equal(t, []string{StatusPrepared, StatusSucceed, StatusPrepared, StatusSucceed}, getBranchesStatus(gid))
}

func TestTccRollback(t *testing.T) {
	gid := dtmimp.GetFuncName()
	req := busi.GenReqHTTP(30, false, true)
	err := dtmcli.TccGlobalTransaction(dtmutil.DefaultHTTPServer, gid, func(tcc *dtmcli.Tcc) (*resty.Response, error) {
		_, rerr := tcc.CallBranch(req, Busi+"/TransOut", Busi+"/TransOutConfirm", Busi+"/TransOutRevert")
		assert.Nil(t, rerr)
		busi.MainSwitch.TransOutRevertResult.SetOnce(dtmcli.ResultOngoing)
		return tcc.CallBranch(req, Busi+"/TransIn", Busi+"/TransInConfirm", Busi+"/TransInRevert")
	})
	assert.Error(t, err)
	waitTransProcessed(gid)
	assert.Equal(t, StatusAborting, getTransStatus(gid))
	cronTransOnce(t, gid)
	assert.Equal(t, StatusFailed, getTransStatus(gid))
	assert.Equal(t, []string{StatusSucceed, StatusPrepared, StatusSucceed, StatusPrepared}, getBranchesStatus(gid))
	assert.Contains(t, getTrans(gid).RollbackReason, dtmcli.ResultFailure)
}

func TestTccTimeout(t *testing.T) {
	req := busi.GenReqHTTP(30, false, false)
	gid := dtmimp.GetFuncName()
	timeoutChan := make(chan int, 1)

	err := dtmcli.TccGlobalTransaction(dtmutil.DefaultHTTPServer, gid, func(tcc *dtmcli.Tcc) (*resty.Response, error) {
		_, err := tcc.CallBranch(req, Busi+"/TransOut", Busi+"/TransOutConfirm", Busi+"/TransOutRevert")
		assert.Nil(t, err)
		go func() {
			cronTransOnceForwardNow(t, gid, 300)
			timeoutChan <- 0
		}()
		<-timeoutChan
		_, err = tcc.CallBranch(req, Busi+"/TransIn", Busi+"/TransInConfirm", Busi+"/TransInRevert")
		assert.Error(t, err)
		return nil, err
	})
	assert.Error(t, err)
	assert.Equal(t, StatusFailed, getTransStatus(gid))
	assert.Regexp(t, `^Timeout after \d+ seconds$`, getTrans(gid).RollbackReason)
	assert.Equal(t, []string{StatusSucceed, StatusPrepared}, getBranchesStatus(gid))
}

func TestTccCompatible(t *testing.T) {
	req := busi.GenReqHTTP(30, false, false)
	gid := dtmimp.GetFuncName()
	err := dtmcli.TccGlobalTransaction(dtmutil.DefaultHTTPServer, gid, func(tcc *dtmcli.Tcc) (*resty.Response, error) {
		_, err := tcc.CallBranch(req, Busi+"/TransOut", Busi+"/TransOutConfirm", Busi+"/TransOutRevert")
		assert.Nil(t, err)
		return tcc.CallBranch(req, Busi+"/TransIn", Busi+"/TransInConfirm", Busi+"/TransInRevert")
	})
	assert.Nil(t, err)
	waitTransProcessed(gid)
	assert.Equal(t, StatusSucceed, getTransStatus(gid))
	assert.Equal(t, []string{StatusPrepared, StatusSucceed, StatusPrepared, StatusSucceed}, getBranchesStatus(gid))

}

func TestTccHeaders(t *testing.T) {
	req := busi.GenReqHTTP(30, false, false)
	gid := dtmimp.GetFuncName()
	err := dtmcli.TccGlobalTransaction2(dtmutil.DefaultHTTPServer, gid, func(t *dtmcli.Tcc) {
		t.BranchHeaders = map[string]string{
			"test_header": "test",
		}
	}, func(tcc *dtmcli.Tcc) (*resty.Response, error) {
		return tcc.CallBranch(req, Busi+"/TransOutHeaderYes", "", "")
	})
	assert.Nil(t, err)
	waitTransProcessed(gid)
	assert.Equal(t, StatusSucceed, getTransStatus(gid))
	assert.Equal(t, []string{StatusPrepared, StatusSucceed}, getBranchesStatus(gid))
}

// TestTccLateSubmitAfterTimeout is a regression test for the race condition where
// a global transaction starts aborting (due to timeout), but a late submit
// arrives and overwrites the "aborting" state back to "submitted", causing
// confirms to execute on a transaction that should be cancelled.
//
// The fix uses CompareAndChangeStatus (atomic CAS prepared -> submitted) in
// svcSubmit and a defensive re-fetch in TCC ProcessOnce to detect concurrent
// state transitions.
func TestTccLateSubmitAfterTimeout(t *testing.T) {
	gid := dtmimp.GetFuncName()
	req := busi.GenReqHTTP(30, false, false)

	// Make the cancel (TransOutRevert) return ONGOING on first invocation so
	// the transaction stays in "aborting" after the timeout cron fires (instead
	// of immediately transitioning to "failed").  This keeps the transaction in
	// the aborting state long enough for us to attempt a late submit.
	busi.MainSwitch.TransOutRevertResult.SetOnce(dtmcli.ResultOngoing)

	// Step 1: Prepare the TCC global transaction and register one branch (Try).
	// We intentionally do NOT submit; instead we simulate a slow client by
	// letting the timeout cron fire before the submit arrives.
	err := dtmcli.TccGlobalTransaction2(dtmutil.DefaultHTTPServer, gid, func(tcc *dtmcli.Tcc) {
		tcc.WaitResult = true
	}, func(tcc *dtmcli.Tcc) (*resty.Response, error) {
		_, err := tcc.CallBranch(req, Busi+"/TransOut", Busi+"/TransOutConfirm", Busi+"/TransOutRevert")
		assert.Nil(t, err)

		// Fire the timeout cron in the background while we are still inside the
		// transaction callback (simulating a slow client that hasn't submitted yet).
		go func() {
			cronTransOnceForwardNow(t, gid, 300)
		}()

		// Wait for the cron to move the transaction to "aborting".
		assert.Eventually(t, func() bool {
			s := getTransStatus(gid)
			return s == StatusAborting || s == StatusFailed
		}, 5*time.Second, 20*time.Millisecond, "expected trans to reach aborting/failed after timeout")

		// The tccFunc callback must return an error so the client calls abort
		// rather than submit; but the abort will also fail because the cron is
		// still processing.  We just return an error to short-circuit.
		return nil, fmt.Errorf("simulated client failure")
	})
	assert.Error(t, err)

	// Wait for the cron processing (cancel returning ONGOING) to complete.
	waitTransProcessed(gid)

	// Step 2: At this point the transaction is "aborting" (cancel returned
	// ONGOING).  Attempt a late submit.  With the fix, svcSubmit must reject
	// this because the status is no longer "prepared".
	tb := dtmimp.NewTransBase(gid, "tcc", dtmutil.DefaultHTTPServer, "")
	submitErr := dtmimp.TransCallDtm(tb, "submit")
	assert.Error(t, submitErr, "late submit must be rejected when trans is aborting")

	// Step 3: Verify the global status was NOT overwritten to "submitted".
	assert.Equal(t, StatusAborting, getTransStatus(gid))

	// Step 4: Let the cron retry complete the cancel (SetOnce was consumed by
	// the first cancel call, so the next TransOutRevert returns success).
	cronTransOnce(t, gid)
	assert.Equal(t, StatusFailed, getTransStatus(gid))

	// Step 5: Verify branch states are consistent: cancel succeeded, confirm
	// was never executed.
	assert.Equal(t, []string{StatusSucceed, StatusPrepared}, getBranchesStatus(gid))
}
