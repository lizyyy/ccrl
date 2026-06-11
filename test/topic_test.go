package test

import (
	"context"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/dtm-labs/dtm/client/dtmcli"
	"github.com/dtm-labs/dtm/client/dtmcli/dtmimp"
	"github.com/dtm-labs/dtm/client/dtmgrpc/dtmgimp"
	"github.com/dtm-labs/dtm/client/dtmgrpc/dtmgpb"
	"github.com/dtm-labs/dtm/dtmsvr"
	"github.com/dtm-labs/dtm/dtmutil"
	"github.com/dtm-labs/dtm/test/busi"
	"github.com/pkg/errors"
	"github.com/stretchr/testify/assert"
)

const (
	testTopicTestTopicNormal           = "test_topic_TestTopicNormal"
	testTopicTestConcurrentUpdateTopic = "concurrent_topic_TestConcurrentUpdateTopic"
)

func TestTopicNormal(t *testing.T) {
	testSubscribe(t, httpSubscribe)
	testUnsubscribe(t, httpUnsubscribe)
	testDeleteTopic(t, httpDeleteTopic)

	testSubscribe(t, grpcSubscribe)
	testUnsubscribe(t, grpcUnsubscribe)
	testDeleteTopic(t, grpcDeleteTopic)
}

func TestConcurrentUpdateTopic(t *testing.T) {
	var wg sync.WaitGroup
	var urls []string
	var errNum int
	concurrentTimes := 20
	// concurrently updates the topic, part of them succeed
	for i := 0; i < concurrentTimes; i++ {
		wg.Add(1)
		go func(i int) {
			url := "http://dtm/test" + strconv.Itoa(i)
			err := httpSubscribe(testTopicTestConcurrentUpdateTopic, url)
			if err == nil {
				urls = append(urls, url)
			} else {
				errNum++
			}
			wg.Done()
		}(i)
	}
	wg.Wait()
	assert.True(t, len(urls) > 0)

	// delete successfully subscribed urls above, all of them should succeed
	for _, url := range urls {
		assert.Nil(t, httpUnsubscribe(testTopicTestConcurrentUpdateTopic, url))
	}

	// finally, the topic version should be correct
	m := map[string]interface{}{}
	resp, err := dtmcli.GetRestyClient().R().SetQueryParams(map[string]string{
		"cat": "topics",
		"key": testTopicTestConcurrentUpdateTopic,
	}).Get(dtmutil.DefaultHTTPServer + "/queryKV")
	assert.Nil(t, err)
	dtmimp.MustUnmarshalString(resp.String(), &m)
	dtmimp.MustRemarshal(m["kv"].([]interface{})[0], &m)
	assert.Equal(t, float64((concurrentTimes-errNum)*2), m["version"])
}

func testSubscribe(t *testing.T, subscribe func(topic, url string) error) {
	assert.Nil(t, subscribe(testTopicTestTopicNormal, "http://dtm/test1"))
	assert.Error(t, subscribe(testTopicTestTopicNormal, "http://dtm/test1")) // error:repeat subscription
	assert.Error(t, subscribe("", "http://dtm/test1"))                       // error:empty topic
	assert.Error(t, subscribe(testTopicTestTopicNormal, ""))                 // error:empty url
	assert.Nil(t, subscribe(testTopicTestTopicNormal, "http://dtm/test2"))
}

func testUnsubscribe(t *testing.T, unsubscribe func(topic, url string) error) {
	assert.Nil(t, unsubscribe(testTopicTestTopicNormal, "http://dtm/test1"))
	assert.Error(t, unsubscribe(testTopicTestTopicNormal, "http://dtm/test1")) // error:repeat unsubscription
	assert.Error(t, unsubscribe("", "http://dtm/test1"))                       // error:empty topic
	assert.Error(t, unsubscribe(testTopicTestTopicNormal, ""))                 // error:empty url
	assert.Error(t, unsubscribe("non_existent_topic", "http://dtm/test1"))     // error:unsubscribe a non-existent topic
	assert.Nil(t, unsubscribe(testTopicTestTopicNormal, "http://dtm/test2"))
	assert.Error(t, unsubscribe(testTopicTestTopicNormal, "http://dtm/test2"))
}

func testDeleteTopic(t *testing.T, deleteTopic func(topic string) error) {
	assert.Error(t, deleteTopic("non_existent_testDeleteTopic"))
	assert.Nil(t, deleteTopic(testTopicTestTopicNormal))
}

func httpSubscribe(topic, url string) error {
	resp, err := dtmcli.GetRestyClient().R().SetQueryParams(map[string]string{
		"topic":  topic,
		"url":    url,
		"remark": "for test",
	}).Get(dtmutil.DefaultHTTPServer + "/subscribe")
	e2p(err)
	if resp.StatusCode() != 200 {
		err = errors.Errorf("Http Request Error. Resp:%v", resp.String())
	}
	return err
}

func httpUnsubscribe(topic, url string) error {
	resp, err := dtmcli.GetRestyClient().R().SetQueryParams(map[string]string{
		"topic": topic,
		"url":   url,
	}).Get(dtmutil.DefaultHTTPServer + "/unsubscribe")
	e2p(err)
	if resp.StatusCode() != 200 {
		err = errors.Errorf("Http Request Error. Resp:%+v", resp.String())
	}
	return err
}

func httpDeleteTopic(topic string) error {
	resp, err := dtmcli.GetRestyClient().R().Delete(dtmutil.DefaultHTTPServer + "/topic/" + topic)
	e2p(err)
	if resp.StatusCode() != 200 {
		err = errors.Errorf("Http Request Error. Resp:%+v", resp.String())
	}
	return err
}

func grpcSubscribe(topic, url string) error {
	_, err := dtmgimp.MustGetDtmClient(dtmutil.DefaultGrpcServer).Subscribe(context.Background(),
		&dtmgpb.DtmTopicRequest{
			Topic:  topic,
			URL:    url,
			Remark: "for test"})
	return err
}

func grpcUnsubscribe(topic, url string) error {
	_, err := dtmgimp.MustGetDtmClient(dtmutil.DefaultGrpcServer).Unsubscribe(context.Background(),
		&dtmgpb.DtmTopicRequest{
			Topic: topic,
			URL:   url})
	return err
}

func grpcDeleteTopic(topic string) error {
	_, err := dtmgimp.MustGetDtmClient(dtmutil.DefaultGrpcServer).DeleteTopic(context.Background(),
		&dtmgpb.DtmTopicRequest{
			Topic: topic})
	return err
}

// TestTopicDeleteClearsCache verifies that after a topic is deleted, the
// in-memory cache is cleared (both immediately and after the cron refresh),
// so that msg transactions are NOT dispatched to stale subscriber URLs.
func TestTopicDeleteClearsCache(t *testing.T) {
	const topicName = "test_topic_DeleteClearsCache"
	const fakeURL = "http://localhost:9999/should_never_be_called"

	// Step 1: Subscribe and populate the cache.
	assert.Nil(t, httpSubscribe(topicName, fakeURL))
	dtmsvr.CronUpdateTopicsMapOnce()

	// Step 2: Verify the cache has the subscriber.
	urls := dtmsvr.Topic2URLs(topicName)
	assert.Equal(t, []string{fakeURL}, urls, "cache should contain the subscriber before deletion")

	// Step 3: Delete via HTTP and verify the cache is cleared immediately.
	assert.Nil(t, httpDeleteTopic(topicName))
	urls = dtmsvr.Topic2URLs(topicName)
	assert.Empty(t, urls, "cache should be empty immediately after DeleteTopic")

	// Step 4: After a cron refresh, the cache must still be empty
	// (this was the original bug: the stale entry persisted across cron ticks).
	dtmsvr.CronUpdateTopicsMapOnce()
	urls = dtmsvr.Topic2URLs(topicName)
	assert.Empty(t, urls, "cache should remain empty after cron refresh")

	// Step 5: A msg transaction targeting the deleted topic must fail.
	req := busi.GenReqHTTP(30, false, false)
	msg := dtmcli.NewMsg(dtmutil.DefaultHTTPServer, dtmimp.GetFuncName()).
		AddTopic(topicName, &req)
	msg.QueryPrepared = busi.Busi + "/QueryPrepared"
	err := msg.Submit()
	assert.Error(t, err)
	assert.True(t, strings.Contains(err.Error(), "topic not found"),
		"submitting to a deleted topic should fail with 'topic not found', got: %v", err)
}

// TestTopicDeleteClearsCacheGrpc is the same as TestTopicDeleteClearsCache
// but exercises the gRPC delete path.
func TestTopicDeleteClearsCacheGrpc(t *testing.T) {
	const topicName = "test_topic_DeleteClearsCacheGrpc"
	const fakeURL = "http://localhost:9999/should_never_be_called_grpc"

	// Step 1: Subscribe and populate the cache.
	assert.Nil(t, grpcSubscribe(topicName, fakeURL))
	dtmsvr.CronUpdateTopicsMapOnce()

	// Step 2: Verify the cache has the subscriber.
	urls := dtmsvr.Topic2URLs(topicName)
	assert.Equal(t, []string{fakeURL}, urls, "cache should contain the subscriber before deletion")

	// Step 3: Delete via gRPC and verify the cache is cleared immediately.
	assert.Nil(t, grpcDeleteTopic(topicName))
	urls = dtmsvr.Topic2URLs(topicName)
	assert.Empty(t, urls, "cache should be empty immediately after gRPC DeleteTopic")

	// Step 4: After a cron refresh, the cache must still be empty.
	dtmsvr.CronUpdateTopicsMapOnce()
	urls = dtmsvr.Topic2URLs(topicName)
	assert.Empty(t, urls, "cache should remain empty after cron refresh")

	// Step 5: A msg transaction targeting the deleted topic must fail.
	req := busi.GenReqHTTP(30, false, false)
	msg := dtmcli.NewMsg(dtmutil.DefaultHTTPServer, dtmimp.GetFuncName()).
		AddTopic(topicName, &req)
	msg.QueryPrepared = busi.Busi + "/QueryPrepared"
	err := msg.Submit()
	assert.Error(t, err)
	assert.True(t, strings.Contains(err.Error(), "topic not found"),
		"submitting to a deleted topic should fail with 'topic not found', got: %v", err)
}
