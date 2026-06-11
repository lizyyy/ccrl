package common

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// EventRecord tracks the last-processed fingerprint for a single event.
type EventRecord struct {
	Fingerprint string    `json:"fingerprint"`
	ProcessedAt time.Time `json:"processed_at"`
}

// DedupState is the on-disk state for a dedup store.
type DedupState struct {
	Events map[string]EventRecord `json:"events"`
}

// DedupStore provides lightweight, file-backed event deduplication.
// It is safe for concurrent use.
type DedupStore struct {
	mu       sync.Mutex
	filePath string
	state    DedupState
}

// NewDedupStore creates or loads a dedup store from the given file path.
// If the file does not exist, an empty store is returned.
// If the file is corrupt (invalid JSON), an empty store is returned (data loss is acceptable — events will be reprocessed).
func NewDedupStore(filePath string) *DedupStore {
	s := &DedupStore{
		filePath: filePath,
		state:    DedupState{Events: make(map[string]EventRecord)},
	}

	data, err := os.ReadFile(filePath)
	if err != nil {
		// File doesn't exist or can't be read — start fresh
		return s
	}

	var loaded DedupState
	if err := json.Unmarshal(data, &loaded); err != nil {
		// Corrupt file — start fresh
		return s
	}

	if loaded.Events != nil {
		s.state = loaded
	}

	return s
}

// IsDuplicate returns true if the eventKey has been seen with the same fingerprint.
// A different fingerprint for the same key means the event has changed (e.g. new comment)
// and is NOT a duplicate.
func (s *DedupStore) IsDuplicate(eventKey, fingerprint string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	rec, ok := s.state.Events[eventKey]
	if !ok {
		return false
	}
	return rec.Fingerprint == fingerprint
}

// MarkProcessed records the event with the given fingerprint and persists to disk.
func (s *DedupStore) MarkProcessed(eventKey, fingerprint string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.state.Events[eventKey] = EventRecord{
		Fingerprint: fingerprint,
		ProcessedAt: time.Now(),
	}

	return s.save()
}

// save writes the state to disk atomically (write tmp + rename).
func (s *DedupStore) save() error {
	dir := filepath.Dir(s.filePath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("dedup: mkdir %s: %w", dir, err)
	}

	data, err := json.MarshalIndent(s.state, "", "  ")
	if err != nil {
		return fmt.Errorf("dedup: marshal: %w", err)
	}

	tmp := s.filePath + ".tmp"
	if err := os.WriteFile(tmp, data, 0644); err != nil {
		return fmt.Errorf("dedup: write tmp: %w", err)
	}

	if err := os.Rename(tmp, s.filePath); err != nil {
		return fmt.Errorf("dedup: rename: %w", err)
	}

	return nil
}

// FormatEventKey builds a stable event key from a connector type and issue/PR number.
func FormatEventKey(connectorType string, number int) string {
	return fmt.Sprintf("%s:%d", connectorType, number)
}

// FormatFingerprint builds a fingerprint from comment count and the last activity timestamp.
func FormatFingerprint(commentCount int, lastUpdatedAt *time.Time) string {
	ts := ""
	if lastUpdatedAt != nil {
		ts = lastUpdatedAt.UTC().Format(time.RFC3339)
	}
	return fmt.Sprintf("%d:%s", commentCount, ts)
}

// DedupFilePath returns the state file path for a given connector type and repo.
// The filename is sanitized to be filesystem-safe and does NOT contain tokens or secrets.
func DedupFilePath(stateDir, connectorType, owner, repo string) string {
	safe := sanitizePathPart(fmt.Sprintf("%s-%s-%s", connectorType, owner, repo))
	return filepath.Join(stateDir, fmt.Sprintf("connector-%s.json", safe))
}

func sanitizePathPart(s string) string {
	replacer := strings.NewReplacer(
		"/", "_",
		"\\", "_",
		":", "_",
		"..", "_",
	)
	return replacer.Replace(s)
}
