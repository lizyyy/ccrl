package dtmsvr

import (
	"errors"
	"sync"

	"github.com/dtm-labs/dtm/client/dtmcli/dtmimp"
	"github.com/dtm-labs/dtm/client/dtmcli/logger"
)

const (
	topicsCat = "topics"
)

var topicsMap = map[string]Topic{}

// topicsMapLock protects topicsMap from concurrent reads/writes.
var topicsMapLock sync.RWMutex

// Topic define topic info
type Topic struct {
	Name        string       `json:"k"`
	Subscribers []Subscriber `json:"v"`
	Version     uint64       `json:"version"`
}

// Subscriber define subscriber info
type Subscriber struct {
	URL    string `json:"url"`
	Remark string `json:"remark"`
}

func topic2urls(topic string) []string {
	topicsMapLock.RLock()
	defer topicsMapLock.RUnlock()
	urls := make([]string, len(topicsMap[topic].Subscribers))
	for k, subscriber := range topicsMap[topic].Subscribers {
		urls[k] = subscriber.URL
	}
	return urls
}

// Topic2URLs returns the subscriber URLs for a topic from the in-memory cache.
// Exported for testing purposes.
func Topic2URLs(topic string) []string {
	return topic2urls(topic)
}

// Subscribe subscribes topic, create topic if not exist
func Subscribe(topic, url, remark string) error {
	if topic == "" {
		return errors.New("empty topic")
	}
	if url == "" {
		return errors.New("empty url")
	}

	newSubscriber := Subscriber{
		URL:    url,
		Remark: remark,
	}
	kvs := GetStore().FindKV(topicsCat, topic)
	if len(kvs) == 0 {
		return GetStore().CreateKV(topicsCat, topic, dtmimp.MustMarshalString([]Subscriber{newSubscriber}))
	}

	subscribers := []Subscriber{}
	dtmimp.MustUnmarshalString(kvs[0].V, &subscribers)
	for _, subscriber := range subscribers {
		if subscriber.URL == url {
			return errors.New("this url exists")
		}
	}
	subscribers = append(subscribers, newSubscriber)
	kvs[0].V = dtmimp.MustMarshalString(subscribers)
	return GetStore().UpdateKV(&kvs[0])
}

// Unsubscribe unsubscribes the topic
func Unsubscribe(topic, url string) error {
	if topic == "" {
		return errors.New("empty topic")
	}
	if url == "" {
		return errors.New("empty url")
	}

	kvs := GetStore().FindKV(topicsCat, topic)
	if len(kvs) == 0 {
		return errors.New("no such a topic")
	}
	subscribers := []Subscriber{}
	dtmimp.MustUnmarshalString(kvs[0].V, &subscribers)
	if len(subscribers) == 0 {
		return errors.New("this topic is empty")
	}
	n := len(subscribers)
	for k, subscriber := range subscribers {
		if subscriber.URL == url {
			subscribers = append(subscribers[:k], subscribers[k+1:]...)
			break
		}
	}
	if len(subscribers) == n {
		return errors.New("no such an url ")
	}
	kvs[0].V = dtmimp.MustMarshalString(subscribers)
	return GetStore().UpdateKV(&kvs[0])
}

// DeleteTopic deletes a topic from both the KV store and the in-memory cache.
func DeleteTopic(topic string) error {
	if topic == "" {
		return errors.New("empty topic")
	}
	err := GetStore().DeleteKV(topicsCat, topic)
	if err != nil {
		return err
	}
	topicsMapLock.Lock()
	delete(topicsMap, topic)
	topicsMapLock.Unlock()
	return nil
}

// updateTopicsMap updates the topicsMap variable, unsafe for concurrent
func updateTopicsMap() {
	kvs := GetStore().FindKV(topicsCat, "")

	// Build the set of topics that still exist in the store.
	storeTopics := make(map[string]struct{}, len(kvs))
	for _, kv := range kvs {
		storeTopics[kv.K] = struct{}{}
		topic := topicsMap[kv.K]
		if topic.Version >= kv.Version {
			continue
		}
		newTopic := Topic{}
		newTopic.Name = kv.K
		newTopic.Version = kv.Version
		dtmimp.MustUnmarshalString(kv.V, &newTopic.Subscribers)
		topicsMapLock.Lock()
		topicsMap[kv.K] = newTopic
		topicsMapLock.Unlock()
		logger.Infof("topic updated. old topic:%v new topic:%v", topicsMap[kv.K], newTopic)
	}

	// Remove topics that no longer exist in the store from the cache.
	topicsMapLock.Lock()
	for name := range topicsMap {
		if _, ok := storeTopics[name]; !ok {
			logger.Infof("topic removed from cache: %s", name)
			delete(topicsMap, name)
		}
	}
	topicsMapLock.Unlock()

	logger.Debugf("all topic updated. topic:%v", topicsMap)
}
