package connectors

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/mudler/xlog"
)

// GitHubEventStore provides persistent deduplication for GitHub connector events.
// It tracks which events have been processed using a JSON file in the state directory.
// The store is safe for concurrent use.
type GitHubEventStore struct {
	filePath string
	mu       sync.RWMutex
	events   map[string]time.Time // eventKey -> processedAt
}

// NewGitHubEventStore creates or loads an event store from the given file path.
// If the file does not exist or is corrupt, an empty store is returned (no error).
func NewGitHubEventStore(filePath string) *GitHubEventStore {
	s := &GitHubEventStore{
		filePath: filePath,
		events:   make(map[string]time.Time),
	}

	if err := s.load(); err != nil {
		if !os.IsNotExist(err) {
			xlog.Warn("Failed to load GitHub event store, starting fresh", "path", filePath, "error", err)
		}
	}

	return s
}

// HasProcessed returns true if the given event key has already been processed.
func (s *GitHubEventStore) HasProcessed(key string) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	_, ok := s.events[key]
	return ok
}

// MarkProcessed records that the given event key has been processed and persists to disk.
func (s *GitHubEventStore) MarkProcessed(key string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events[key] = time.Now()
	return s.save()
}

func (s *GitHubEventStore) load() error {
	data, err := os.ReadFile(s.filePath)
	if err != nil {
		return err
	}

	if len(data) == 0 {
		return fmt.Errorf("empty file")
	}

	if err := json.Unmarshal(data, &s.events); err != nil {
		return fmt.Errorf("failed to parse event store: %w", err)
	}

	if s.events == nil {
		s.events = make(map[string]time.Time)
	}

	return nil
}

func (s *GitHubEventStore) save() error {
	data, err := json.MarshalIndent(s.events, "", "  ")
	if err != nil {
		return fmt.Errorf("failed to marshal event store: %w", err)
	}

	dir := filepath.Dir(s.filePath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("failed to create event store directory: %w", err)
	}

	return os.WriteFile(s.filePath, data, 0644)
}
