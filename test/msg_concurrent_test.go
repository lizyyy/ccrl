package test

import (
	"fmt"
	"testing"

	"github.com/dtm-labs/dtm/client/dtmcli"
	"github.com/dtm-labs/dtm/client/dtmcli/dtmimp"
	"github.com/dtm-labs/dtm/dtmsvr"
	"github.com/dtm-labs/dtm/dtmutil"
	"github.com/dtm-labs/dtm/test/busi"
	"github.com/stretchr/testify/assert"
)

// TestMsgTopicConcurrentMultiSubscribers verifies that when a topic fans out to
// multiple subscribers and Concurrent=true, every goroutine calls the correct
// branch URL rather than racing on a captured loop variable.
// Run with -race to surface any remaining data races on TransGlobal shared state.
func TestMsgTopicConcurrentMultiSubscribers(t *testing.T) {
	topicName := "concurrent_multi_sub_" + dtmimp.GetFuncName()
	subscriberURLs := []string{
		busi.Busi + "/TransOut",
		busi.Busi + "/TransIn",
		busi.Busi + "/TransOutConfirm",
		busi.Busi + "/TransInConfirm",
	}
	for _, url := range subscriberURLs {
		assert.Nil(t, httpSubscribe(topicName, url))
	}
	defer func() {
		for _, url := range subscriberURLs {
			httpUnsubscribe(topicName, url)
		}
		httpDeleteTopic(topicName)
	}()

	req := busi.GenReqHTTP(30, false, false)
	msg := dtmcli.NewMsg(dtmutil.DefaultHTTPServer, dtmimp.GetFuncName()).
		AddTopic(topicName, &req)
	msg.Concurrent = true
	msg.Submit()

	assert.Equal(t, StatusSubmitted, getTransStatus(msg.Gid))
	waitTransProcessed(msg.Gid)

	branchStatuses := getBranchesStatus(msg.Gid)
	assert.Equal(t, len(subscriberURLs), len(branchStatuses),
		"branch count must equal subscriber count")
	for i, s := range branchStatuses {
		assert.Equal(t, StatusSucceed, s,
			"branch %d should succeed, got %s", i, s)
	}
	assert.Equal(t, StatusSucceed, getTransStatus(msg.Gid))

	// Verify that each branch recorded the correct, distinct subscriber URL.
	branches := dtmsvr.GetStore().FindBranches(msg.Gid)
	gotURLs := map[string]bool{}
	for _, b := range branches {
		gotURLs[b.URL] = true
	}
	for _, url := range subscriberURLs {
		assert.True(t, gotURLs[url],
			"subscriber URL %s should appear in branches", url)
	}
}

// TestMsgTopicConcurrentRepeat runs the multi-subscriber concurrent path
// several times to amplify any scheduling-dependent race.  Each iteration
// internally fans out 4 branches via goroutines (Concurrent=true).
func TestMsgTopicConcurrentRepeat(t *testing.T) {
	topicName := "concurrent_repeat_" + dtmimp.GetFuncName()
	subscriberURLs := []string{
		busi.Busi + "/TransOut",
		busi.Busi + "/TransIn",
		busi.Busi + "/TransOutConfirm",
		busi.Busi + "/TransInConfirm",
	}
	for _, url := range subscriberURLs {
		assert.Nil(t, httpSubscribe(topicName, url))
	}
	defer func() {
		for _, url := range subscriberURLs {
			httpUnsubscribe(topicName, url)
		}
		httpDeleteTopic(topicName)
	}()

	const iterations = 5
	for round := 0; round < iterations; round++ {
		gid := fmt.Sprintf("%s_%d", dtmimp.GetFuncName(), round)
		req := busi.GenReqHTTP(30, false, false)
		msg := dtmcli.NewMsg(dtmutil.DefaultHTTPServer, gid).
			AddTopic(topicName, &req)
		msg.Concurrent = true
		msg.Submit()
		waitTransProcessed(gid)

		branchStatuses := getBranchesStatus(gid)
		assert.Equal(t, len(subscriberURLs), len(branchStatuses),
			"round %d: branch count mismatch", round)
		for i, s := range branchStatuses {
			assert.Equal(t, StatusSucceed, s,
				"round %d branch %d should succeed", round, i)
		}

		branches := dtmsvr.GetStore().FindBranches(gid)
		gotURLs := map[string]bool{}
		for _, b := range branches {
			gotURLs[b.URL] = true
		}
		for _, url := range subscriberURLs {
			assert.True(t, gotURLs[url],
				"round %d: URL %s missing from branches", round, url)
		}
	}
}
