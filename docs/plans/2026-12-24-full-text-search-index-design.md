# Full-Text Search Index — Design Document

**Date:** 2026-12-24
**Status:** Implemented with this document

## Problem

Content search reads the library. Every query with **Search file contents** on,
every Quick Paste keystroke and every `mp clip list --search` runs

```sql
CAST(c.data AS TEXT) LIKE '%query%'
```

over the bytes of every text and JSON clip. On 80 MB of text (25,755 clips of
4 KB) that takes 160–640 ms per keystroke, and it grows with the library. A
query that matches nothing is as slow as one that matches everything.

The library is about to grow faster (automatic clipboard history, text
extracted from images), so the scan has to go first.

## Goals

1. Content search cost follows the number of matches, not the size of the
   library.
2. **The index never changes results.** Same clips, same order, same totals as
   the scan it replaces, at every moment, including while it is being built.
3. No write path has to know the index exists. About twenty statements in the
   app, REST API, plugins, tag server, share follower and restore write to
   `clips`, and there will be more.
4. A missing, stale or damaged index does not break search, and can never make
   saving, editing or deleting a clip fail.
5. No new dependency and no CGO: FTS5 is already compiled into
   `modernc.org/sqlite`.

## Non-goals

- **What search matches.** Still a case-insensitive substring of the filename,
  the type and the text of `text/*` and `application/json` clips. No ranking,
  stemming, query syntax or Unicode case folding.
- **Defaults and UI.** Plain search stays a local filter over the loaded cards,
  and **Search file contents** stays an option.
- **`GET /api/v1/clips?search=` without `search_content`.** That older path also
  matches the bytes of images and other binaries and treats `%` and `_` as
  wildcards. Moving it to the index would change a public API's results. `mp`
  and the web UI already send `search_content`.
- OCR and PDF text. See [Later](#later).

## Design

### Overview

```
 any writer ──► clips ──trigger──► clip_search_pending
                                        │
                              background indexer (batches)
                                        ▼
                                   clip_search (FTS5)

 search = clips whose id is in clip_search MATCH … or in clip_search_pending,
          and whose text really contains the query
```

Three rules make it safe:

- **Triggers only take notes.** They record a clip id in an ordinary table.
  They never touch the FTS5 table.
- **The index only proposes.** Each candidate is checked against the stored
  text with the same `LIKE` as before.
- **A clip in the pending table is always a candidate.** Until the indexer has
  caught up with it, it is scanned as it is today.

So a clip is missed only if the index has lost it *and* nothing marked it
pending, which the triggers and the single-transaction indexer rule out.

### Schema

```sql
CREATE VIRTUAL TABLE clip_search USING fts5(
    body, content='', contentless_delete=1, tokenize='trigram', detail='none');

CREATE TABLE clip_search_pending (
    clip_id INTEGER PRIMARY KEY,
    state   INTEGER NOT NULL DEFAULT 0   -- 0: to index, 1: too large, always scanned
);
```

The FTS rowid is the clip id. Three triggers on `clips` fill the pending table:

| Trigger | Fires for |
|---|---|
| `AFTER INSERT` | text-like clips |
| `AFTER UPDATE OF data, content_type` | clips that are or were text-like |
| `AFTER DELETE` | text-like clips |

Archiving, tagging, renaming and expiry changes do not touch the index. The
filename and type are not in it either: they come from the covering listing
index, which every listing already walks.

**Tokenizer: trigram.** Search is a substring match (`voic` finds `invoice`,
`_100%` finds itself), which word tokenizers cannot do.

**`detail='none'`, verified against the text.** Measured on the same 80 MB:

| | Index size | Build | `the` (19,340 hits) | `return err` (2,463) | no match |
|---|---|---|---|---|---|
| Scan (today) | — | — | 157–181 ms | 334–524 ms | 198–292 ms |
| `detail=full` | 173 MB (2.16×) | 55 s | 100 ms | 125 ms | 0.7 ms |
| `detail=column` | 69 MB (0.86×) | 40 s | 78 ms | 80 ms | 0.9 ms |
| **`detail=none`** | **25 MB (0.32×)** | **33 s** | **88 ms** | **81 ms** | **2.3 ms** |

(All rows except the scan include the check against the text.)

`none` stores only which clips contain each trigram, not where. A query becomes
the AND of its trigrams, which can propose clips that contain all the pieces
apart from each other. The check removes them. The check is needed at any
detail level, because the tokenizer folds case for all of Unicode and `LIKE`
only for ASCII. Since we pay for it anyway, positions buy nothing and cost
seven times the space.

**Contentless.** The text is already in `clips`. `contentless_delete=1` lets a
row be removed by id without supplying the old text.

### Why the proposal is always complete

If `LIKE` matches, the index must propose the clip. `LIKE` compares code
points, folding only ASCII. The tokenizer reads code points with the same
decoding rules, folds a superset of what `LIKE` folds, and maps one code point
to one code point. So a run of code points that `LIKE` accepts yields the same
trigrams on both sides. `LIKE` stops at a NUL byte and the tokenizer skips it,
which can only add candidates.

This is tested directly: a randomized test compares indexed and scanned results
over ASCII, accented, CJK, emoji, invalid UTF-8 and NUL-ridden text.

### Queries

`buildClipSearchClause` is the single place that renders a content match, so
the gallery, REST, `mp` and Quick Paste all change with it:

```sql
(text-like AND (c.id IN (SELECT rowid FROM clip_search WHERE clip_search MATCH ?)
             OR c.id IN (SELECT clip_id FROM clip_search_pending))
 AND CAST(c.data AS TEXT) LIKE ? ESCAPE '\')
```

One statement means one snapshot: the index and the pending table are always
read as of the same commit.

The scan is used unchanged when the index cannot help: fewer than three
characters, a NUL or invalid UTF-8 in the query, or no usable index. Long
queries use at most 32 trigrams, spread across the query. The check makes any
subset correct.

### Indexer

One goroutine per app (`searchIndexer`), started by `Bootstrap` and stopped by
`Shutdown` before the database closes. It looks for work every 10 seconds, and
at once after a restore. Lag costs only scanning the few pending clips, so
nothing needs to signal it on each write.

A batch is one write transaction (`beginWriteTx`): pick pending clips, newest
first, up to 64 clips or 128 KiB of text; delete their old index rows; index
the current text; clear them from pending. Reading the clip inside the
transaction means an edit cannot slip between reading and marking it done, and
a crash leaves either all of it or none.

- The write lock is held for one batch. The indexer then sleeps at least as
  long as the batch took, so a first build of a large library never holds more
  than half of the write time.
- Clips over 1 MiB of text are marked `state = 1` and scanned on each search.
  Indexing one would hold the lock for about half a second per MiB, while
  scanning it costs about 5 ms.
- `SQLITE_BUSY` is normal (a restore, a compaction). The batch rolls back and is
  retried on the next round.

### First start and definition changes

`ensureSearchIndex` runs in `initDB`. It compares the stored definition of all
five objects with the ones in the code. If any is missing or different, one
transaction drops them all, creates them and marks every text-like clip
pending. The definition in the code is the version number; there is no
separate one to forget to raise.

The first start after the upgrade is therefore quick (it lists ids from the
listing index and reads no clip), search works immediately by scanning, and it
gets faster as the backlog shrinks.

If an older mahpastes opens the library, the triggers keep noting changes and
nothing else happens. The newer version picks up from there.

### Failure handling

| Failure | Result |
|---|---|
| Index cannot be created | Logged. Search scans, as before this change |
| Indexed query fails, scan succeeds | The scan's result is returned. If the error is not a passing one (busy, I/O, full disk), the index is dropped and rebuilt in the background, at most three times per run |
| Scan fails too | The error is returned; the index is not blamed |
| Indexer batch fails | Rolled back and retried; clips stay pending, so results stay right |

Damage is noticed when SQLite reports an error. Bytes that happen to decode as
a valid index with fewer clips in it would go unnoticed, like a flipped bit in
a stored clip. Nothing checks for that: a full check costs as much as a
rebuild.

### Restore, backup and compaction

- **Backup:** neither table is in `backupTables`, so nothing changes in the
  format. The index describes this database, like `library_version`.
- **Restore:** replacing the rows fires the triggers, so every restored clip is
  pending in the same commit and a reused id can never reach an old index row.
  The indexer is paused for the duration and woken afterwards.
- **Compact database:** the indexer is paused, and the index is merged
  (`optimize`) before `VACUUM`.

### Privacy

The index holds fragments of clip text, in the same file and with the same
protection as the clips. As with SQLite's own free pages, traces of a deleted
clip can stay on disk until space is reused. **Compact database** removes both.

## Alternatives considered

- **Index from the triggers.** Always up to date, but each save would wait for
  indexing (0.4 ms per KB), a damaged index would block saving and deleting,
  and FTS5 writes inside a trigger can disturb `last_insert_rowid()`, which the
  upload paths use for the new clip's id.
- **Index from Go at each write site.** Twenty places to change now, and the
  next one to forget is a silent miss.
- **External-content table.** Deleting needs the old text at the time of the
  delete, and a mismatch corrupts the index.
- **Trust the index, skip the check.** Results would differ between indexed
  and pending clips, and between two- and three-letter queries.
- **A Go search library (Bleve).** A second store to keep consistent, back up,
  lock and compact, and a large dependency.

## Testing

- **Parity:** randomized documents and queries, indexed against scanned, for
  the gallery and Quick Paste, before, during and after indexing.
- **Every kind of write:** insert, edit, type change both ways, delete, id
  reuse, restore, grow past and shrink below the size limit.
- **Lifecycle:** upgrade of a library without the index, changed definition,
  dropped trigger, stop during a build, restore and compaction with the indexer
  running, all under `-race`.
- **Failure:** damaged index is bypassed and rebuilt; clip writes work while it
  is damaged.
- **Listing rules:** the indexed queries go through the existing check that no
  listing reads past a clip's blob.
- **End to end:** content search in the web UI and through REST after edits and
  deletes.

## Later

- Text from images (OCR) and PDFs: store it beside the clip, index it as a
  second column and check against it the same way.
- Make content search the default now that it is cheap.
- Move the older REST `search` path over, as an API change of its own.
