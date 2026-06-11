// SPDX-License-Identifier: AGPL-3.0-only
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU Affero General Public License as published
// by the Free Software Foundation, version 3.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.
// See the GNU Affero General Public License for more details.
//
// You should have received a copy of the GNU Affero General Public License
// along with this program. If not, see <https://www.gnu.org/licenses/>

package canal

import (
	"context"
	"errors"
	"io"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/segmentio/kafka-go"
	"go.uber.org/zap"

	"github.com/bangumi/server/config"
	"github.com/bangumi/server/internal/pkg/logger"
	"github.com/bangumi/server/internal/pkg/utils"
)

const (
	maxRetries  = 3
	baseBackoff = 500 * time.Millisecond
	maxBackoff  = 5 * time.Second
)

func newKafkaStream(cfg config.AppConfig) Stream {
	logger.Info("new kafka stream broker")
	k := kafka.NewReader(kafka.ReaderConfig{
		Brokers:     []string{cfg.Kafka.Broker},
		GroupID:     groupID,
		GroupTopics: cfg.Kafka.Topics,
	})

	var ch = make(chan Msg, 1)

	return &kafkaStream{
		log: logger.Named("canal.search.stream.kafka"),
		k:   k,
		ch:  ch,
	}
}

type kafkaStream struct {
	log    *zap.Logger
	k      *kafka.Reader
	ch     chan Msg
	closed atomic.Bool
}

func (s *kafkaStream) Read(ctx context.Context, onMessage func(msg Msg) error) error {
	// Track the current failing message to count retries.
	// Since the consumer is single-threaded and re-fetches the same uncommitted
	// message on failure, we only need to track one message at a time.
	var retries int
	var lastTopic string
	var lastPartition int
	var lastOffset int64

	for {
		if s.closed.Load() {
			return nil
		}

		msg, err := s.k.FetchMessage(ctx)
		if err != nil {
			if errors.Is(err, io.EOF) || utils.IsNetworkError(err) {
				s.log.Error("network error", zap.Error(err))
				continue
			}

			s.log.Error("error fetching msg", zap.Error(err))
			continue
		}

		s.log.Debug("new message", zap.String("topic", msg.Topic))

		// Track retries: if this is the same message as last time, increment.
		if msg.Topic == lastTopic && msg.Partition == lastPartition && msg.Offset == lastOffset {
			retries++
		} else {
			retries = 0
			lastTopic = msg.Topic
			lastPartition = msg.Partition
			lastOffset = msg.Offset
		}

		m := Msg{
			ID:    strconv.FormatInt(msg.Offset, 10),
			Topic: msg.Topic,
			Key:   msg.Key,
			Value: msg.Value,
		}

		if err := onMessage(m); err != nil {
			if retries >= maxRetries {
				// Dead letter: log diagnostic info (no sensitive payload) and commit
				// to skip this poison pill so the consumer can make progress.
				logDeadLetter(s.log, msg.Topic, msg.Partition, msg.Offset, msg.Key, retries+1, err)
				if commitErr := s.k.CommitMessages(ctx, msg); commitErr != nil {
					s.log.Error("failed to commit dead letter message", zap.Error(commitErr))
				}
				retries = 0
				continue
			}

			s.log.Error("failed to process kafka message, will retry",
				zap.Error(err),
				zap.Int("attempt", retries+1),
				zap.Int("max_retries", maxRetries),
			)

			// Backoff before retry, capped at maxBackoff.
			backoff := baseBackoff * time.Duration(1<<uint(retries))
			if backoff > maxBackoff {
				backoff = maxBackoff
			}
			select {
			case <-time.After(backoff):
			case <-ctx.Done():
				return ctx.Err()
			}
			continue
		}

		if err := s.k.CommitMessages(ctx, msg); err != nil {
			s.log.Error("failed to commit kafka message", zap.Error(err))
			continue
		}

		retries = 0
	}
}

func (s *kafkaStream) Close() error {
	s.closed.Store(true)
	close(s.ch)
	return s.k.Close()
}
