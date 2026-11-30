package api

import (
	"crypto/rand"
	"encoding/hex"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"

	"github.com/JRAdams472/SCSHLetsMeetAndEat/backend/internal/markdown"
)

// maxUploadBytes bounds image uploads at 5 MiB — generous for resized photos,
// small enough to protect the SQLite-adjacent data volume.
const maxUploadBytes = 5 << 20

// uploadContentTypes maps sniffed content types to their file extension.
var uploadContentTypes = map[string]string{
	"image/jpeg": ".jpg",
	"image/png":  ".png",
	"image/webp": ".webp",
	"image/gif":  ".gif",
}

// uploadNamePattern matches exactly the filenames createUpload generates, so
// path traversal and unexpected files are impossible by construction.
var uploadNamePattern = regexp.MustCompile(`\A[0-9a-f]{32}\.(jpg|png|webp|gif)\z`)

// createUpload handles POST /api/v1/admin/uploads. It accepts one image file
// in the "file" multipart field, validates type and size, stores it under a
// random name, and returns the public URL path for use in event banners and
// Markdown content.
func (a *API) createUpload(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireAdmin(w, r); !ok {
		return
	}
	if a.uploadsDir == "" {
		writeError(w, http.StatusServiceUnavailable, "uploads_disabled", "image uploads are not configured")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxUploadBytes+1<<20)
	if err := r.ParseMultipartForm(maxUploadBytes); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_upload", "the image file is too large or the form is invalid — images must be under 5 MB")
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "missing_file", "choose an image file to upload")
		return
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, maxUploadBytes+1))
	if err != nil || len(data) == 0 {
		writeError(w, http.StatusBadRequest, "invalid_upload", "the image file could not be read")
		return
	}
	if len(data) > maxUploadBytes {
		writeError(w, http.StatusBadRequest, "file_too_large", "images must be under 5 MB")
		return
	}

	ext, ok := uploadContentTypes[http.DetectContentType(data)]
	if !ok {
		writeError(w, http.StatusBadRequest, "unsupported_type", "images must be JPEG, PNG, WebP, or GIF files")
		return
	}
	_ = header

	nameBytes := make([]byte, 16)
	if _, err := rand.Read(nameBytes); err != nil {
		writeError(w, http.StatusInternalServerError, "upload_failed", "the upload could not be saved")
		return
	}
	name := hex.EncodeToString(nameBytes) + ext

	if err := os.MkdirAll(a.uploadsDir, 0o750); err != nil {
		writeError(w, http.StatusInternalServerError, "upload_failed", "the upload could not be saved")
		return
	}
	if err := os.WriteFile(filepath.Join(a.uploadsDir, name), data, 0o640); err != nil {
		writeError(w, http.StatusInternalServerError, "upload_failed", "the upload could not be saved")
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{
		"upload": map[string]string{
			"name": name,
			"url":  "/api/v1/uploads/" + name,
		},
	})
}

// serveUpload handles GET /api/v1/uploads/{name}. Filenames are constrained
// to the exact pattern createUpload generates, which makes path traversal
// impossible. Content is served from disk with its extension-implied type.
func (a *API) serveUpload(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if !uploadNamePattern.MatchString(name) {
		writeError(w, http.StatusNotFound, "not_found", "image not found")
		return
	}
	if a.uploadsDir == "" {
		writeError(w, http.StatusNotFound, "not_found", "image not found")
		return
	}
	path := filepath.Join(a.uploadsDir, name)
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		writeError(w, http.StatusNotFound, "not_found", "image not found")
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'")
	http.ServeFile(w, r, path)
}

// previewMarkdown handles POST /api/v1/admin/markdown-preview, rendering
// Markdown to the same sanitized HTML the public site will display. The
// editor uses it for live preview so admins see exactly what members will.
func (a *API) previewMarkdown(w http.ResponseWriter, r *http.Request) {
	if _, ok := a.requireAdmin(w, r); !ok {
		return
	}
	var body struct {
		Markdown string `json:"markdown"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	html, err := markdown.Render(body.Markdown)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_markdown", "the Markdown could not be rendered")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"html": html})
}
