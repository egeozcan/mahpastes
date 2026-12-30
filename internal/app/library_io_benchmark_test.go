package app

import (
	"bytes"
	"encoding/base64"
	"io"
	"log"
	"os"
	"path/filepath"
	"testing"

	"go-clipboard/internal/fileprovider"
)

// Use the on-disk production schema in an isolated data directory.
func benchmarkLibrary(b *testing.B) *App {
	b.Helper()
	b.Setenv("MAHPASTES_DATA_DIR", b.TempDir())
	db, err := initDB()
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() {
		if err := db.Close(); err != nil {
			b.Error(err)
		}
	})
	return &App{db: db}
}

// Only the one-time hash index upgrade should need to read the media bytes.
func BenchmarkMediaLibrary(b *testing.B) {
	a := benchmarkLibrary(b)
	db := a.db
	if _, err := db.Exec(`
		WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i < 128)
		INSERT INTO clips(filename, content_type, data, content_hash, expires_at)
		SELECT printf('clip-%d.mp4', i), 'video/mp4', zeroblob(1048576), printf('%064x', i),
		       CASE WHEN i%2 = 0 THEN datetime('now', '+1 day') END FROM n;
		ANALYZE;`); err != nil {
		b.Fatal(err)
	}
	open := func(b *testing.B, upgrade bool) {
		out := log.Writer()
		log.SetOutput(io.Discard)
		defer log.SetOutput(out)
		for b.Loop() {
			if upgrade {
				b.StopTimer()
				// Recreate the previous version's schema outside the timer.
				if _, err := db.Exec(`CREATE INDEX IF NOT EXISTS idx_clips_content_hash ON clips(content_hash);
					DROP INDEX IF EXISTS idx_clips_by_hash;`); err != nil {
					b.Fatal(err)
				}
				b.StartTimer()
			}
			reopened, err := initDB()
			if err != nil {
				b.Fatal(err)
			}
			if err := reopened.Close(); err != nil {
				b.Fatal(err)
			}
		}
	}
	b.Run("Reopen", func(b *testing.B) { open(b, false) })
	b.Run("Upgrade", func(b *testing.B) { open(b, true) })
	b.Run("Duplicates", benchmarkDuplicateGroups(a, 0))
	// File Provider runs Sync once per second even while the app is idle.
	// Use a real enrollment, including its projection of the 128 media clips.
	if _, err := db.Exec("INSERT INTO tags(id, name, color) VALUES (1, 'media', '#123456')"); err != nil {
		b.Fatal(err)
	}
	store, err := fileprovider.Open(b.Context(), db)
	if err != nil {
		b.Fatal(err)
	}
	idle := func(b *testing.B) {
		for b.Loop() {
			if changed, err := store.Sync(b.Context()); err != nil || changed {
				b.Fatalf("idle sync: changed=%v, %v", changed, err)
			}
		}
	}
	b.Run("ProviderIdle", idle)
	b.Run("ProviderTag", func(b *testing.B) {
		for b.Loop() {
			if _, err := db.Exec("INSERT INTO clip_tags VALUES (1,1)"); err != nil {
				b.Fatal(err)
			}
			if changed, err := store.Sync(b.Context()); err != nil || !changed {
				b.Fatalf("tag sync: changed=%v, %v", changed, err)
			}
			b.StopTimer()
			if _, err := db.Exec("DELETE FROM clip_tags WHERE clip_id=1"); err != nil {
				b.Fatal(err)
			}
			if _, err := store.Sync(b.Context()); err != nil {
				b.Fatal(err)
			}
			b.StartTimer()
		}
	})
	// A full, recent change journal should require no work to prune.
	if _, err := db.Exec(`
		WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i < 100000)
		INSERT INTO fp_changes(id, old_parent, parent, item)
		SELECT printf('item-%d', i), '', 'active', printf('%0300d', i) FROM n;
		ANALYZE fp_changes;`); err != nil {
		b.Fatal(err)
	}
	if _, err := store.Sync(b.Context()); err != nil {
		b.Fatal(err)
	}
	b.Run("ProviderFullJournal", idle)
	if _, err := db.Exec("UPDATE clips SET content_hash = printf('%064x', (id-1)/2)"); err != nil {
		b.Fatal(err)
	}
	b.Run("DuplicatePairs", benchmarkDuplicateGroups(a, 64))
}

func benchmarkDuplicateGroups(a *App, want int) func(*testing.B) {
	return func(b *testing.B) {
		for b.Loop() {
			groups, err := a.GetDuplicateGroups()
			if err != nil || len(groups) != want {
				b.Fatalf("got %d groups, want %d: %v", len(groups), want, err)
			}
		}
	}
}

// Measure an ordinary small paste with the extra index fields, as well
// as duplicate summaries at both extremes of duplicate density.
func BenchmarkTextLibrary(b *testing.B) {
	a := benchmarkLibrary(b)
	db := a.db
	if _, err := db.Exec(`
		WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i < 20000)
		INSERT INTO clips(filename, content_type, data, content_hash)
		SELECT printf('clip-%d.txt', i), 'text/plain', CAST(printf('line %d', i) AS BLOB), printf('%064x', i)
		FROM n;`); err != nil {
		b.Fatal(err)
	}
	b.Run("Paste", func(b *testing.B) {
		files := []FileData{{
			Name: "note.txt", ContentType: "text/plain",
			Data: base64.StdEncoding.EncodeToString(bytes.Repeat([]byte("x"), 1024)),
		}}
		for b.Loop() {
			ids, err := a.UploadFiles(files, 0, 0)
			if err != nil || len(ids) != 1 {
				b.Fatalf("paste: %v, %v", ids, err)
			}
			b.StopTimer()
			if _, err := db.Exec("DELETE FROM clips WHERE id=?", ids[0]); err != nil {
				b.Fatal(err)
			}
			b.StartTimer()
		}
	})
	b.Run("Unique", benchmarkDuplicateGroups(a, 0))
	if _, err := db.Exec("UPDATE clips SET content_hash = printf('%064x', (id-1)/2)"); err != nil {
		b.Fatal(err)
	}
	b.Run("Pairs", benchmarkDuplicateGroups(a, 10000))
}

// Measure local imports through the wizard and watcher, including SQLite
// insertion but excluding fixture creation, review and cleanup.
func BenchmarkLocalImport(b *testing.B) {
	a := benchmarkLibrary(b)
	db := a.db
	root := b.TempDir()
	const size = 8 << 20
	path := filepath.Join(root, "sample.bin")
	if err := os.WriteFile(path, make([]byte, size), 0600); err != nil {
		b.Fatal(err)
	}
	a.ApproveImportRoot(root)
	if _, err := a.StartImportSession(root, false); err != nil {
		b.Fatal(err)
	}
	if info, err := a.ImportInspect("sample.bin"); err != nil || info.Error != "" {
		b.Fatalf("inspect: %+v, %v", info, err)
	}
	plan := []ImportDecision{{RelPath: "sample.bin", Action: ImportActionImport}}
	w := &WatcherManager{app: a}
	for _, source := range []string{"Wizard", "Watcher"} {
		b.Run(source, func(b *testing.B) {
			b.SetBytes(size)
			for b.Loop() {
				if source == "Wizard" {
					result, err := a.ImportApply(plan)
					if err != nil || result.Imported != 1 {
						b.Fatalf("apply: %+v, %v", result, err)
					}
				} else if id, _, err := w.importFile(path, &WatchedFolder{}); err != nil || id == 0 {
					b.Fatalf("watch: id %d, %v", id, err)
				}
				b.StopTimer()
				if _, err := db.Exec("DELETE FROM clips"); err != nil {
					b.Fatal(err)
				}
				b.StartTimer()
			}
		})
	}
}
