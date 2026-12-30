package app

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"io"
	"os"
	"strconv"
	"strings"
)

// QuickPasteClip describes a displayed revision, never the clipboard payload.
// Keep the hash in Go. The picker sends back only a row ID and query generation.
type QuickPasteClip struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Type    string `json:"type"`
	Size    int64  `json:"size"`
	Preview string `json:"preview"`
	Slot    int    `json:"slot"`
	Mode    string `json:"mode"`
	Hash    string `json:"-"`
}

// QuickPasteLimit excludes the extra row used to detect truncation.
const QuickPasteLimit = 40

// ErrQuickPasteChanged means the displayed revision is no longer available.
var ErrQuickPasteChanged = errors.New("Clip changed or is no longer available. Search again.")

const quickActive = `c.is_archived = 0 AND (c.expires_at IS NULL OR c.expires_at > CURRENT_TIMESTAMP)`

// Resolve hidden subtrees inside the same snapshot as the clips, independently
// of the main window's temporary "Show hidden clips" preference.
var quickHiddenTags = `SELECT child.id FROM tags child JOIN tags root ON child.id = root.id OR ` + underTagColSQL("child.name", "root.name") + `
	WHERE root.id IN (SELECT value FROM json_each((SELECT value FROM settings WHERE key='hidden_tags')))`

var quickVisible = quickActive + ` AND c.id NOT IN (
	SELECT ct.clip_id FROM clip_tags ct WHERE ct.tag_id IN (` + quickHiddenTags + `))`

// For a few candidates, check only their tags instead of collecting every
// hidden clip ID.
var quickVisibleByID = quickActive + ` AND NOT EXISTS (
	SELECT 1 FROM clip_tags ct WHERE ct.clip_id=c.id AND ct.tag_id IN (` + quickHiddenTags + `))`

func quickPasteSQL(query string, indexed bool) (string, []any) {
	clause, args := buildClipSearchClause(&clipSearchSpec{Query: query, InContent: true, Indexed: indexed})
	limit := strconv.Itoa(QuickPasteLimit + 1)
	var recent, score, preview string
	where := quickVisible + clause
	if query == "" {
		// The newest visible page gives a lower bound for the final page.
		// Pins and usage can only promote clips. Only join and rank rows
		// that meet that bound or have a history entry. Compare seconds
		// and ID because offsets can put text timestamps in a different order.
		// An unparseable date ranks last, below even a pre-epoch date.
		const baseRank = `coalesce(max(unixepoch(c.created_at),0),-1)`
		recent = `recent AS MATERIALIZED (
			SELECT c.id, c.created_at, ` + baseRank + ` AS base_rank
			FROM clips c INDEXED BY ` + clipListingIndex + ` WHERE ` + quickVisible + `
			ORDER BY c.created_at DESC, c.id DESC LIMIT ` + limit + `), `
		// A short page already contains every visible clip. In either
		// case check candidates without rebuilding the hidden ID set.
		where = `CASE WHEN (SELECT count(*) FROM recent) < ` + limit + `
			THEN c.id IN (SELECT id FROM recent)
			ELSE (` + baseRank + `, c.id) >= (SELECT base_rank, id FROM recent ORDER BY base_rank, id LIMIT 1)
				OR c.id IN (SELECT clip_id FROM quick_paste)
			END AND ` + quickVisibleByID
		score = `(c.id = (SELECT id FROM recent ORDER BY created_at DESC, id DESC LIMIT 1))`
		preview = clipPreviewExpr("src.")
	} else {
		score = `CASE WHEN c.filename = ? COLLATE NOCASE THEN 2 WHEN instr(lower(c.filename),lower(?)) = 1 THEN 1 ELSE 0 END`
		args = append([]any{query, query}, args...)
		// Show the matching passage even when it falls beyond the card preview.
		preview = `CASE WHEN p.content_type LIKE 'text/%' OR p.content_type='application/json' THEN
			substr(CAST(src.data AS TEXT), max(1, instr(lower(CAST(src.data AS TEXT)),lower(?))-36), 180) END`
		args = append(args, query)
	}
	// Rank metadata before reading any previews. A use adds an hour of
	// rank, capped at one day so a favorite cannot crowd out new clips forever.
	return `WITH ` + recent + `page AS MATERIALIZED (
		SELECT c.id, c.filename, c.content_type, c.content_hash, length(c.data) AS size, u.slot, ` + score + ` AS score,
		max(unixepoch(c.created_at),coalesce(u.last_used,0)) + min(24,coalesce(u.uses,0))*3600 AS recency
		FROM clips c INDEXED BY ` + clipListingIndex + ` LEFT JOIN quick_paste u ON u.clip_id=c.id
		WHERE ` + where + `
		ORDER BY score DESC, u.slot ASC NULLS LAST, recency DESC, c.id DESC LIMIT ` + limit + `)
	SELECT p.id, coalesce(p.filename,''), p.content_type, coalesce(p.content_hash,''), p.size, coalesce(p.slot,0), ` + preview + `
	FROM page p CROSS JOIN clips src ON src.id=p.id ORDER BY p.score DESC, p.slot ASC NULLS LAST, p.recency DESC, p.id DESC`, args
}

// QuickPasteSearch uses its own cancellation context, never the gallery's.
func (a *App) QuickPasteSearch(ctx context.Context, query string) ([]QuickPasteClip, error) {
	query = strings.TrimSpace(query)
	if len(query) > 1024 {
		return nil, errors.New("Search is too long. Try a shorter phrase.")
	}
	var out []QuickPasteClip
	err := a.withSearchIndex(ctx, clipSearchSpec{Query: query, InContent: true}, func(indexed bool) error {
		var err error
		out, err = a.quickPasteRows(ctx, query, indexed)
		return err
	})
	return out, err
}

func (a *App) quickPasteRows(ctx context.Context, query string, indexed bool) ([]QuickPasteClip, error) {
	stmt, args := quickPasteSQL(query, indexed)
	rows, err := a.db.QueryContext(ctx, stmt, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []QuickPasteClip{}
	for rows.Next() {
		var clip QuickPasteClip
		var text []byte
		if err := rows.Scan(&clip.ID, &clip.Name, &clip.Type, &clip.Hash, &clip.Size, &clip.Slot, &text); err != nil {
			return nil, err
		}
		clip.Preview = strings.ToValidUTF8(string(text), "")
		clip.Mode = quickPasteMode(clip.Type, clip.Size)
		out = append(out, clip)
	}
	return out, rows.Err()
}

func quickPasteMode(mime string, size int64) string {
	if size <= maxEditableTextBytes && (strings.HasPrefix(mime, "text/") || mime == "application/json") {
		return "text"
	}
	if size <= thumbMaxSourceBytes {
		switch mime {
		case "image/png", "image/jpeg", "image/jpg", "image/gif", "image/webp":
			return "image"
		}
	}
	return "file"
}

type quickReader interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

// Seek the displayed hash and ID together. The covering index supplies
// the revision fields even if the blob grew since the picker opened.
// The hash is always a string. Casting its parameter keeps SQLite from
// replanning this fixed lookup for each hash after ANALYZE.
func (clip QuickPasteClip) revisionQuery(withData bool, limit int) (string, []any) {
	const indexed = "clips c INDEXED BY " + clipHashIndex
	from := indexed + " WHERE c.content_hash=CAST(? AS TEXT)"
	if clip.Hash == "" {
		// The picker displays a legacy NULL hash as an empty string.
		// Seek both keys. An OR here can scan the index after ANALYZE.
		from = "(SELECT ? AS hash UNION ALL SELECT NULL) h CROSS JOIN " + indexed + " WHERE c.content_hash IS h.hash"
	}
	cols, extra := "1", ""
	args := []any{clip.Hash, clip.ID, clip.Name, clip.Type}
	if withData {
		cols, extra = "c.data", " AND octet_length(c.data)<=?"
		args = append(args, limit)
	}
	return "SELECT " + cols + " FROM " + from +
		` AND c.id=? AND coalesce(c.filename,'')=? AND c.content_type=? AND ` + quickVisibleByID + extra, args
}

func (clip QuickPasteClip) read(ctx context.Context, db quickReader, data *[]byte, limit int) error {
	var ok int
	var dest any = &ok
	if data != nil {
		dest = data
	}
	query, args := clip.revisionQuery(data != nil, limit)
	err := db.QueryRowContext(ctx, query, args...).Scan(dest)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrQuickPasteChanged
	}
	return err
}

// Displayed pins are only hints. Recheck visibility by hash and ID inside
// the write transaction. Only a pin missing from that result (filtered,
// changed or no longer visible) needs the full listing index fallback.
var reclaimQuickPasteSlotsSQL = `UPDATE quick_paste SET slot=NULL WHERE slot IS NOT NULL
	AND clip_id NOT IN (
		SELECT c.id FROM json_each(?) h CROSS JOIN clips c INDEXED BY ` + clipHashIndex + `
		WHERE c.content_hash=h.value AND c.id=h.key AND ` + quickVisibleByID + `)
	AND clip_id NOT IN (
		SELECT c.id FROM clips c INDEXED BY ` + clipListingIndex + `
		WHERE c.id IN (SELECT clip_id FROM quick_paste WHERE slot IS NOT NULL) AND ` + quickVisibleByID + `)`

// QuickPastePin toggles a favorite without renumbering other visible slots.
func (a *App) QuickPastePin(ctx context.Context, clip QuickPasteClip, displayed ...QuickPasteClip) error {
	var hints string
	if clip.Slot == 0 {
		pins := make(map[int64]string)
		for _, row := range displayed {
			if row.Slot != 0 {
				pins[row.ID] = row.Hash
			}
		}
		data, err := json.Marshal(pins)
		if err != nil {
			return err
		}
		hints = string(data)
	}

	tx, err := beginWriteTx(a.db, "quick_paste")
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := clip.read(ctx, tx, nil, 0); err != nil {
		return err
	}
	if clip.Slot != 0 {
		if _, err := tx.ExecContext(ctx, "UPDATE quick_paste SET slot=NULL WHERE clip_id=? AND slot=?", clip.ID, clip.Slot); err != nil {
			return err
		}
	} else {
		if _, err := tx.ExecContext(ctx, reclaimQuickPasteSlotsSQL, hints); err != nil {
			return err
		}
		var slot int
		err = tx.QueryRowContext(ctx, `WITH slots(n) AS (VALUES(1),(2),(3),(4),(5),(6),(7),(8),(9))
		SELECT n FROM slots WHERE n NOT IN (SELECT slot FROM quick_paste WHERE slot IS NOT NULL) ORDER BY n LIMIT 1`).Scan(&slot)
		if errors.Is(err, sql.ErrNoRows) {
			return errors.New("All 9 slots are full. Clear search and unpin a clip first.")
		}
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO quick_paste(clip_id,slot) VALUES(?,?)
		ON CONFLICT(clip_id) DO UPDATE SET slot=excluded.slot`, clip.ID, slot); err != nil {
			return err
		}
	}
	return tx.Commit()
}

const recordQuickPasteSQL = `INSERT INTO quick_paste(clip_id,uses,last_used)
	SELECT id,1,unixepoch() FROM clips INDEXED BY ` + clipHashIndex + ` WHERE id=? AND content_hash=CAST(? AS TEXT)
	ON CONFLICT(clip_id) DO UPDATE SET uses=uses+1,last_used=excluded.last_used`

// RecordQuickPaste updates the rank of the revision successfully copied.
func (a *App) RecordQuickPaste(clip QuickPasteClip) error {
	_, err := a.db.Exec(recordQuickPasteSQL, clip.ID, clip.Hash)
	return err
}

// QuickPastePayload prepares a leased path or bounded clipboard data. Never
// return these bytes to the webview. Recheck after a potentially slow export.
func (a *App) QuickPastePayload(ctx context.Context, clip QuickPasteClip) ([]byte, string, error) {
	if clip.Mode == "file" {
		if err := clip.read(ctx, a.db, nil, 0); err != nil {
			return nil, "", err
		}
		item, err := a.PrepareClipTransferItem(clip.ID, "clipboard_file")
		if err != nil {
			return nil, "", err
		}
		return nil, item.AbsPath, clip.read(ctx, a.db, nil, 0)
	}
	var data []byte
	limit := maxEditableTextBytes
	if clip.Mode == "image" {
		limit = thumbMaxSourceBytes
	}
	if err := clip.read(ctx, a.db, &data, limit); err != nil {
		return nil, "", err
	}
	if clip.Mode == "image" {
		if _, err := PasteImageConfig(data); err != nil {
			return nil, "", err
		}
	}
	return data, "", nil
}

// QuickPasteThumbnail reuses the gallery cache. Even a passthrough original
// is size checked and downscaled before it crosses the native panel bridge.
func (a *App) QuickPasteThumbnail(ctx context.Context, clip QuickPasteClip) string {
	if a.thumbCache == nil || clip.Mode != "image" || !isContentHash(clip.Hash) {
		return ""
	}
	if err := clip.read(ctx, a.db, nil, 0); err != nil {
		return ""
	}
	entry, hash, err := a.thumbCache.ensure(ctx, clip.ID, clip.Hash)
	if err != nil || hash != clip.Hash {
		return ""
	}
	var data []byte
	if entry.original {
		if clip.read(ctx, a.db, &data, 2<<20) != nil {
			return ""
		}
	} else {
		f, err := os.Open(entry.path)
		if err != nil {
			return ""
		}
		defer f.Close()
		data, err = io.ReadAll(io.LimitReader(f, 2<<20))
		if err != nil {
			return ""
		}
	}
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width > 2048 || cfg.Height > 2048 || ctx.Err() != nil {
		return ""
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return ""
	}
	var out bytes.Buffer
	if png.Encode(&out, scaleToFit(src, 80)) != nil {
		return ""
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(out.Bytes())
}
