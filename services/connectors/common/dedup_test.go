package common_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/mudler/LocalAGI/services/connectors/common"
)

func TestCommon(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Common dedup test suite")
}

var _ = Describe("DedupStore", func() {
	var (
		tmpDir   string
		filePath string
	)

	BeforeEach(func() {
		var err error
		tmpDir, err = os.MkdirTemp("", "dedup-test-*")
		Expect(err).NotTo(HaveOccurred())
		filePath = filepath.Join(tmpDir, "dedup.json")
	})

	AfterEach(func() {
		os.RemoveAll(tmpDir)
	})

	Context("basic dedup", func() {
		It("should treat a new event as not duplicate", func() {
			store := common.NewDedupStore(filePath)
			Expect(store.IsDuplicate("issue:1", "3:2024-01-01T00:00:00Z")).To(BeFalse())
		})

		It("should treat the same fingerprint as duplicate", func() {
			store := common.NewDedupStore(filePath)
			err := store.MarkProcessed("issue:1", "3:2024-01-01T00:00:00Z")
			Expect(err).NotTo(HaveOccurred())
			Expect(store.IsDuplicate("issue:1", "3:2024-01-01T00:00:00Z")).To(BeTrue())
		})

		It("should treat a changed fingerprint as not duplicate (new comment)", func() {
			store := common.NewDedupStore(filePath)
			err := store.MarkProcessed("issue:1", "3:2024-01-01T00:00:00Z")
			Expect(err).NotTo(HaveOccurred())

			// Fingerprint changed because a new comment was added
			Expect(store.IsDuplicate("issue:1", "4:2024-01-02T00:00:00Z")).To(BeFalse())
		})

		It("should handle different event keys independently", func() {
			store := common.NewDedupStore(filePath)
			err := store.MarkProcessed("issue:1", "3:2024-01-01T00:00:00Z")
			Expect(err).NotTo(HaveOccurred())

			// Different event key — not a duplicate even with same fingerprint
			Expect(store.IsDuplicate("issue:2", "3:2024-01-01T00:00:00Z")).To(BeFalse())
		})
	})

	Context("persistence across restarts", func() {
		It("should persist state to disk and reload", func() {
			store1 := common.NewDedupStore(filePath)
			err := store1.MarkProcessed("issue:1", "3:2024-01-01T00:00:00Z")
			Expect(err).NotTo(HaveOccurred())
			err = store1.MarkProcessed("pr:5", "2:2024-01-01T12:00:00Z")
			Expect(err).NotTo(HaveOccurred())

			// Simulate restart: new store instance from the same file
			store2 := common.NewDedupStore(filePath)
			Expect(store2.IsDuplicate("issue:1", "3:2024-01-01T00:00:00Z")).To(BeTrue(), "issue:1 should still be duplicate after restart")
			Expect(store2.IsDuplicate("pr:5", "2:2024-01-01T12:00:00Z")).To(BeTrue(), "pr:5 should still be duplicate after restart")

			// New events on existing keys should not be duplicate
			Expect(store2.IsDuplicate("issue:1", "4:2024-01-02T00:00:00Z")).To(BeFalse(), "new comment on issue:1 should trigger")
		})

		It("should handle the state file not existing (first run)", func() {
			nonExistent := filepath.Join(tmpDir, "nope", "dedup.json")
			store := common.NewDedupStore(nonExistent)
			Expect(store.IsDuplicate("issue:1", "anything")).To(BeFalse())

			// MarkProcessed should create the directory and file
			err := store.MarkProcessed("issue:1", "fp1")
			Expect(err).NotTo(HaveOccurred())
			Expect(nonExistent).To(BeAnExistingFile())
		})
	})

	Context("corrupt state file", func() {
		It("should recover from invalid JSON", func() {
			// Write garbage
			err := os.WriteFile(filePath, []byte("{not valid json!!!"), 0644)
			Expect(err).NotTo(HaveOccurred())

			store := common.NewDedupStore(filePath)
			// Should not panic, should start fresh
			Expect(store.IsDuplicate("issue:1", "anything")).To(BeFalse())

			// Should be able to mark and persist
			err = store.MarkProcessed("issue:1", "fp1")
			Expect(err).NotTo(HaveOccurred())
			Expect(store.IsDuplicate("issue:1", "fp1")).To(BeTrue())
		})

		It("should recover from empty file", func() {
			err := os.WriteFile(filePath, []byte(""), 0644)
			Expect(err).NotTo(HaveOccurred())

			store := common.NewDedupStore(filePath)
			Expect(store.IsDuplicate("issue:1", "anything")).To(BeFalse())
		})

		It("should recover from valid JSON with wrong structure", func() {
			err := os.WriteFile(filePath, []byte(`{"unexpected": [1,2,3]}`), 0644)
			Expect(err).NotTo(HaveOccurred())

			store := common.NewDedupStore(filePath)
			Expect(store.IsDuplicate("issue:1", "anything")).To(BeFalse())
		})

		It("should recover from truncated JSON", func() {
			err := os.WriteFile(filePath, []byte(`{"events":{"issue:1":{"fingerprint":"fp","processed_at":"2024-01`), 0644)
			Expect(err).NotTo(HaveOccurred())

			store := common.NewDedupStore(filePath)
			Expect(store.IsDuplicate("issue:1", "anything")).To(BeFalse())
		})
	})

	Context("different event types", func() {
		It("should deduplicate issues and PRs independently", func() {
			store := common.NewDedupStore(filePath)

			issueKey := common.FormatEventKey("issue", 42)
			prKey := common.FormatEventKey("pr", 42)

			err := store.MarkProcessed(issueKey, "2:2024-01-01T00:00:00Z")
			Expect(err).NotTo(HaveOccurred())

			Expect(store.IsDuplicate(issueKey, "2:2024-01-01T00:00:00Z")).To(BeTrue())
			Expect(store.IsDuplicate(prKey, "2:2024-01-01T00:00:00Z")).To(BeFalse(), "PR with same number should be independent")
		})

		It("should detect new PR updates (comment count change)", func() {
			store := common.NewDedupStore(filePath)
			key := common.FormatEventKey("pr", 10)

			// Initial state: 1 comment
			t1 := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
			fp1 := common.FormatFingerprint(1, &t1)
			err := store.MarkProcessed(key, fp1)
			Expect(err).NotTo(HaveOccurred())

			// Same state after restart — duplicate
			store2 := common.NewDedupStore(filePath)
			Expect(store2.IsDuplicate(key, fp1)).To(BeTrue())

			// New comment added — not duplicate
			t2 := time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC)
			fp2 := common.FormatFingerprint(2, &t2)
			Expect(store2.IsDuplicate(key, fp2)).To(BeFalse())
		})

		It("should handle events with nil timestamp", func() {
			store := common.NewDedupStore(filePath)
			fp := common.FormatFingerprint(0, nil)
			Expect(fp).To(Equal("0:"))

			err := store.MarkProcessed("issue:1", fp)
			Expect(err).NotTo(HaveOccurred())
			Expect(store.IsDuplicate("issue:1", fp)).To(BeTrue())

			// Adding a comment changes the fingerprint
			t1 := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
			fp2 := common.FormatFingerprint(1, &t1)
			Expect(store.IsDuplicate("issue:1", fp2)).To(BeFalse())
		})
	})

	Context("DedupFilePath", func() {
		It("should produce safe filenames without tokens", func() {
			p := common.DedupFilePath("/pool", "github-issues", "myowner", "myrepo")
			Expect(p).To(Equal("/pool/connector-github-issues-myowner-myrepo.json"))
		})

		It("should sanitize special characters", func() {
			p := common.DedupFilePath("/pool", "github-issues", "owner/with/slash", "repo")
			Expect(filepath.Base(p)).NotTo(ContainSubstring("/"))
			Expect(filepath.Base(p)).To(ContainSubstring("owner_with_slash"))
		})
	})

	Context("FormatFingerprint", func() {
		It("should produce different fingerprints for different comment counts", func() {
			t1 := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
			fp1 := common.FormatFingerprint(1, &t1)
			fp2 := common.FormatFingerprint(2, &t1)
			Expect(fp1).NotTo(Equal(fp2))
		})

		It("should produce different fingerprints for different timestamps", func() {
			t1 := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
			t2 := time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC)
			fp1 := common.FormatFingerprint(1, &t1)
			fp2 := common.FormatFingerprint(1, &t2)
			Expect(fp1).NotTo(Equal(fp2))
		})
	})

	Context("concurrent access", func() {
		It("should be safe for concurrent reads and writes", func() {
			store := common.NewDedupStore(filePath)
			done := make(chan struct{})

			go func() {
				defer close(done)
				for i := 0; i < 50; i++ {
					key := common.FormatEventKey("issue", i)
					_ = store.MarkProcessed(key, "fp")
				}
			}()

			for i := 0; i < 50; i++ {
				key := common.FormatEventKey("issue", i)
				_ = store.IsDuplicate(key, "fp")
			}

			<-done
		})
	})
})
