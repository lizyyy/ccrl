package collections

import (
	"io"
	"time"
)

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

// RefreshResult holds the status and outcome of the most recent source refresh
// for a collection.
type RefreshResult struct {
	Status      string     `json:"status"`                  // "running", "completed", "failed"
	StartedAt   time.Time  `json:"started_at"`
	CompletedAt *time.Time `json:"completed_at,omitempty"`
	SourceCount int        `json:"source_count"`
	Error       string     `json:"error,omitempty"`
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
	// RefreshSources triggers an immediate re-fetch of all external sources
	// for the given collection. Returns an error if a refresh is already
	// running or the collection does not exist.
	RefreshSources(collection string) error
	// RefreshStatus returns the status of the most recent source refresh for
	// the given collection. Returns nil result when no refresh has been
	// triggered yet.
	RefreshStatus(collection string) (*RefreshResult, error)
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
