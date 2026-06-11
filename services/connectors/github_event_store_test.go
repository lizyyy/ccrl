package connectors_test

import (
	"os"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/mudler/LocalAGI/services/connectors"
)

var _ = Describe("GitHubEventStore", func() {
	var (
		tmpDir   string
		filePath string
	)

	BeforeEach(func() {
		var err error
		tmpDir, err = os.MkdirTemp("", "github-event-store-test")
		Expect(err).ToNot(HaveOccurred())
		filePath = filepath.Join(tmpDir, "events.json")
	})

	AfterEach(func() {
		os.RemoveAll(tmpDir)
	})

	Describe("basic deduplication", func() {
		It("reports unprocessed events as not processed", func() {
			store := connectors.NewGitHubEventStore(filePath)
			Expect(store.HasProcessed("42:unanswered")).To(BeFalse())
		})

		It("reports processed events as processed", func() {
			store := connectors.NewGitHubEventStore(filePath)
			err := store.MarkProcessed("42:unanswered")
			Expect(err).ToNot(HaveOccurred())
			Expect(store.HasProcessed("42:unanswered")).To(BeTrue())
		})

		It("does not confuse different keys", func() {
			store := connectors.NewGitHubEventStore(filePath)
			err := store.MarkProcessed("42:unanswered")
			Expect(err).ToNot(HaveOccurred())
			Expect(store.HasProcessed("42:unanswered")).To(BeTrue())
			Expect(store.HasProcessed("43:unanswered")).To(BeFalse())
		})
	})

	Describe("different event types for the same issue", func() {
		It("treats unanswered and mention keys independently", func() {
			store := connectors.NewGitHubEventStore(filePath)
			err := store.MarkProcessed("42:unanswered")
			Expect(err).ToNot(HaveOccurred())

			Expect(store.HasProcessed("42:unanswered")).To(BeTrue())
			Expect(store.HasProcessed("42:mention:999")).To(BeFalse())
		})

		It("tracks multiple mention events separately", func() {
			store := connectors.NewGitHubEventStore(filePath)
			Expect(store.MarkProcessed("42:mention:100")).To(Succeed())
			Expect(store.MarkProcessed("42:mention:200")).To(Succeed())

			Expect(store.HasProcessed("42:mention:100")).To(BeTrue())
			Expect(store.HasProcessed("42:mention:200")).To(BeTrue())
			Expect(store.HasProcessed("42:mention:300")).To(BeFalse())
		})
	})

	Describe("restart resilience", func() {
		It("persists state across store instances", func() {
			store1 := connectors.NewGitHubEventStore(filePath)
			Expect(store1.MarkProcessed("10:unanswered")).To(Succeed())
			Expect(store1.MarkProcessed("20:mention:555")).To(Succeed())

			// Create a new store from the same file (simulates restart)
			store2 := connectors.NewGitHubEventStore(filePath)
			Expect(store2.HasProcessed("10:unanswered")).To(BeTrue())
			Expect(store2.HasProcessed("20:mention:555")).To(BeTrue())
			Expect(store2.HasProcessed("30:unanswered")).To(BeFalse())
		})

		It("allows marking new events after reload", func() {
			store1 := connectors.NewGitHubEventStore(filePath)
			Expect(store1.MarkProcessed("10:unanswered")).To(Succeed())

			store2 := connectors.NewGitHubEventStore(filePath)
			Expect(store2.MarkProcessed("20:unanswered")).To(Succeed())

			// Both old and new events should be present
			store3 := connectors.NewGitHubEventStore(filePath)
			Expect(store3.HasProcessed("10:unanswered")).To(BeTrue())
			Expect(store3.HasProcessed("20:unanswered")).To(BeTrue())
		})
	})

	Describe("corrupt state file", func() {
		It("starts fresh when file contains invalid JSON", func() {
			err := os.WriteFile(filePath, []byte("not valid json{{{"), 0644)
			Expect(err).ToNot(HaveOccurred())

			store := connectors.NewGitHubEventStore(filePath)
			Expect(store.HasProcessed("42:unanswered")).To(BeFalse())

			// Should still be able to mark and check events
			Expect(store.MarkProcessed("42:unanswered")).To(Succeed())
			Expect(store.HasProcessed("42:unanswered")).To(BeTrue())
		})

		It("starts fresh when file is empty", func() {
			err := os.WriteFile(filePath, []byte(""), 0644)
			Expect(err).ToNot(HaveOccurred())

			store := connectors.NewGitHubEventStore(filePath)
			Expect(store.HasProcessed("1:unanswered")).To(BeFalse())

			Expect(store.MarkProcessed("1:unanswered")).To(Succeed())
			Expect(store.HasProcessed("1:unanswered")).To(BeTrue())
		})
	})

	Describe("missing state file", func() {
		It("starts fresh when file does not exist", func() {
			nonExistent := filepath.Join(tmpDir, "subdir", "missing.json")
			store := connectors.NewGitHubEventStore(nonExistent)
			Expect(store.HasProcessed("1:unanswered")).To(BeFalse())

			Expect(store.MarkProcessed("1:unanswered")).To(Succeed())
			Expect(store.HasProcessed("1:unanswered")).To(BeTrue())
		})
	})

	Describe("constructor without stateDir", func() {
		It("creates connector with nil eventStore when stateDir is empty", func() {
			watcher := connectors.NewGithubIssueWatcher(map[string]string{
				"token":      "fake-token",
				"repository": "test-repo",
				"owner":      "test-owner",
			})
			// Watcher should be created successfully without stateDir
			Expect(watcher).ToNot(BeNil())
		})

		It("creates PR connector with nil eventStore when stateDir is empty", func() {
			watcher := connectors.NewGithubPRWatcher(map[string]string{
				"token":      "fake-token",
				"repository": "test-repo",
				"owner":      "test-owner",
			})
			Expect(watcher).ToNot(BeNil())
		})
	})
})
