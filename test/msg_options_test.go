/*
 * Copyright (c) 2021 yedf. All rights reserved.
 * Use of this source code is governed by a BSD-style
 * license that can be found in the LICENSE file.
 */

package test

import (
	"testing"

	"github.com/dtm-labs/dtm/client/dtmcli"
	"github.com/dtm-labs/dtm/client/dtmcli/dtmimp"
	"github.com/dtm-labs/dtm/dtmsvr"
	"github.com/dtm-labs/dtm/dtmutil"
	"github.com/dtm-labs/dtm/test/busi"
	"github.com/stretchr/testify/assert"
)

func TestMsgOptionsTimeout(t *testing.T) {
	gid := dtmimp.GetFuncName()
	msg := genMsg(gid)
	msg.Prepare("")
	cronTransOnce(t, gid)
	assert.Equal(t, StatusPrepared, getTransStatus(msg.Gid))
	cronTransOnceForwardNow(t, gid, 60)
	assert.Equal(t, StatusSucceed, getTransStatus(msg.Gid))
}

func TestMsgOptionsTimeoutCustom(t *testing.T) {
	gid := dtmimp.GetFuncName()
	msg := genMsg(gid)
	msg.TimeoutToFail = 120
	msg.Prepare("")
	cronTransOnce(t, gid)
	assert.Equal(t, StatusPrepared, getTransStatus(msg.Gid))
	cronTransOnceForwardNow(t, gid, 60)
	assert.Equal(t, StatusPrepared, getTransStatus(msg.Gid))
	cronTransOnceForwardNow(t, gid, 180)
	assert.Equal(t, StatusSucceed, getTransStatus(msg.Gid))
}

func TestMsgOptionsTimeoutFailed(t *testing.T) {
	gid := dtmimp.GetFuncName()
	msg := genMsg(gid)
	msg.TimeoutToFail = 120
	msg.Prepare("")
	cronTransOnce(t, gid)
	assert.Equal(t, StatusPrepared, getTransStatus(msg.Gid))
	cronTransOnceForwardNow(t, gid, 60)
	assert.Equal(t, StatusPrepared, getTransStatus(msg.Gid))
	busi.MainSwitch.QueryPreparedResult.SetOnce(dtmcli.ResultFailure)
	cronTransOnceForwardNow(t, gid, 180)
	assert.Equal(t, StatusFailed, getTransStatus(msg.Gid))
}

func TestMsgConcurrent(t *testing.T) {
	msg := genMsg(dtmimp.GetFuncName())
	msg.Concurrent = true
	msg.Submit()
	assert.Equal(t, StatusSubmitted, getTransStatus(msg.Gid))
	waitTransProcessed(msg.Gid)
	assert.Equal(t, []string{StatusSucceed, StatusSucceed}, getBranchesStatus(msg.Gid))
	assert.Equal(t, StatusSucceed, getTransStatus(msg.Gid))
}

func TestMsgConcurrentMultiSubscriber(t *testing.T) {
	topic := "http_concurrent_multi"
	urls := []string{
		busi.Busi + "/TransOut",
		busi.Busi + "/TransIn",
		busi.Busi + "/TransOutConfirm",
	}
	for _, url := range urls {
		err := httpSubscribe(topic, url)
		// ignore "this url exists" errors from repeated test runs
		if err != nil {
			continue
		}
	}
	dtmsvr.CronUpdateTopicsMapOnce()

	gid := dtmimp.GetFuncName()
	req := busi.GenReqHTTP(30, false, false)
	msg := dtmcli.NewMsg(dtmutil.DefaultHTTPServer, gid).
		AddTopic(topic, &req)
	msg.QueryPrepared = busi.Busi + "/QueryPrepared"
	msg.Concurrent = true
	err := msg.Submit()
	assert.Nil(t, err)
	assert.Equal(t, StatusSubmitted, getTransStatus(gid))
	waitTransProcessed(gid)

	branches := dtmsvr.GetStore().FindBranches(gid)
	assert.Equal(t, len(urls), len(branches))

	// collect actual branch URLs and statuses
	actualURLs := map[string]bool{}
	for _, b := range branches {
		assert.Equal(t, StatusSucceed, b.Status,
			"branch %s URL %s should succeed", b.BranchID, b.URL)
		actualURLs[b.URL] = true
	}

	// every subscriber URL must appear exactly once — this catches the
	// closure-capture bug where all goroutines call the last branch
	for _, u := range urls {
		assert.True(t, actualURLs[u],
			"expected subscriber URL %s in branches", u)
	}
	assert.Equal(t, len(urls), len(actualURLs),
		"all branch URLs must be distinct")

	assert.Equal(t, StatusSucceed, getTransStatus(gid))
}
