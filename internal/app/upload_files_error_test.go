package app

import (
	"encoding/base64"
	"errors"
	"strings"
	"testing"
)

// UploadFiles used to swallow a per-file failure and return nil, so the UI
// announced "N uploaded" for a file that was never stored. It still stores the
// rest of the batch, and now says which files it could not.
func TestUploadFilesReportsFilesItCouldNotStore(t *testing.T) {
	app, cleanup := setupTestApp(t)
	defer cleanup()

	good := func(name string) FileData {
		return FileData{Name: name, ContentType: "text/plain", Data: base64.StdEncoding.EncodeToString([]byte("body of " + name))}
	}
	ids, err := app.UploadFiles([]FileData{
		good("a.txt"),
		{Name: "broken.bin", ContentType: "application/octet-stream", Data: "%%% not base64 %%%"},
		good("b.txt"),
	}, 0, 0)

	var upErr *UploadFilesError
	if !errors.As(err, &upErr) {
		t.Fatalf("UploadFiles error = %v, want an *UploadFilesError", err)
	}
	if upErr.Total != 3 || len(upErr.Failed) != 1 || upErr.Failed[0].Name != "broken.bin" {
		t.Fatalf("error = %+v, want 1 of 3 failed: broken.bin", upErr)
	}
	if got := err.Error(); !strings.HasPrefix(got, "1 of 3 files could not be stored: broken.bin (") {
		t.Fatalf("error text = %q", got)
	}

	// The other two were stored.
	var n int
	if err := app.db.QueryRow("SELECT COUNT(*) FROM clips WHERE filename IN ('a.txt', 'b.txt')").Scan(&n); err != nil || n != 2 {
		t.Fatalf("stored good files = %d (err %v), want 2", n, err)
	}

	// The stored clips' ids come back in order, error or not.
	if len(ids) != 2 {
		t.Fatalf("ids = %v, want the two stored clips", ids)
	}
	for i, name := range []string{"a.txt", "b.txt"} {
		var got string
		if err := app.db.QueryRow("SELECT filename FROM clips WHERE id = ?", ids[i]).Scan(&got); err != nil || got != name {
			t.Fatalf("ids[%d] = %d names %q (err %v), want %s", i, ids[i], got, err, name)
		}
	}

	// A batch with nothing wrong still returns nil.
	ids, err = app.UploadFiles([]FileData{good("c.txt")}, 0, 0)
	if err != nil || len(ids) != 1 {
		t.Fatalf("clean batch: ids %v, err %v", ids, err)
	}
}

func TestUploadContentTypeDetection(t *testing.T) {
	for _, tc := range []struct {
		name, declared, body, wantSource, wantStored string
	}{
		{"json.txt", "text/plain", "\u2002{\"a\":true}\n", "text/plain", "application/json"},
		{"scalar", "", " 42 ", "", "application/json"},
		{"html", "", "\r\n<!DOCTYPE html><html>", "", "text/html"},
		{"invalid.json", "text/plain", "{oops", "text/plain", "text/plain"},
		{"raw.bin", "application/octet-stream", "42", "application/octet-stream", "application/octet-stream"},
		{"notes.md", "text/plain", "42", "text/markdown", "text/markdown"},
	} {
		got := newClipUpload(tc.name, tc.declared, []byte(tc.body))
		if stored := got.storedType(); stored != tc.wantStored || string(got.data) != tc.body {
			t.Errorf("%s: got type %q, body %q, want %q and original body", tc.name, stored, got.data, tc.wantStored)
		}
		if got.sourceType != tc.wantSource {
			t.Errorf("%s: source type %q, want %q", tc.name, got.sourceType, tc.wantSource)
		}
	}
}
