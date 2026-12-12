package main

import (
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	coreapp "go-clipboard/internal/app"
)

type PasteOptions struct {
	Revision string        `json:"revision"`
	Options  []PasteOption `json:"options"`
}
type PasteOption struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Detail string `json:"detail"`
}

type pasteSource struct {
	mime string
	data []byte
}

var errPasteChanged = errors.New("Selection changed or expired. Open Copy As again.")

// Read one snapshot in selection order. Guard the blob in SQL so even a
// replaced or oversized clip cannot cause an unbounded allocation.
func (s *ClipboardService) pasteSelection(ids []int64, load bool) ([]pasteSource, string, error) {
	if len(ids) == 0 || len(ids) > 100 {
		return nil, "", errors.New("Select between 1 and 100 clips.")
	}
	tx, err := s.app.DB().Begin()
	if err != nil {
		return nil, "", err
	}
	defer tx.Rollback()
	digest := sha256.New()
	remaining := pasteInputLimit
	var sources []pasteSource
	seen := map[int64]bool{}
	for _, id := range ids {
		if seen[id] {
			return nil, "", errPasteChanged
		}
		seen[id] = true
		var src pasteSource
		var hash string
		var size int
		limit := remaining
		if !load {
			limit = -1
		}
		err = tx.QueryRow(`SELECT content_type, coalesce(content_hash,''), octet_length(data),
 CASE WHEN octet_length(data)<=? THEN data END FROM clips WHERE id=? AND
 (expires_at IS NULL OR expires_at>CURRENT_TIMESTAMP)`, limit, id).Scan(&src.mime, &hash, &size, &src.data)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, "", errPasteChanged
		}
		if err != nil {
			return nil, "", err
		}
		remaining -= size
		if remaining < 0 {
			return nil, "", errPasteLarge
		}
		fmt.Fprintf(digest, "%d %q %q %d\n", id, src.mime, hash, size)
		sources = append(sources, src)
	}
	return sources, fmt.Sprintf("%x", digest.Sum(nil)), nil
}

func (s *ClipboardService) CopyAsOptions(ids []int64) (PasteOptions, error) {
	sources, rev, err := s.pasteSelection(ids, true)
	if err != nil {
		return PasteOptions{}, err
	}
	list, err := pasteChoices(sources)
	return PasteOptions{Revision: rev, Options: list.options()}, err
}

func (s *ClipboardService) CopyAs(ids []int64, revision, format string) error {
	// A global shortcut can open Quick Paste mid-conversion. Queue its
	// write behind this one so a slower gallery copy cannot overwrite it.
	s.publishMu.Lock()
	defer s.publishMu.Unlock()
	sources, rev, err := s.pasteSelection(ids, true)
	if err != nil {
		return err
	}
	if revision != rev {
		return errPasteChanged
	}
	result, err := convertPaste(sources, format)
	if err != nil {
		return err
	}
	_, current, err := s.pasteSelection(ids, false)
	if err != nil {
		return err
	}
	if current != rev {
		return errPasteChanged
	}
	return writeQuickPaste(result.clip(), result.data, "")
}

func (p pasteSource) clip() coreapp.QuickPasteClip {
	mode := "text"
	if strings.HasPrefix(p.mime, "image/") {
		mode = "image"
	}
	return coreapp.QuickPasteClip{Mode: mode, Type: p.mime, Size: int64(len(p.data))}
}
