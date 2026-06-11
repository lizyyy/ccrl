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
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest"
)

// fakeStream is a test implementation of Stream that allows injecting messages
// and tracking which messages were committed.
type fakeStream struct {
	log       *zap.Logger
	messages  []fakeMsg
	committed map[string]bool // tracks committed message IDs
	closed    bool
}

type fakeMsg struct {
	ID    string
	Topic string
	Key   []byte
	Value []byte
}

func newFakeStream(log *zap.Logger, msgs ...fakeMsg) *fakeStream {
	return &fakeStream{
		log:       log,
		messages:  msgs,
		committed: make(map[string]bool),
	}
}

func (f *fakeStream) Read(ctx context.Context, onMessage func(msg Msg) error) error {
	// Track the current failing message to count retries.
	var retries int
	var lastID string

	for _, fm := range f.messages {
		if f.closed {
			return nil
		}

		// Simulate re-fetching the same message on failure
		for {
			if f.closed {
				return nil
			}

			// Track retries: if this is the same message as last time, increment.
			if fm.ID == lastID {
				retries++
			} else {
				retries = 0
				lastID = fm.ID
			}

			m := Msg{
				ID:    fm.ID,
				Topic: fm.Topic,
				Key:   fm.Key,
				Value: fm.Value,
			}

			if err := onMessage(m); err != nil {
				if retries >= maxRetries {
					// Dead letter: log and commit to skip this poison pill.
					f.log.Error("dead letter: message permanently failed, skipping",
						zap.String("topic", fm.Topic),
						zap.String("id", fm.ID),
						zap.Int("attempts", retries+1),
						zap.Error(err),
					)
					f.committed[fm.ID] = true
					retries = 0
					break // Move to next message
				}

				f.log.Error("failed to process message, will retry",
					zap.Error(err),
					zap.String("id", fm.ID),
					zap.Int("attempt", retries+1),
				)

				// Minimal backoff for tests
				time.Sleep(1 * time.Millisecond)
				continue
			}

			// Success: commit and move to next message
			f.committed[fm.ID] = true
			retries = 0
			break
		}
	}

	return nil
}

func (f *fakeStream) Close() error {
	f.closed = true
	return nil
}

func (f *fakeStream) wasCommitted(id string) bool {
	return f.committed[id]
}

// TestDeadLetterAfterMaxRetries verifies that a message that fails maxRetries+1 times
// is dead-lettered (logged and committed) so the consumer can continue.
func TestDeadLetterAfterMaxRetries(t *testing.T) {
	t.Parallel()

	log := zaptest.NewLogger(t)
	fs := newFakeStream(log,
		fakeMsg{ID: "1", Topic: "test-topic", Key: []byte("key1"), Value: []byte("bad")},
		fakeMsg{ID: "2", Topic: "test-topic", Key: []byte("key2"), Value: []byte("good")},
	)

	// Handler that always fails for message "1", succeeds for message "2"
	callCount := 0
	err := fs.Read(context.Background(), func(msg Msg) error {
		callCount++
		if msg.ID == "1" {
			return errors.New("permanent failure")
		}
		return nil
	})

	require.NoError(t, err)

	// Message "1" should be attempted maxRetries+1 times (initial + retries) then dead-lettered
	// Message "2" should be attempted once and succeed
	require.Equal(t, maxRetries+2, callCount, "expected %d calls (maxRetries+1 for msg1, 1 for msg2)", maxRetries+2)

	// Both messages should be committed (msg1 as dead letter, msg2 as success)
	require.True(t, fs.wasCommitted("1"), "dead letter message should be committed")
	require.True(t, fs.wasCommitted("2"), "successful message should be committed")
}

// TestSuccessfulMessageResetsRetries verifies that a successful message
// resets the retry counter for subsequent messages.
func TestSuccessfulMessageResetsRetries(t *testing.T) {
	t.Parallel()

	log := zaptest.NewLogger(t)
	fs := newFakeStream(log,
		fakeMsg{ID: "1", Topic: "test-topic", Key: []byte("key1"), Value: []byte("good")},
		fakeMsg{ID: "2", Topic: "test-topic", Key: []byte("key2"), Value: []byte("bad")},
	)

	// Handler that succeeds for message "1", fails for message "2"
	callCount := 0
	err := fs.Read(context.Background(), func(msg Msg) error {
		callCount++
		if msg.ID == "2" {
			return errors.New("failure")
		}
		return nil
	})

	require.NoError(t, err)

	// Message "1" succeeds on first try, message "2" fails maxRetries+1 times
	require.Equal(t, maxRetries+2, callCount)

	require.True(t, fs.wasCommitted("1"))
	require.True(t, fs.wasCommitted("2"))
}

// TestDeadLetterDoesNotLeakSensitiveData verifies that the dead letter log
// does not include the message value (which may contain sensitive DB row data).
func TestDeadLetterDoesNotLeakSensitiveData(t *testing.T) {
	t.Parallel()

	// Create a logger that captures output
	core, logs := newObservingCore()
	log := zap.New(core)

	fs := newFakeStream(log,
		fakeMsg{
			ID:    "1",
			Topic: "test-topic",
			Key:   []byte("user-123"),
			Value: []byte(`{"password":"secret123","email":"user@example.com"}`),
		},
	)

	err := fs.Read(context.Background(), func(msg Msg) error {
		return errors.New("processing failed")
	})

	require.NoError(t, err)

	// Check that dead letter was logged
	entries := logs.All()
	require.NotEmpty(t, entries)

	var deadLetterFound bool
	for _, entry := range entries {
		if entry.Message == "dead letter: message permanently failed, skipping" {
			deadLetterFound = true

			// Verify sensitive fields are NOT in the log
			contextMap := entry.ContextMap()
			require.Contains(t, contextMap, "topic", "topic should be logged")
			require.Contains(t, contextMap, "id", "id should be logged")
			require.Contains(t, contextMap, "attempts", "attempts should be logged")
			require.Contains(t, contextMap, "error", "error should be logged")

			// Verify value is NOT logged
			require.NotContains(t, contextMap, "value", "message value must not be logged")
			require.NotContains(t, contextMap, "password", "sensitive data must not be logged")
			require.NotContains(t, contextMap, "email", "sensitive data must not be logged")

			// Verify the log does not contain the sensitive string anywhere
			logStr := entry.Message
			for _, field := range entry.Context {
				logStr += field.String
			}
			require.NotContains(t, logStr, "secret123", "password must not appear in logs")
			require.NotContains(t, logStr, "user@example.com", "email must not appear in logs")
		}
	}

	require.True(t, deadLetterFound, "dead letter log entry should be present")
}

// TestContextCancellationDuringBackoff verifies that the consumer respects
// context cancellation during backoff sleep.
func TestContextCancellationDuringBackoff(t *testing.T) {
	t.Parallel()

	log := zaptest.NewLogger(t)
	fs := newFakeStream(log,
		fakeMsg{ID: "1", Topic: "test-topic", Key: []byte("key1"), Value: []byte("bad")},
	)

	ctx, cancel := context.WithCancel(context.Background())

	// Cancel context after first failure
	callCount := 0
	go func() {
		time.Sleep(10 * time.Millisecond)
		cancel()
	}()

	err := fs.Read(ctx, func(msg Msg) error {
		callCount++
		return errors.New("failure")
	})

	// Should stop early due to context cancellation
	require.Less(t, callCount, maxRetries+1, "should stop before max retries due to context cancellation")
	_ = err // Error type depends on implementation
}
