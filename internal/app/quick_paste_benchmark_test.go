package app

import "testing"

// Exercise the picker with 20,000 clips, two pins, 200 past selections
// and one 16 MiB file whose metadata must be checked before copying.
func BenchmarkQuickPaste(b *testing.B) {
	b.Setenv("MAHPASTES_DATA_DIR", b.TempDir())
	db, err := initDB()
	if err != nil {
		b.Fatal(err)
	}
	defer db.Close()
	a := &App{db: db}
	_, err = db.Exec(`
		WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i < 20000)
		INSERT INTO clips(id, filename, content_type, data, content_hash, created_at)
		SELECT i, printf('file-%05d', i), CASE WHEN i%3=0 THEN 'image/png' ELSE 'text/plain' END,
			CAST(printf('line %d', i) AS BLOB), printf('%064x', i), datetime('now', '-' || (20000-i) || ' seconds') FROM n;
		INSERT INTO quick_paste(clip_id, slot, uses, last_used)
		SELECT id, CASE WHEN id IN (100, 200) THEN id/100 END,
			1, unixepoch() FROM clips WHERE id%100=0;
		UPDATE clips SET content_type='video/mp4', data=zeroblob(16777216), content_hash='video' WHERE id=1;`)
	if err != nil {
		b.Fatal(err)
	}
	b.Run("Open", func(b *testing.B) {
		for b.Loop() {
			rows, err := a.QuickPasteSearch(b.Context(), "")
			if err != nil || len(rows) != QuickPasteLimit+1 || rows[0].ID != 20000 || rows[1].ID != 100 {
				b.Fatalf("opening picker: %v, %v", rows, err)
			}
		}
	})
	file := QuickPasteClip{ID: 1, Name: "file-00001", Type: "video/mp4", Hash: "video", Size: 16 << 20}
	checkFile := func(b *testing.B) {
		for b.Loop() {
			if err := a.CheckQuickPaste(b.Context(), file); err != nil {
				b.Fatal(err)
			}
		}
	}
	b.Run("CheckFile", checkFile)
	b.Run("RecordFile", func(b *testing.B) {
		for b.Loop() {
			if err := a.RecordQuickPaste(file); err != nil {
				b.Fatal(err)
			}
		}
	})
	if _, err := db.Exec(`INSERT INTO tags(id,name,color) VALUES(1,'private','#aaaaaa');
		INSERT INTO clip_tags(clip_id,tag_id) SELECT id,1 FROM clips WHERE id>1;`); err != nil {
		b.Fatal(err)
	}
	if err := a.SetHiddenTags([]int64{1}); err != nil {
		b.Fatal(err)
	}
	b.Run("CheckFileWithHiddenClips", checkFile)
	b.Run("OpenWithHiddenClips", func(b *testing.B) {
		for b.Loop() {
			rows, err := a.QuickPasteSearch(b.Context(), "")
			if err != nil || len(rows) != 1 || rows[0].ID != file.ID {
				b.Fatalf("opening picker with hidden clips: %v, %v", rows, err)
			}
		}
	})
}

func BenchmarkQuickPasteRepeatedName(b *testing.B) {
	b.Setenv("MAHPASTES_DATA_DIR", b.TempDir())
	db, err := initDB()
	if err != nil {
		b.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(`
		WITH RECURSIVE n(i) AS (VALUES(1) UNION ALL SELECT i+1 FROM n WHERE i < 20000)
		INSERT INTO clips(id, filename, content_type, data, content_hash)
		SELECT i, 'note.txt', 'text/plain', CAST(printf('line %d',i) AS BLOB), printf('%064x',i) FROM n;
		ANALYZE;`); err != nil {
		b.Fatal(err)
	}
	a := &App{db: db}
	rows, err := a.QuickPasteSearch(b.Context(), "")
	if err != nil || len(rows) == 0 || rows[0].ID != 20000 {
		b.Fatalf("opening picker: %v, %v", rows, err)
	}
	for b.Loop() {
		data, _, err := a.QuickPastePayload(b.Context(), rows[0])
		if err != nil || string(data) != "line 20000" {
			b.Fatalf("reading repeated name: %q, %v", data, err)
		}
	}
}
