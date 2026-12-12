package main

import (
	"database/sql"
	"fmt"
	_ "image/gif"
	_ "image/jpeg"
	"strings"
	"sync"

	coreapp "go-clipboard/internal/app"
	"go-clipboard/internal/cliputil"

	"golang.design/x/clipboard"
	_ "golang.org/x/image/webp"
)

// ClipboardService handles clipboard copy operations.
// This is a separate struct to stay under the Wails method binding limit (~49 per struct).
type ClipboardService struct {
	app       *coreapp.App
	publishMu sync.Mutex // Serializes Copy As and Quick Paste through the OS write.
}

// NewClipboardService creates a new clipboard service.
func NewClipboardService(app *coreapp.App) *ClipboardService {
	return &ClipboardService{app: app}
}

// CopyFileToClipboard copies a clip as a file reference to the system clipboard.
func (s *ClipboardService) CopyFileToClipboard(id int64) error {
	prepared, err := s.app.PrepareClipTransferItem(id, "clipboard_file")
	if err != nil {
		return fmt.Errorf("failed to create temp file: %w", err)
	}
	return copyFilesToClipboard([]string{prepared.AbsPath})
}

// BulkCopyFilesToClipboard copies multiple clips as files to the system clipboard.
func (s *ClipboardService) BulkCopyFilesToClipboard(ids []int64) error {
	if len(ids) == 0 {
		return fmt.Errorf("no IDs provided")
	}
	var paths []string
	for _, id := range ids {
		prepared, err := s.app.PrepareClipTransferItem(id, "clipboard_file")
		if err != nil {
			return fmt.Errorf("failed to create temp file for clip %d: %w", id, err)
		}
		paths = append(paths, prepared.AbsPath)
	}
	return copyFilesToClipboard(paths)
}

// CopyClipContents copies the raw content of a clip to the system clipboard.
func (s *ClipboardService) CopyClipContents(id int64) error {
	var data []byte
	var contentType string

	row := s.app.DB().QueryRow("SELECT data, content_type FROM clips WHERE id = ?", id)
	if err := row.Scan(&data, &contentType); err != nil {
		if err == sql.ErrNoRows {
			return fmt.Errorf("clip not found")
		}
		return fmt.Errorf("failed to get clip: %w", err)
	}

	if strings.HasPrefix(contentType, "text/") || contentType == "application/json" {
		return cliputil.Write(clipboard.FmtText, data)
	}

	if strings.HasPrefix(contentType, "image/") {
		return copyImageContents(contentType, data)
	}

	return fmt.Errorf("unsupported content type for clipboard copy: %s", contentType)
}

// CopyClipAsRichText copies an HTML clip as formatted text: the HTML flavour
// plus its rendered text as the plain-text fallback, so Mail, Notes or Pages
// paste the formatting while plain-text fields still get readable text.
// "Copy Contents" keeps copying the HTML source as plain text.
func (s *ClipboardService) CopyClipAsRichText(id int64) error {
	if richTextWriter == nil {
		return fmt.Errorf("copy as rich text is not supported on this platform")
	}
	var data []byte
	var contentType string
	row := s.app.DB().QueryRow("SELECT data, content_type FROM clips WHERE id = ?", id)
	if err := row.Scan(&data, &contentType); err != nil {
		if err == sql.ErrNoRows {
			return fmt.Errorf("clip not found")
		}
		return fmt.Errorf("failed to get clip: %w", err)
	}
	if !isHTMLContentType(contentType) {
		return fmt.Errorf("only HTML clips can be copied as rich text, not %s", contentType)
	}
	doc := richTextHTML(data)
	return richTextWriter(doc, htmlPlainText(doc))
}

// isHTMLContentType reports whether a clip's content type is text/html,
// ignoring parameters such as charset.
func isHTMLContentType(contentType string) bool {
	mediaType, _, _ := strings.Cut(contentType, ";")
	return strings.EqualFold(strings.TrimSpace(mediaType), "text/html")
}
