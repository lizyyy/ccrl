package webui

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	fiber "github.com/gofiber/fiber/v2"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/mudler/LocalAGI/services/skills"
)

func TestSkillsHandlers(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "Skills Handlers Suite")
}

// buildTarGz creates a tar.gz archive in memory from a map of path->content entries.
// Directories are created automatically. If content is nil the entry is a directory.
func buildTarGz(entries map[string][]byte) ([]byte, error) {
	var buf bytes.Buffer
	gzw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gzw)

	for name, content := range entries {
		if content == nil {
			// directory entry
			if err := tw.WriteHeader(&tar.Header{
				Name:     name,
				Typeflag: tar.TypeDir,
				Mode:     0755,
			}); err != nil {
				return nil, err
			}
			continue
		}
		if err := tw.WriteHeader(&tar.Header{
			Name:     name,
			Size:     int64(len(content)),
			Mode:     0644,
			Typeflag: tar.TypeReg,
		}); err != nil {
			return nil, err
		}
		if _, err := tw.Write(content); err != nil {
			return nil, err
		}
	}
	if err := tw.Close(); err != nil {
		return nil, err
	}
	if err := gzw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func multipartBody(fieldName, fileName string, data []byte) (*bytes.Buffer, string) {
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	part, _ := writer.CreateFormFile(fieldName, fileName)
	io.Copy(part, bytes.NewReader(data))
	writer.Close()
	return body, writer.FormDataContentType()
}

func setupTestApp(stateDir string) *fiber.App {
	skillsDir := filepath.Join(stateDir, "skills")
	os.MkdirAll(skillsDir, 0755)
	svc, _ := skills.NewService(stateDir)
	app := &App{config: &Config{SkillsService: svc}}
	fiberApp := fiber.New()
	fiberApp.Post("/api/skills/import/preview", app.PreviewSkillImport)
	return fiberApp
}

var _ = Describe("PreviewSkillImport", func() {
	var (
		tmpDir   string
		fiberApp *fiber.App
	)

	BeforeEach(func() {
		var err error
		tmpDir, err = os.MkdirTemp("", "skills-preview-test-*")
		Expect(err).NotTo(HaveOccurred())
		fiberApp = setupTestApp(tmpDir)
	})

	AfterEach(func() {
		os.RemoveAll(tmpDir)
	})

	It("returns preview for a valid archive", func() {
		skillMd := []byte(`---
name: my-skill
description: A test skill
license: MIT
compatibility: all
metadata:
  author: tester
  version: "1.0"
allowed-tools: tool-a tool-b
---

# My Skill

Hello world
`)
		archive, err := buildTarGz(map[string][]byte{
			"my-skill/":                      nil,
			"my-skill/SKILL.md":              skillMd,
			"my-skill/scripts/setup.sh":      []byte("#!/bin/sh\necho hi"),
			"my-skill/references/guide.md":   []byte("# Guide"),
			"my-skill/assets/logo.png":       []byte("fake-png-data"),
		})
		Expect(err).NotTo(HaveOccurred())

		body, ct := multipartBody("file", "my-skill.tar.gz", archive)
		req, _ := http.NewRequest("POST", "/api/skills/import/preview", body)
		req.Header.Set("Content-Type", ct)

		resp, err := fiberApp.Test(req, -1)
		Expect(err).NotTo(HaveOccurred())
		Expect(resp.StatusCode).To(Equal(http.StatusOK))

		var result previewResponse
		Expect(json.NewDecoder(resp.Body).Decode(&result)).To(Succeed())

		Expect(result.Name).To(Equal("my-skill"))
		Expect(result.Description).To(Equal("A test skill"))
		Expect(result.License).To(Equal("MIT"))
		Expect(result.Compatibility).To(Equal("all"))
		Expect(result.Metadata).To(HaveKeyWithValue("author", "tester"))
		Expect(result.Metadata).To(HaveKeyWithValue("version", "1.0"))
		Expect(result.AllowedTools).To(Equal("tool-a tool-b"))
		Expect(result.Resources.Scripts).To(HaveLen(1))
		Expect(result.Resources.Scripts[0].Path).To(Equal("scripts/setup.sh"))
		Expect(result.Resources.References).To(HaveLen(1))
		Expect(result.Resources.Assets).To(HaveLen(1))
		Expect(result.Conflict.Exists).To(BeFalse())
	})

	It("rejects a bad gzip archive", func() {
		body, ct := multipartBody("file", "bad.tar.gz", []byte("this is not gzip data at all"))
		req, _ := http.NewRequest("POST", "/api/skills/import/preview", body)
		req.Header.Set("Content-Type", ct)

		resp, err := fiberApp.Test(req, -1)
		Expect(err).NotTo(HaveOccurred())
		Expect(resp.StatusCode).To(Equal(http.StatusBadRequest))

		var result map[string]string
		Expect(json.NewDecoder(resp.Body).Decode(&result)).To(Succeed())
		Expect(result["error"]).To(ContainSubstring("invalid gzip"))
	})

	It("rejects archive missing SKILL.md", func() {
		archive, err := buildTarGz(map[string][]byte{
			"my-skill/":                nil,
			"my-skill/readme.txt":      []byte("no skill md here"),
		})
		Expect(err).NotTo(HaveOccurred())

		body, ct := multipartBody("file", "no-skillmd.tar.gz", archive)
		req, _ := http.NewRequest("POST", "/api/skills/import/preview", body)
		req.Header.Set("Content-Type", ct)

		resp, err := fiberApp.Test(req, -1)
		Expect(err).NotTo(HaveOccurred())
		Expect(resp.StatusCode).To(Equal(http.StatusBadRequest))

		var result map[string]string
		Expect(json.NewDecoder(resp.Body).Decode(&result)).To(Succeed())
		Expect(result["error"]).To(ContainSubstring("SKILL.md"))
	})

	It("rejects archive with path traversal", func() {
		archive, err := buildTarGz(map[string][]byte{
			"my-skill/":                      nil,
			"my-skill/../../etc/passwd":       []byte("root:x:0:0"),
		})
		Expect(err).NotTo(HaveOccurred())

		body, ct := multipartBody("file", "traversal.tar.gz", archive)
		req, _ := http.NewRequest("POST", "/api/skills/import/preview", body)
		req.Header.Set("Content-Type", ct)

		resp, err := fiberApp.Test(req, -1)
		Expect(err).NotTo(HaveOccurred())
		Expect(resp.StatusCode).To(Equal(http.StatusBadRequest))

		var result map[string]string
		Expect(json.NewDecoder(resp.Body).Decode(&result)).To(Succeed())
		Expect(result["error"]).To(ContainSubstring("invalid path"))
	})

	It("reports conflict when skill already exists", func() {
		// Create an existing skill on disk
		existingDir := filepath.Join(tmpDir, "skills", "my-skill")
		Expect(os.MkdirAll(existingDir, 0755)).To(Succeed())
		Expect(os.WriteFile(filepath.Join(existingDir, "SKILL.md"), []byte("---\nname: my-skill\ndescription: old\n---\n"), 0644)).To(Succeed())

		skillMd := []byte("---\nname: my-skill\ndescription: A new version\n---\n\nNew content\n")
		archive, err := buildTarGz(map[string][]byte{
			"my-skill/":         nil,
			"my-skill/SKILL.md": skillMd,
		})
		Expect(err).NotTo(HaveOccurred())

		body, ct := multipartBody("file", "dup.tar.gz", archive)
		req, _ := http.NewRequest("POST", "/api/skills/import/preview", body)
		req.Header.Set("Content-Type", ct)

		resp, err := fiberApp.Test(req, -1)
		Expect(err).NotTo(HaveOccurred())
		Expect(resp.StatusCode).To(Equal(http.StatusOK))

		var result previewResponse
		Expect(json.NewDecoder(resp.Body).Decode(&result)).To(Succeed())
		Expect(result.Conflict.Exists).To(BeTrue())
		Expect(result.Conflict.Message).To(ContainSubstring("already exists"))
	})

	It("rejects archive where frontmatter name mismatches directory", func() {
		skillMd := []byte(fmt.Sprintf("---\nname: %s\ndescription: mismatch\n---\n\ncontent\n", "other-name"))
		archive, err := buildTarGz(map[string][]byte{
			"my-skill/":         nil,
			"my-skill/SKILL.md": skillMd,
		})
		Expect(err).NotTo(HaveOccurred())

		body, ct := multipartBody("file", "mismatch.tar.gz", archive)
		req, _ := http.NewRequest("POST", "/api/skills/import/preview", body)
		req.Header.Set("Content-Type", ct)

		resp, err := fiberApp.Test(req, -1)
		Expect(err).NotTo(HaveOccurred())
		Expect(resp.StatusCode).To(Equal(http.StatusBadRequest))

		var result map[string]string
		Expect(json.NewDecoder(resp.Body).Decode(&result)).To(Succeed())
		Expect(result["error"]).To(ContainSubstring("does not match directory name"))
	})

	It("does not write any files to the skills directory for a valid preview", func() {
		skillMd := []byte("---\nname: preview-only\ndescription: should not be written\n---\n\ncontent\n")
		archive, err := buildTarGz(map[string][]byte{
			"preview-only/":         nil,
			"preview-only/SKILL.md": skillMd,
		})
		Expect(err).NotTo(HaveOccurred())

		body, ct := multipartBody("file", "preview-only.tar.gz", archive)
		req, _ := http.NewRequest("POST", "/api/skills/import/preview", body)
		req.Header.Set("Content-Type", ct)

		resp, err := fiberApp.Test(req, -1)
		Expect(err).NotTo(HaveOccurred())
		Expect(resp.StatusCode).To(Equal(http.StatusOK))

		// Verify no directory was created
		_, err = os.Stat(filepath.Join(tmpDir, "skills", "preview-only"))
		Expect(os.IsNotExist(err)).To(BeTrue())
	})
})
