package collections

import (
	"io"
	"time"
)

// Refresh state constants.
const (
	RefreshStateRunning   = "running"
	RefreshStateCompleted = "completed"
	RefreshStateFailed    = "failed"
)

// RefreshStatus tracks the state of a sources-refresh operation for a collection.
type RefreshStatus struct {
	State            string     `json:"state"`                       // running | completed | failed
	StartedAt        time.Time  `json:"started_at"`
	CompletedAt      *time.Time `json:"completed_at,omitempty"`
	SourcesRefreshed int        `json:"sources_refreshed"`
	Error            string     `json:"error,omitempty"`
}

// SearchResult is a single search result (content + metadata) for API responses.
type SearchResult struct {
	Content    string            `json:"content"`
	Metadata   map[string]string `json:"metadata,omitempty"`
	ID         string            `json:"id,omitempty"`
	Similarity float32           `json:"similarity,omitempty"`
}

// SourceInfo is a single external source for a collection.
type SourceInfo struct {
	URL            string    `json:"url"`
	UpdateInterval int       `json:"update_interval"` // minutes
	LastUpdate     time.Time `json:"last_update"`
}

// Backend is the interface used by REST handlers for collection operations.
// It is implemented by in-process state (embedded) or by an HTTP client.
type Backend interface {
	ListCollections() ([]string, error)
	CreateCollection(name string) error
	Upload(collection, filename string, fileBody io.Reader) (string, error)
	ListEntries(collection string) ([]string, error)
	GetEntryContent(collection, entry string) (content string, chunkCount int, err error)
	Search(collection, query string, maxResults int) ([]SearchResult, error)
	Reset(collection string) error
	DeleteEntry(collection, entry string) (remainingEntries []string, err error)
	AddSource(collection, url string, intervalMin int) error
	RemoveSource(collection, url string) error
	ListSources(collection string) ([]SourceInfo, error)
	EntryExists(collection, entry string) bool
	// GetEntryFilePath returns the filesystem path of the stored file for the
	// given entry. This is used to serve the original uploaded binary file.
	GetEntryFilePath(collection, entry string) (string, error)

	// RefreshSources triggers an asynchronous re-crawl of all external sources
	// for the given collection. Returns immediately. Returns an error if the
	// collection does not exist, the backend does not support refresh, or a
	// refresh is already in progress.
	RefreshSources(collection string) error
	// GetRefreshStatus returns the status of the most recent sources-refresh
	// operation for the given collection. Returns nil status (no error) when
	// no refresh has ever been triggered.
	GetRefreshStatus(collection string) (*RefreshStatus, error)
}

// Config holds the configuration for the in-process collections backend.
type Config struct {
	LLMAPIURL       string
	LLMAPIKey       string
	LLMModel        string
	CollectionDBPath string
	FileAssets       string
	VectorEngine    string
	EmbeddingModel  string
	MaxChunkingSize int
	ChunkOverlap    int
	DatabaseURL     string
}
