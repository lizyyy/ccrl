/*
 * Copyright (c) 2021 yedf. All rights reserved.
 * Use of this source code is governed by a BSD-style
 * license that can be found in the LICENSE file.
 */

package test

import (
	"testing"
	"time"

	"github.com/dtm-labs/dtm/client/dtmcli"
	"github.com/dtm-labs/dtm/client/dtmcli/dtmimp"
	"github.com/dtm-labs/dtm/dtmsvr"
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

func TestTccTimeoutLateRequestRace(t *testing.T) {
	gid := dtmimp.GetFuncName()

	// Step 1: Prepare a TCC global transaction directly via the HTTP API
	// (bypassing the TCC client wrapper so we can control timing precisely).
	tb := dtmimp.NewTransBase(gid, "tcc", DtmServer, "")
	err := dtmimp.TransCallDtm(tb, "prepare")
	assert.Nil(t, err)

	// Step 2: Register branch 01 while the transaction is still fresh.
	err = dtmimp.TransRegisterBranch(tb, map[string]string{
		"branch_id": "01",
		"data":      "{}",
		"confirm":   Busi + "/TransOutConfirm",
		"cancel":    Busi + "/TransOutRevert",
	}, "registerBranch")
	assert.Nil(t, err)

	// Step 3: Advance the clock past the timeout threshold.
	// The global transaction is still in "prepared" status in the DB,
	// but isTimeout() will now return true on the server side.
	oldNow := dtmsvr.NowForwardDuration
	dtmsvr.NowForwardDuration = 300 * time.Second
	defer func() { dtmsvr.NowForwardDuration = oldNow }()

	// Step 4: A late registerBranch must be rejected because the transaction
	// has timed out. Before the fix this would succeed and leave an orphaned
	// branch that never gets cancelled.
	err = dtmimp.TransRegisterBranch(tb, map[string]string{
		"branch_id": "02",
		"data":      "{}",
		"confirm":   Busi + "/TransInConfirm",
		"cancel":    Busi + "/TransInRevert",
	}, "registerBranch")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "timed out")

	// Step 5: A late submit must also be rejected.
	err = dtmimp.TransCallDtm(tb, "submit")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "timed out")

	// Step 6: Trigger cron to process the timeout → aborting → cancel branches → failed.
	cronTransOnce(t, gid)

	// Step 7: Verify the final state.
	assert.Equal(t, StatusFailed, getTransStatus(gid))
	assert.Regexp(t, `^Timeout after \d+ seconds$`, getTrans(gid).RollbackReason)
	// Branch 01 has a [cancel, confirm] pair. Only cancel was executed.
	assert.Equal(t, []string{StatusSucceed, StatusPrepared}, getBranchesStatus(gid))
}
