# Peer-to-Peer Two-Way Tag Sync — Design

**Date:** 2026-12-31
**Status:** Proposed

## 1. Summary

Introduce **Two-Way Sync** to mahpastes as a first-class peer-to-peer mode unified inside the existing Share UI and libp2p transport stack. Any $N \ge 2$ mahpastes instances (desktop apps and/or headless `mahpastesd` servers) holding a sync group's invite link (`mp-sync:v1:...`) keep a selected tag and its entire subtag hierarchy continuously synchronized in both directions — including existing clips on join, content edits, renames, metadata changes, archive/expiration changes, subtag reorganization, and deletions.

Existing one-way broadcast sharing (`mp-share:v1:...`, `/mahpastes/share/1.0.0`) remains untouched and fully backward-compatible. In the Share UI, creating a share now lets the user choose **One-way broadcast** or **Two-way sync**, and the join/follow modal automatically detects which kind of link was pasted.

## 2. Goals and non-goals

### Goals

- **Per-tag subtree sync:** Opt any tag into two-way sync; the root tag and all descendant subtags sync relative to each peer's chosen local root tag. Unrelated tags on a clip remain strictly local.
- **Full CRUD propagation:** Sync creates, content edits, renames, metadata edits, subtag adds/removes/renames/colors, archive/unarchive, expiration changes, and deletes (via tombstones).
- **Multi-peer mesh ($N \ge 2$):** Any peer holding the invite key discovers and syncs directly with any other online peer (via known peers, mDNS, Kademlia DHT rendezvous, and authenticated Peer Exchange). Running a headless `mahpastesd` in the group naturally bridges laptops that are never online simultaneously, without requiring a special server protocol.
- **Initial historical sync & arbitrary offline windows:** Joining a sync group merges existing clips from both sides. Peers offline for days or weeks converge fully via state-based anti-entropy reconciliation (no ephemeral 1-hour ring limit).
- **Deterministic conflict handling:** Concurrent offline edits to a clip's content bytes are never lost — both edits are preserved by keeping the HLC winner on the original clip and materializing the loser as a deterministic conflict copy across all peers. Scalar fields (filename, archive, expiration), metadata keys, and subtag memberships merge per-field via Last-Write-Wins (HLC).
- **End-to-end encrypted & capability-authorized:** Reuses mahpastes's persistent Ed25519 identity (`share_identity.key`) and libp2p host (QUIC/TCP, Noise, Yamux, mDNS, Kademlia DHT, AutoRelay, DCUtR hole punching) with mutual HMAC authentication and directional AES-256-GCM session framing.
- **Bounded memory & bandwidth:** Metadata/state headers reconcile first; clip blobs are content-addressed and pulled on demand in 1 MiB chunks streamed from SQLite to staging files, so metadata/tag/archive edits never re-transfer blobs.
- **Zero new external Go dependencies:** Built entirely on libraries already in `go.mod` (`go-libp2p`, `go-libp2p-kad-dht`, `go-cid`, `cbor/v2`, `modernc.org/sqlite`).

### Non-goals (v1)

- Whole-library sync (users who want everything synced can organize under a root tag, or a future milestone can layer whole-library mode on top of the same engine).
- Per-peer ACLs (read-only vs read-write roles within the same sync group) or per-peer revocation without rotating the sync group. One-way `mp-share:v1:` continues to serve read-only broadcast.
- Automatic 3-way text merge / operational transformation for concurrent text edits (conflict copies are simpler, work uniformly for images/PDFs/binaries/text, and pair naturally with mahpastes's built-in Image Comparison and editors).
- Syncing instance-local state: `quick_paste` slots, `share_links`, `watched_folders`, `api_keys`, `plugins`, and `app_settings` stay strictly local.
- Private/custom bootstrap or relay server configuration UI (orthogonal to two-way sync; inherits any future libp2p host config).

## 3. User-facing behavior

### 3.1 Unified Share view

The existing **Share** view (`#share-view`) keeps its drawer tab and emerald active-indicator dot (lit when any one-way share, follow, or two-way sync is active), and displays three sections stacked vertically:

1. **Two-Way Sync** — one card per synced tag subtree:
   - Primary label: local root tag name (e.g. `work`) with a subtle `Two-way` badge.
   - Status pill:
     - `Paused` (amber dot) — local edits continue to be tracked; network activity stopped.
     - `Synced · N peers online` (emerald dot) — connected and converged with at least one peer.
     - `Syncing…` (stone/blue pulse) — anti-entropy or blob transfer in flight.
     - `Waiting for peers · M known` (stone dot) — active, discovering/reconnecting in background (or `0 peers` right after creation before anyone joins).
   - Stats line: `K clips · last synced <reltime> · since <reltime>` (or `Waiting for first peer` before any peer has connected).
   - Actions: `Logs`, `Sync now` (hidden while paused; triggers immediate DHT lookup + dial), `Pause` / `Resume`, `Copy invite` (redacted for non-admin API keys in server mode), `Stop` (confirmation explains local clips and tags are kept untouched).
2. **Sharing** — existing one-way broadcast publications (unchanged).
3. **Following** — existing one-way broadcast follows (unchanged).

Each section has its own dashed add button, or a unified top pair of actions:
- `+ Share or Sync a Tag` opens the unified Create modal (pre-selecting One-way or Two-way depending on which button opened it, or defaulting to Two-way from the Sync section and One-way from the Sharing section).
- `+ Join Share or Sync` opens the unified Join/Follow modal.

Folder context menu's existing **Share** action opens the unified Create modal pre-selected to that tag.

### 3.2 Unified Create modal (`#create-share-modal`)

1. **Tag picker** (`<select>`): lists existing tags, disabling any tag that already overlaps an active sync subtree (or already has a one-way publication when one-way is selected).
2. **Mode selector** (two radio cards):
   - **Two-way sync** — *"Keep this tag and its subtags in sync across devices. Includes existing clips, edits, and deletes."*
   - **One-way broadcast** — *"Read-only stream of new clips to followers. Existing clips aren't sent."*
3. Clicking **Create**:
   - One-way → calls `ShareService.StartShare(tagID)` and displays `mp-share:v1:...` (existing flow unchanged).
   - Two-way → calls `ShareService.StartSync(tagID)` (which enrolls all existing clips and subtags in the tag's subtree into `sync_items` / `sync_subtags`) and displays `mp-sync:v1:...` with `Copy invite`, `Show QR`, and `Done`.
   - Warning banner for two-way: *"Treat this like a password. Anyone with this invite link can read, edit, and delete clips in this synced tag."*

### 3.3 Unified Join / Follow modal (`#follow-share-modal`)

1. User pastes a link into the `<textarea>` (`mp-share:v1:...` or `mp-sync:v1:...`).
2. Client parses the prefix immediately:
   - `mp-share:v1:...` → existing one-way Follow flow (unchanged).
   - `mp-sync:v1:...` → Two-way Sync Join flow:
     - Checks whether the invite's `sync_id` is already joined locally (shows inline error *"You're already syncing this group under `<tag>`"*).
     - Probes reachability of the invite's seed peer(s) via `TestSyncConnection(inviteString)` with spinner; if unreachable, offers `Retry` and `Join anyway` (useful when joining a mesh while the seed peer is asleep — DHT/PEX will connect as soon as any member is online).
     - Reveals local root tag input (`Assign synced tag to local root tag:`, e.g. `work` or `shared/work`).
     - Rejects a local tag that overlaps an existing sync subtree, active share, or active follow.
     - If the chosen local tag already exists and contains clips, displays an inline notice: *"Existing clips in `<tag>` will be merged with the synced group."*
     - Clicking **Join Sync** calls `ShareService.JoinSync(inviteString, localTagName)` (or `JoinSyncWithoutDial`).

### 3.4 Invite string format

```
mp-sync:v1:<base64url(CBOR{1: seed_peers, 2: symkey})>
```

- Key `1` (`seed_peers`): `[][]byte`, 1 to 3 raw 32-byte Ed25519 public keys (typically just the copying peer's own 32-byte pubkey — ~120 chars total, single-line and QR-friendly).
- Key `2` (`symkey`): 32 random bytes from `crypto/rand`.
- No IP addresses or multiaddrs (resolved via mDNS + DHT); no tag name (each peer picks its own local root tag).
- Any member of a sync group can copy an invite link from its Sync card; the generated link encodes that member's own peer ID as `seed_peers[0]` alongside the shared `symkey`.

## 4. Data model and CRDT semantics

### 4.1 Hybrid Logical Clock (HLC)

Every causal mutation carries a total-order **HLC** timestamp:

```go
type HLC struct {
    WallMS  uint64   `cbor:"1,keyasint"` // UTC milliseconds
    Counter uint16   `cbor:"2,keyasint"` // logical counter within same ms
    NodeID  [32]byte `cbor:"3,keyasint"` // raw Ed25519 pubkey of authoring peer
}
```

Total ordering `a.Compare(b)`: compare `WallMS`, then `Counter`, then `bytes.Compare(NodeID[:], b.NodeID[:])`.

**Clock update rules:**
- **Local tick (`hlc.Now()`):**
  - `pt = uint64(time.Now().UnixMilli())`
  - If `pt > state.WallMS`: `state.WallMS = pt; state.Counter = 0`
  - Else: `state.Counter++` (on `uint16` wrap, `state.WallMS++` and `state.Counter = 0`).
  - Persist highest `(WallMS, Counter)` in `syncs.hlc_wall_ms` / `syncs.hlc_counter` inside the same write transaction so HLCs never regress across app restarts.
- **Receive remote HLC (`hlc.Observe(remote)`):**
  - **Drift guard:** Reject frames carrying any HLC whose `WallMS > nowMS + MaxClockDriftMS` (`MaxClockDriftMS = 24 * 60 * 60 * 1000`, 24h) as malformed/untrusted, logging a warning (prevents a severely misconfigured peer clock from permanently pinning LWW fields into the year 2099).
  - Advance local HLC's logical frontier safely: clamp `effectiveRemoteWall = min(remote.WallMS, nowMS + 60_000)` when bumping `state.WallMS` so moderate clock skew on a remote peer cannot push our own outgoing timestamps far into the future, while still using the remote's exact `HLC` in comparisons.

### 4.2 Per-item CRDT state (`SyncItemState`)

Every clip participating in a sync group has an immutable 16-byte `item_uid` (128-bit random ID, or deterministic `conflict_uid` for conflict copies) and a materialized CRDT state stored in `sync_items`:

| Field | CRDT Type | Wire / Merge Semantics |
|---|---|---|
| `item_uid` | Immutable `[16]byte` | Globally unique clip identity within `sync_id`. |
| `created_at` | Immutable `int64` (UTC sec) | Origin creation timestamp; preserved on replicas. |
| `content_hash` | `[32]byte` (SHA-256) | Coupled with `content_type` and `content_size`. |
| `content_type` | `string` | Coupled with content bytes (e.g. PNG vs text). |
| `content_hlc` | `HLC` | Timestamp of current winning content revision. |
| `content_vc` | `map[[8]byte]uint64` | Per-item causal version vector (keyed by 8-byte peer prefix `SHA-256(node_id)[:8]`, monotonic per-peer content edit counter). Typically 1–3 entries. |
| `filename` | LWW Register `(string, HLC)` | Higher `filename_hlc` wins. |
| `is_archived` | LWW Register `(bool, HLC)` | Higher `archived_hlc` wins. |
| `expires_at` | LWW Register `(*string, HLC)` | Canonical UTC `"2006-01-02 15:04:05"` or `nil`; higher `expires_hlc` wins. |
| `metadata` | Per-key LWW-Map `map[string]{val, deleted, hlc}` | Each metadata key merges independently by `hlc`. Deletions keep a small key tombstone `{deleted: true, hlc}` so key removals propagate. |
| `rel_subtags` | Per-path LWW-Element-Set `map[string]{present, hlc}` | Keys are relative subtag paths (`""` = root tag, `"notes"`, `"a/b"`). Each path merges independently by `hlc`. |
| `deleted` / `delete_hlc` / `delete_vc` | Causal Delete Tombstone | `delete_vc` snapshots `content_vc` observed at deletion time (see §4.4). |

### 4.3 Content conflict resolution (deterministic conflict copies)

When merging local item state `L` and remote item state `R` for the same `item_uid`:

Compare `L.content_vc` and `R.content_vc`:
1. **Equal (`L.content_vc == R.content_vc`):** Already on the same content revision. No content change.
2. **Remote dominates (`R.content_vc > L.content_vc`):** Clean fast-forward. `U` adopts `R`'s `(content_hash, content_type, content_size, content_hlc, content_vc)`. If `R.content_hash != L.content_hash`, pull `R.content_hash` before committing.
3. **Local dominates (`L.content_vc > R.content_vc`):** Local is strictly newer. Keep `L`'s content.
4. **Concurrent (neither dominates the other):**
   - **Identical bytes (`L.content_hash == R.content_hash && L.content_type == R.content_type`):** Both offline peers produced the exact same content. No conflict copy needed — merge `content_vc = vcMax(L.content_vc, R.content_vc)` and `content_hlc = hlcMax(L.content_hlc, R.content_hlc)`.
   - **Divergent bytes (`L.content_hash != R.content_hash || L.content_type != R.content_type`):**
     - **Winner** = whichever of `L`, `R` has the greater `content_hlc`; **Loser** = the other.
     - On the original item `item_uid`: keep Winner's `(content_hash, content_type, content_size)` with **merged** `content_vc = vcMax(L.content_vc, R.content_vc)` and `content_hlc = Winner.content_hlc`. Because `merged_vc` strictly dominates both `L.content_vc` and `R.content_vc`, the conflict is resolved once and will never re-trigger.
     - Materialize Loser as a **new synced clip** with a **deterministic `conflict_uid`**:
       ```
       conflict_uid = SHA-256("mp-sync-v1-conflict" || sync_id || orig_item_uid || loser_content_hlc_bytes || loser_content_hash)[:16]
       ```
     - Deterministic conflict filename (using Loser's `filename`, first 6 hex chars of `SHA-256(loser.content_hlc.NodeID)`, and UTC date `YYYY-MM-DD` of `loser.content_hlc.WallMS`):
       - `"notes.md"` → `"notes (conflict a3f9c1 2026-12-31).md"`
       - `"README"` → `"README (conflict a3f9c1 2026-12-31)"`
       - `""` → `"clip (conflict a3f9c1 2026-12-31)"`
     - Conflict clip inherits Loser's `content_hash`, `content_type`, `content_hlc`, `content_vc` (initialized to `{loser_prefix: 1}` or `loser.content_vc`), `metadata`, `rel_subtags`, `is_archived`, `expires_at`, and `created_at` (with field HLCs set to `loser.content_hlc` so every peer constructs the byte-for-byte identical initial conflict item).
     - Because `conflict_uid` and all its initial fields are pure deterministic functions of `(sync_id, orig_item_uid, Loser)`:
       - Every peer that encounters the conflict independently produces the **exact same `conflict_uid`** and initial state — **zero duplicate conflict copies** in 2-peer or $N$-peer meshes.
       - Once created, the conflict clip is an ordinary synced clip: any peer can inspect, merge, rename, or delete it, and that action syncs to all peers.
       - In a 3-way offline edit (`R1 < R2 < R3`), all peers deterministically converge to `U = R3` plus `conflict_uid(U, R1)` and `conflict_uid(U, R2)`.

### 4.4 Delete semantics & edit-vs-delete resolution

- **Local delete** (or removing all synced-subtree tags from a clip):
  - Sets `deleted = 1`, `delete_hlc = hlc.Now()`, `delete_vc = copy(content_vc)`, `local_clip_id = NULL`.
- **Merging liveness (Edit-wins over concurrent delete):**
  - First merge `delete_hlc = hlcMax(L.delete_hlc, R.delete_hlc)` and `delete_vc = vcMax(L.delete_vc, R.delete_vc)` (whenever either side has a non-zero `delete_hlc`).
  - After merging `content_vc`, an item is **deleted** iff `delete_hlc` is non-zero AND `delete_vc` dominates or equals the merged `content_vc` (`delete_vc >= content_vc`) AND `delete_hlc >= revive_hlc` (where `revive_hlc` is bumped only on explicit resurrection/re-enrollment).
  - Consequence:
    - If Peer A edits `U` (`{A:1} → {A:2}`) and then deletes `U` (`delete_vc = {A:2}`), Peer B (at `{A:1}`) sees `delete_vc >= content_vc` → **Delete wins**.
    - If Peer A deletes `U` at `{A:1}` (`delete_vc = {A:1}`) while offline Peer B edits `U`'s content to `{A:1, B:1}`, `delete_vc` does **not** dominate `{A:1, B:1}` → **Edit wins** (clip survives with Peer B's edit and is resurrected on Peer A!).
    - If a clip's `rel_subtags` has zero entries with `present == true` (all synced tags were explicitly removed), the clip is treated as having left the sync group (removed locally from the synced subtree).
- **Local-safety rule when applying a remote delete/removal:**
  - Before deleting `local_clip_id` from `clips`, check whether `clip_tags` contains any tag **outside** this sync group's root subtree.
  - **No outside tags (common case):** delete the clip from `clips` (cascades `clip_tags`, `quick_paste`, `share_links`, `clip_search_pending`).
  - **Has outside tags (e.g. user also tagged it `keep-forever`):** strip only the tags inside this sync group's subtree, keep the clip alive under its outside tags, and set `sync_items.local_clip_id = NULL`.

### 4.5 Subtag hierarchy (`sync_subtags`)

A sync group anchors at each peer's `syncs.local_tag_id` (referenced by `tags.id`, so renaming the local root tag itself is strictly local and never breaks the sync).

- **Relative path mapping:**
  - Local root tag (say `shared/work`) ↔ relative path `""`.
  - Descendant tag `shared/work/notes/q1` ↔ relative path `"notes/q1"`.
  - Every segment is validated with mahpastes's existing `validateTagName` (no empty segments, no `_api`, valid UTF-8, no control chars, total local length ≤ `maxTagNameLength`).
- **Subtag records (`sync_subtags`):**
  - Keyed by `(sync_id, rel_path)` where `rel_path != ""`.
  - Tracks `color` (`color_hlc`), `deleted` (`delete_hlc`), `exists_hlc` (so empty subtags/folders created in Folder Mode sync cleanly, and subtag colors stay consistent).
  - Add-wins on equal/newer `exists_hlc >= delete_hlc`; deleting a subtag sets `deleted = 1, delete_hlc = hlc.Now()`.
  - If a live clip references `rel_path = "a/b"`, applying that clip automatically ensures ancestor tags (`root/a`, `root/a/b`) exist locally (matching `CreateTag` ancestor auto-creation).
  - **Subtag rename** (`work/drafts` → `work/final`, cascading to descendants): tombstones old `rel_path`(s), creates new `rel_path`(s) carrying the color, and updates `rel_subtags` on all affected `sync_items` in one atomic transaction.
  - **Moving a subtag out of / into a synced subtree:** moving out tombstones those subtags and removes their `rel_path` from affected items (tombstoning items left with no synced tags); moving in enrolls the subtags and clips into the sync group.
- **No overlapping sync subtrees:**
  - `StartSync(tagID)` and `JoinSync(..., localTagName)` reject any tag that is equal to, an ancestor of, or a descendant of an existing `syncs.local_tag_id`, `shares.tag_id`, or `follows.local_tag_id`.
  - `DeleteTag` and `MergeTag` block deleting or merging-away a synced root tag (same `checkTagReferencePreconditions` / `checkMergeTagPreconditions` pattern as `follows`, backed by `ON DELETE RESTRICT`).

## 5. Architecture & components

### 5.1 Module layout

`ShareManager` continues to own the single libp2p `host.Host`, Kademlia `dht.IpfsDHT`, `mdns.Service`, `share_identity.key`, and `shareLogBuffer`. A new `SyncManager` attaches to that same libp2p host (registering `/mahpastes/sync/1.0.0`) so both one-way Share and two-way Sync share one peer identity, one set of listening ports, one DHT routing table, one AutoRelay slot budget, and one diagnostic log stream.

```
┌────────────────────────────────────────────────────────┐
│  Frontend (frontend/js/share.js + frontend/index.html) │
│  Unified Share view, Create modal (1-way / 2-way),     │
│  Unified Join/Follow modal, Logs modal                 │
└───────────────────────────┬────────────────────────────┘
                            │ Wails binding / REST API
┌───────────────────────────▼────────────────────────────┐
│  ShareService (share_service.go) + APIManager          │
│  StartSync / JoinSync / StopSync / PauseSync / ...     │
└──────────────┬──────────────────────────┬──────────────┘
               │                          │
┌──────────────▼─────────┐   ┌────────────▼─────────────┐
│ ShareManager           │   │ SyncManager              │
│ (existing 1-way Share) │   │ (new 2-way Sync engine)  │
│ /mahpastes/share/1.0.0 │   │ /mahpastes/sync/1.0.0    │
└──────────────┬─────────┘   └────────────┬─────────────┘
               └──────────┬───────────────┘
                          ▼
     Shared libp2p Host · Identity · DHT · mDNS · Logs
```

New files under `internal/app/`:
- `sync_types.go` — protocol constants, caps, wire limits, frontend DTOs (`SyncInfo`, `SyncPeerInfo`).
- `sync_codec.go` — `mp-sync:v1:` invite string encode/decode and domain-separated key derivation (`sync_id`, `rendezvous_cid`, `enc_key`, `auth_key`).
- `sync_hlc.go` — Hybrid Logical Clock with drift guard, total ordering, and serialization.
- `sync_crdt.go` — Pure, DB-free CRDT state model (`SyncItemState`, `SyncSubtagState`), vector-clock dominance checks, deterministic merge, conflict-copy derivation, and canonical `state_hash` computation.
- `sync_protocol.go` — Mutual handshake, directional session key derivation, length-prefixed AES-256-GCM frame reader/writer, CBOR wire messages, and UTF-8 sanitization.
- `sync_store.go` — SQLite queries and atomic `beginWriteTx` mutations for `syncs`, `sync_items`, `sync_subtags`, `sync_peers`, initial subtree enrollment, remote apply, and tombstone GC.
- `sync_manager.go` — Group lifecycle, DHT Provide/FindProviders + PEX + known-peer dialer, simultaneous-dial deduplication, per-peer session loop, on-demand blob streamer/assembler, and `App` mutation hooks.

### 5.2 SQLite schema

Added in `internal/app/database.go` (`initDB`):

```sql
CREATE TABLE IF NOT EXISTS syncs (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    local_tag_id    INTEGER NOT NULL UNIQUE,
    symkey          BLOB    NOT NULL,
    sync_id         BLOB    NOT NULL UNIQUE, -- 16 bytes
    local_rev       INTEGER NOT NULL DEFAULT 0,
    hlc_wall_ms     INTEGER NOT NULL DEFAULT 0,
    hlc_counter     INTEGER NOT NULL DEFAULT 0,
    paused          INTEGER NOT NULL DEFAULT 0,
    last_synced_at  INTEGER,
    created_at      INTEGER NOT NULL,
    FOREIGN KEY (local_tag_id) REFERENCES tags(id) ON DELETE RESTRICT
);

CREATE TABLE IF NOT EXISTS sync_items (
    sync_row_id     INTEGER NOT NULL,
    item_uid        BLOB    NOT NULL, -- 16 bytes
    local_clip_id   INTEGER,          -- NULL when deleted or unlinked
    local_rev       INTEGER NOT NULL, -- bumped on every state change to this item
    state_hash      BLOB    NOT NULL, -- 32-byte SHA-256 of canonical CRDT state
    content_hash    TEXT    NOT NULL DEFAULT '', -- 64-char lowercase hex SHA-256
    content_type    TEXT    NOT NULL DEFAULT '',
    content_size    INTEGER NOT NULL DEFAULT 0,
    deleted         INTEGER NOT NULL DEFAULT 0,
    deleted_at      INTEGER,          -- unix seconds for 90-day tombstone GC
    state_cbor      BLOB    NOT NULL, -- full SyncItemState (HLCs, content_vc, LWW fields, metadata, rel_subtags)
    PRIMARY KEY (sync_row_id, item_uid),
    FOREIGN KEY (sync_row_id) REFERENCES syncs(id) ON DELETE CASCADE,
    FOREIGN KEY (local_clip_id) REFERENCES clips(id) ON DELETE SET NULL
);
CREATE INDEX IF NOT EXISTS idx_sync_items_rev  ON sync_items(sync_row_id, local_rev);
CREATE INDEX IF NOT EXISTS idx_sync_items_clip ON sync_items(local_clip_id) WHERE local_clip_id IS NOT NULL;
CREATE INDEX IF NOT EXISTS idx_sync_items_hash ON sync_items(sync_row_id, content_hash) WHERE deleted = 0;
CREATE INDEX IF NOT EXISTS idx_sync_items_gc   ON sync_items(deleted, deleted_at) WHERE deleted = 1;

CREATE TABLE IF NOT EXISTS sync_subtags (
    sync_row_id     INTEGER NOT NULL,
    rel_path        TEXT    NOT NULL, -- non-empty relative path ("notes", "a/b")
    local_rev       INTEGER NOT NULL,
    state_hash      BLOB    NOT NULL, -- 32-byte SHA-256
    deleted         INTEGER NOT NULL DEFAULT 0,
    deleted_at      INTEGER,
    state_cbor      BLOB    NOT NULL, -- color, color_hlc, exists_hlc, delete_hlc
    PRIMARY KEY (sync_row_id, rel_path),
    FOREIGN KEY (sync_row_id) REFERENCES syncs(id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS idx_sync_subtags_rev ON sync_subtags(sync_row_id, local_rev);

CREATE TABLE IF NOT EXISTS sync_peers (
    sync_row_id     INTEGER NOT NULL,
    peer_id         TEXT    NOT NULL, -- libp2p peer.ID string
    last_remote_rev INTEGER NOT NULL DEFAULT 0,
    last_seen_at    INTEGER,
    added_at        INTEGER NOT NULL,
    PRIMARY KEY (sync_row_id, peer_id),
    FOREIGN KEY (sync_row_id) REFERENCES syncs(id) ON DELETE CASCADE
);
```

Notes on schema choices:
- Storing CRDT clocks/maps in `state_cbor` keeps the SQLite schema compact and evolvable while indexing `local_rev`, `local_clip_id`, `content_hash`, and `deleted_at` as first-class columns for O(log N) incremental reconciliation, hook lookups, and authorized blob serving.
- `sync_items.local_clip_id` uses `ON DELETE SET NULL` so a clip deletion never accidentally cascades away a tombstone row.
- `syncs.local_tag_id` uses `ON DELETE RESTRICT` so deleting a synced root tag is always blocked until the user explicitly stops sync.
- `state_hash` is computed over canonical CBOR (deterministic RFC 8949 encoding via `cbor.CoreDetEncOptions()`). A sync group's `state_digest` is the 32-byte XOR of all `state_hash` values across `sync_items` and `sync_subtags` (order-independent and cheap to compute in SQLite or maintain incrementally!).

## 6. Cryptography, discovery, and wire protocol

### 6.1 Key derivation

All keys and identifiers derive from the 32-byte `symkey` using domain-separated SHA-256:

```
sync_id        = SHA-256("mp-sync-v1-id"         || symkey)[:16]
rendezvous_raw = SHA-256("mp-sync-v1-rendezvous" || symkey)
rendezvous_cid = CIDv1(raw, multihash(sha2-256, rendezvous_raw))
enc_key        = SHA-256("mp-sync-v1-enc"        || symkey)
auth_key       = SHA-256("mp-sync-v1-auth"       || symkey)
```

DHT observers see only `rendezvous_cid` and provider peer IDs; they cannot derive `sync_id`, `enc_key`, or `auth_key`, nor link `rendezvous_cid` to any one-way share.

### 6.2 Mutual authentication handshake (`/mahpastes/sync/1.0.0`)

Both peers authenticate to each other before exchanging any group state or peer lists (5s deadline):

1. **Initiator → Responder (64 bytes):**
   ```
   sync_id (16B) || nonce_A (16B) || HMAC-SHA256(auth_key, "mp-sync-v1-init" || sync_id || peer_A || peer_B || nonce_A) (32B)
   ```
   - Responder looks up `sync_id` among active (`paused == 0`) sync groups. Unknown or paused → `stream.Reset()`.
   - Responder verifies HMAC binding `stream.Conn().RemotePeer()` (`peer_A`) and `host.ID()` (`peer_B`). Mismatch → `stream.Reset()`. (Indistinguishable rejection prevents probing.)
2. **Responder → Initiator (48 bytes):**
   ```
   nonce_B (16B) || HMAC-SHA256(auth_key, "mp-sync-v1-resp" || sync_id || peer_B || peer_A || nonce_A || nonce_B) (32B)
   ```
   - Initiator verifies HMAC. Mismatch → `stream.Reset()`.
3. **Directional session keys:**
   ```
   key_i2r = SHA-256("mp-sync-v1-i2r" || enc_key || nonce_A || nonce_B)
   key_r2i = SHA-256("mp-sync-v1-r2i" || enc_key || nonce_A || nonce_B)
   ```
4. **Simultaneous-dial deduplication:**
   - Each sync group maintains at most one active session per remote `peer.ID`.
   - If Peer A and Peer B open streams simultaneously, the session whose initiator has the lexicographically smaller `peer.ID` wins; the duplicate stream closes cleanly after handshake.

### 6.3 Frame encryption

Reuses the exact framing format of `share_protocol.go`:

```
u32 length (BE) || 12-byte random nonce || AES-256-GCM ciphertext || 16-byte tag
```

- Max inner frame length: `MaxSyncFrameLen = ChunkSize + 4096` (~1 MiB + 4 KiB).
- AAD = `sync_id (16B) || dir (1B: 0x01 i2r, 0x02 r2i) || frame_seq (u64 BE)` where `frame_seq` starts at 1 per direction and increments by 1 per frame (defeats replay, reordering, and reflection).

### 6.4 Wire messages (CBOR)

Every decrypted frame payload is a CBOR map with a `"kind"` discriminator:

| Kind | Direction | Payload & Purpose |
|---|---|---|
| `hello` | Both (first frame) | `{my_rev, known_peer_rev, state_digest, peers: []peerID}` — announces revision cursor, XOR digest, and PEX peer list (up to 32 peers). |
| `state_batch` | Both | `{items: []SyncItemState, subtags: []SyncSubtagState, batch_max_rev, more: bool, full_scan: bool}` — up to 200 item/subtag headers per frame (no blobs). Used for both anti-entropy and live pushes. |
| `request_full_scan` | Both | `{}` — asks peer to send all headers from `rev = 0` when incremental sync finishes but `state_digest`s still differ. |
| `blob_request` | Both | `{req_id: uint64, content_hash: [32]byte}` — requests clip content bytes. Sender MUST verify `content_hash` is referenced by a live `sync_items` row in this `sync_id` before serving (prevents cross-tag probing). |
| `blob_start` | Both | `{req_id, content_hash, total_size, chunk_count}` — begins streaming response. |
| `blob_chunk` | Both | `{req_id, index, data}` — up to 1 MiB slice streamed via SQLite `SUBSTR`. |
| `blob_end` | Both | `{req_id, sha256}` — completes blob transfer. |
| `blob_not_found` | Both | `{req_id, content_hash}` — clip was updated/deleted before transfer; requester re-syncs headers or retries another peer. |
| `checkpoint` | Both | `{acked_rev: uint64, state_digest: [32]byte}` — acknowledges all headers up to `acked_rev` have been durably applied (and blobs fetched). |
| `ping` / `pong` | Both | Keepalive (every 30s idle) so dead NAT mappings are detected promptly. |

### 6.5 Anti-entropy & live sync flow

```
Peer A                                                 Peer B
  │──── Mutual HMAC Handshake ───────────────────────────►│
  │◄─── hello(revB, knownA, digestB, pexB) ──────────────►│
  │                                                       │
  │  [Fast path: digestA == digestB → already synced!]    │
  │                                                       │
  │  [Delta path: digestA != digestB]                     │
  │──── state_batch(rev > knownB, more=false) ───────────►│
  │◄─── state_batch(rev > knownA, more=false) ────────────│
  │                                                       │
  │  (For any merged item needing missing content_hash:)  │
  │◄─── blob_request(hash) ───────────────────────────────│
  │──── blob_start / blob_chunk* / blob_end ─────────────►│
  │                                                       │
  │  (Apply atomically in beginWriteTx, update digest)    │
  │◄─── checkpoint(acked_rev, new_digest) ───────────────►│
  │                                                       │
  │  [If digests still differ → request_full_scan once]   │
  │                                                       │
  │  [Live phase: stream stays open]                      │
  │  (Local edit on A → state_batch(1 item) → B pulls     │
  │   blob only if content_hash changed → checkpoint)     │
```

**Atomic blob-pending commit guarantee:**
- While a required `content_hash` is being downloaded to `share-staging/sync-<group>-<req>-*.bin`, the item's `sync_items` row is **not** advanced to the new content version (if a peer crashes mid-download, it cleanly re-requests on reconnect).
- Once `blob_end` passes SHA-256 verification, `SyncManager` opens a single `beginWriteTx(db, "sync_items")`, **re-reads** the current local `sync_items` row (in case a local edit occurred while the blob was in flight!), re-runs the pure `MergeItemState(local, remote)`, applies the clip insert/update (plus deterministic conflict copy if needed), updates `clip_tags` and `sync_items`, and commits atomically.
- If the local clip's content changed, `SyncManager` invokes post-commit callbacks to invalidate `ThumbCache` and `MarkdownImageCache`, and emits frontend events (`sync:changed`, `clip:created` / `clip:updated` / `clip:deleted`, `tag:changed`).

### 6.6 Multi-peer discovery & reconnect ladder

For each active (non-paused) sync group:
1. **Known peers (`sync_peers`):** Background dialer maintains connections to up to `MaxActivePeersPerSync = 8` peers concurrently, using the same exponential backoff ladder (`1s → 30s` with jitter) as `share_follow_timing.go`.
2. **mDNS (LAN / localhost):** Already connects peers on the local network; known peers resolve directly from peerstore without WAN DHT. Additionally, when a new mDNS peer connects, we can check if it is in `sync_peers` for any active sync and trigger an immediate dial.
3. **DHT Rendezvous:** When `MAHPASTES_SHARE_DISABLE_WAN_BOOTSTRAP != "1"`:
   - `dht.Provide(ctx, rendezvousCID, true)` on startup/join and every 20 minutes.
   - `dht.FindProvidersAsync(ctx, rendezvousCID, 16)` on startup/join, on manual `Sync now`, and every 5 minutes while fewer than `MaxActivePeersPerSync` peers are connected. Discovered peer IDs are dialed; only peers that pass the mutual HMAC handshake are persisted into `sync_peers`!
4. **PEX (Peer Exchange):** Every `hello` shares up to 32 authenticated peer IDs from `sync_peers` (ordered by `last_seen_at DESC`). New peers learned via PEX are added to `sync_peers` (capped at `MaxStoredPeersPerSync = 64`, LRU-evicted by `last_seen_at`) and dialed if under the active-connection cap.

### 6.7 Size limits & backpressure

| Limit | Value | Rationale |
|---|---|---|
| `MaxSyncableClipBytes` | `100 MiB` | Matches REST API's `maxClipUploadBytes` (`api_manager.go:86`). Clips over 100 MiB are logged as skipped in `ShareLogs` rather than blocking the group. |
| `MaxSyncHeaderFieldBytes` | `256 KiB` | Matches `MaxClipStartFieldBytes`; bounds filename + content_type + metadata JSON before allocation. |
| `ChunkSize` | `1 MiB` | Reuses existing chunk size; keeps peak RAM per transfer low. |
| `MaxConcurrentBlobPullsPerPeer` | `2` | Bounds disk staging & bandwidth per peer connection. |
| `MaxActivePeersPerSync` | `8` | Caps simultaneous mesh connections per group. |
| `MaxStreamsPerSync` | `32` | Inbound stream cap per sync group (plus `MaxStreamsPerPeer = 4`). |
| `SyncTombstoneTTL` | `90 days` | Tombstones swept at startup and every 24h; ~120 B per deleted clip. |

## 7. Integration with existing mahpastes subsystems

### 7.1 Local mutation hooks in `App`

Every local write path in `internal/app/app.go` (and callers like `watcher.go`, `api_manager.go`, Lua plugins, and expiration cleanup) notifies `SyncManager` post-commit (gated by the same `restoreGate` / `shareHooks` quiesce mechanism used for one-way Share so `RestoreBackup` never races with in-flight sync hooks!):

| Local Operation | App Entry Points | SyncManager Hook |
|---|---|---|
| Clip created with tag | `uploadFile`, `UploadFiles`, `watcher.go`, plugin `clips.create` | `OnClipTagAdded(clipID, tagID)` (enrolls clip if tag is in a synced subtree) |
| Clip content edited | `UpdateClipData` | `OnClipContentUpdated(clipID)` (increments `content_vc[self]`, updates `content_hash`/`content_type`/`content_hlc`) |
| Clip renamed | `RenameClip` | `OnClipRenamed(clipID, newFilename)` (updates `filename` + `filename_hlc`) |
| Clip metadata edited | `UpdateClipMetadata`, `SetClipMetadata`, `DeleteClipMetadata`, `SetClipMetadataBulk` | `OnClipMetadataChanged(clipID)` (diffs against stored `metadata` map, updates changed/deleted keys with new HLC) |
| Clip archive toggled | `ToggleArchive`, `BulkArchive`, `BulkUnarchive` | `OnClipArchiveChanged(clipIDs, archived)` |
| Clip expiration changed | `SetExpiration`, `CancelExpiration`, `BulkSetExpiration`, `BulkCancelExpiration` | `OnClipExpirationChanged(clipIDs, expiresAt)` |
| Clip deleted / expired / dedup-merged | `DeleteClip`, `BulkDelete`, expiration reaper, `MergeDuplicates` | `OnClipsDeleted(clipIDs)` (marks tombstones in `sync_items` using `delete_vc = content_vc`) |
| Clip tagged / untagged | `AddTagToClip`, `BulkAddTag`, `RemoveTagFromClip`, `BulkRemoveTag`, `MergeDuplicates` | `OnClipTagAdded` / `OnClipTagRemoved` (enrolls, adds/removes `rel_path`, tombstones if last synced tag removed) |
| Tag created | `CreateTag` | `OnTagCreated(tagID, name, color)` (records `sync_subtags` if under a synced root) |
| Tag renamed / color changed | `UpdateTag` | `OnTagUpdated(oldName, newName, color)` (handles color edit, intra-subtree rename cascade, move-in, and move-out) |
| Tag deleted / merged | `DeleteTag`, `MergeTag`, `RemoveEmptyTags` | `OnSubtagDeleted(oldName)` / `OnSubtagMerged(srcName, dstName)` (root tag delete/merge blocked upfront) |

**Loop prevention:** Remote mutations applied by `SyncManager` write directly via `sync_store.go` inside `beginWriteTx` and **never** call `App`'s local mutation hooks back. SQLite triggers automatically maintain `library_version` and `clip_search_pending` (FTS5 search index).

**Self-healing reconciliation safety net:** On startup (`ResumeAll`) and whenever `StartSync` / `JoinSync` enrolls a tag, `SyncManager` scans the local subtree once against `sync_items` / `sync_subtags` so any out-of-band DB change or crash between a clip commit and post-commit hook is reconciled cleanly.

### 7.2 Backup & Restore (`backup.go`)

- **Export:** `CreateBackup` exports `syncs`, `sync_items`, `sync_subtags`, and `sync_peers` in foreign-key order inside the same snapshot transaction as `clips`, `tags`, and `shares`.
- **Restore:**
  - `RestoreBackup` quiesces `SyncManager` alongside `ShareManager` before swapping tables (`Stop()` waits on `loopWG`, bounded to `loopStopTimeout`).
  - Unlike one-way `shares` (which become `invalid` under the `"keep"` identity policy because followers dial the creator's peer ID), **two-way `syncs` remain valid under ALL identity policies (`takeover`, `keep`, `none`)** because membership is authorized by `symkey` and peers discover each other via DHT rendezvous + PEX + stored `sync_peers`!
  - **Safety on restore:** Restored `syncs` rows are set to `paused = 1` (matching `follows`), and `sync_peers.last_remote_rev` is reset to `0` so when the user clicks **Resume**, a full anti-entropy reconciliation runs cleanly rather than trusting stale cursors from the backup.
  - Under `"takeover"` (same peer ID restored from an older backup), if the restored DB has an older `content_vc[self]` than other peers, those peers strictly dominate and fast-forward the restored machine on resume; if the user made local edits before resuming, `hlc.Now()` ensures fresh wall-clock HLCs.

### 7.3 Wails `ShareService` & REST API (`api_manager.go`)

**Wails bindings on `ShareService` (`share_service.go`):**
- `StartSync(tagID int64) (SyncInfo, error)`
- `JoinSync(inviteString, localTagName string) (SyncInfo, error)`
- `JoinSyncWithoutDial(inviteString, localTagName string) (SyncInfo, error)`
- `TestSyncConnection(inviteString string) error`
- `StopSync(syncID int64) error`
- `PauseSync(syncID int64) error`
- `ResumeSync(syncID int64) error`
- `ReconnectSync(syncID int64) error`
- `GetShareStatus() ShareStatus` — extended with `Syncs []SyncInfo` (additive, backward-compatible).
- `GetShareLogs(followID, publicationID, syncID int64)` (or keep `GetShareLogs` signature compatible and add `GetSyncLogs(syncID int64)` so existing Wails bindings & tests don't break!). Adding `GetSyncLogs(syncID int64)` preserves 100% existing Wails method compatibility.

**REST API routes (`api_manager.go`, all guarded by `requireUnscopedShare`):**
- `GET /api/v1/share` (`viewer`) — returns `{ shares, follows, syncs }`; redacts `invite_string` for non-admin keys just like `share_string`.
- `POST /api/v1/sync/start` (`admin`) — `{ tag_id }`
- `POST /api/v1/sync/join` (`admin`) — `{ invite_string, local_tag_name }`
- `POST /api/v1/sync/join-direct` (`admin`) — `{ invite_string, local_tag_name }`
- `POST /api/v1/sync/test-join` (`admin`) — `{ invite_string }`
- `DELETE /api/v1/sync/{id}` (`admin`)
- `PUT /api/v1/sync/{id}/pause` (`admin`)
- `DELETE /api/v1/sync/{id}/pause` (`admin`)
- `POST /api/v1/sync/{id}/reconnect` (`admin`)
- `GET /api/v1/sync/{id}/logs` (`viewer`)

## 8. Error modes & edge cases

| Condition | Behavior |
|---|---|
| Two peers edit the same clip's text/image while offline | HLC winner stays on original clip; deterministic `conflict_uid` clip created on all peers with `<stem> (conflict <peer6> <YYYY-MM-DD>)<ext>`. |
| Two peers edit different fields (A renames, B archives, C adds metadata key) | All three changes merge cleanly via per-field / per-key LWW — zero conflict copy. |
| Peer A deletes clip while offline Peer B edits its content | Edit wins (`delete_vc` does not dominate B's `content_vc`); clip resurrects with B's edited content. |
| Peer A deletes clip that Peer B also tagged with local-only tag `keep` | Peer B removes all tags inside the synced subtree from the clip, keeps the clip under `keep`, and unlinks `sync_items.local_clip_id`. |
| Peer A renames its local root tag (`work` → `job`) | Purely local; `syncs.local_tag_id` tracks `tags.id`, so sync continues uninterrupted. |
| Peer A renames a subtag (`work/a` → `work/b`) | Tombstones `rel_path="a"`, creates `"b"`, updates affected clips' `rel_subtags` atomically; Peer B's `shared/work/a` moves to `shared/work/b`. |
| Peer A & Peer B dial each other simultaneously | Lexicographically smaller `peer.ID`'s outbound stream wins; duplicate stream closes cleanly. |
| Clip > 100 MiB added to synced tag | Refused with a warning entry in `ShareLogs`; rest of the sync group continues unaffected. |
| Malicious peer requests `content_hash` of a clip outside the sync group | Refused with `blob_not_found`; responder verifies `sync_items` ownership for that `sync_id` first. |
| Malicious/broken peer sends HLC > 24h in the future | Frame rejected with warning log; session closed so LWW registers cannot be poisoned. |
| Peer crashes mid-blob download | Staging file cleaned up on error (or by 24h staging janitor); `sync_items` wasn't advanced, so reconnect resumes cleanly. |
| Peer offline for 30 days reconnects | Anti-entropy exchanges headers since `last_remote_rev` (or full scan), pulls only missing blobs, converges completely. |
| Backup restored onto another machine | Restored `syncs` start `paused = 1` with `last_remote_rev = 0`; user clicks Resume to reconcile safely without losing local edits. |

## 9. Testing strategy

### 9.1 Go unit & property tests (`internal/app/sync_*_test.go`)

- **`sync_codec_test.go`:** Invite string roundtrip, malformed prefix/base64/CBOR rejection, key domain separation, encoded length ≤ 140 chars for 1 seed peer.
- **`sync_hlc_test.go`:** Monotonicity across ticks, total ordering with NodeID tiebreaker, persistence across restarts, 24h future-drift rejection, moderate-skew clamping.
- **`sync_crdt_test.go`:**
  - Algebraic CRDT properties (commutativity, associativity, idempotency) verified with randomized multi-peer merge orders!
  - Fast-forward across multiple offline edits (`{A:1} → {A:3}`).
  - Identical concurrent edits produce no conflict copy.
  - Divergent concurrent edits across 2 and 3 peers produce identical winner + identical deterministic `conflict_uid` and filename regardless of sync order.
  - Concurrent scalar field edits (rename + archive + metadata + subtags) merge without clobbering.
  - Edit-vs-delete: delete after observed edit wins; concurrent content edit beats delete.
  - Subtag LWW-Element-Set add/remove convergence.
- **`sync_protocol_test.go`:** Mutual HMAC handshake accept/reject (wrong key, wrong peer ID, unknown/paused `sync_id`), directional session key separation, replay/reorder rejection via `frame_seq` AAD, chunked blob streaming + SHA-256 verification, cross-sync `content_hash` probe refusal.
- **`sync_manager_test.go`:** Full in-process multi-node libp2p tests (2-node and 3-node mesh):
  - Initial sync of pre-existing clips + subtags on join.
  - Full CRUD roundtrip (create, content edit, rename, metadata set/delete, archive/unarchive, expiration, subtag add/remove/rename/color, delete).
  - Outside-tag preservation on remote delete.
  - Offline concurrent edit → deterministic conflict copy on all 3 peers with zero duplicates.
  - 3-node mesh relay: A ↔ B sync, A goes offline, B ↔ C sync via PEX → C gets A's changes.
  - Simultaneous dial deduplication.
  - Pause/resume (local edits queued while paused reconcile on resume) and Stop (keeps local clips).
  - Backup & restore (`takeover`, `keep`, `none`): restored syncs start paused, resume cleanly, and converge.
  - Overlap rejection (cannot sync ancestor/descendant of existing sync, share, or follow).
  - API scope test: tag-scoped API keys denied on `/api/v1/sync/*`; viewer keys receive redacted `invite_string`.

### 9.2 End-to-end Playwright tests (`e2e/tests/share/`)

- `sync-create-join.spec.ts` — Unified Create modal (Two-way mode), invite string & QR, unified Join modal auto-detects `mp-sync:v1:`, initial existing clips + subtags appear on Peer B under chosen local root tag.
- `sync-crud.spec.ts` — Two-way create, text edit, rename, archive, subtag move, and delete propagate both ways in live UI.
- `sync-conflict.spec.ts` — Pause sync on Peer B, both peers edit the same text clip, resume → both peers show the winning clip and one conflict copy clip.
- `sync-pause-stop.spec.ts` — Pause freezes propagation and resumes cleanly; Stop removes the sync card while preserving local clips.

## 10. Implementation phasing

To keep commits reviewable and every test suite green at every step:

1. **Phase 1 — Pure CRDT, HLC, Codec, Protocol (no DB/UI yet):**
   `sync_types.go`, `sync_codec.go`, `sync_hlc.go`, `sync_crdt.go`, `sync_protocol.go` + comprehensive unit & randomized convergence tests.
2. **Phase 2 — Persistence & Store Layer:**
   SQLite migrations in `database.go`, `sync_store.go` (enrollment, atomic apply, state digest, tombstone GC), `backup.go` export/restore support + unit tests.
3. **Phase 3 — `SyncManager` Networking & `App` Hooks:**
   `sync_manager.go` (libp2p stream handler, handshake, anti-entropy, on-demand blob transfer, DHT rendezvous + PEX + mDNS), mutation hooks in `app.go` / `tag_hierarchy.go` / `watcher.go` + 2-node and 3-node integration tests.
4. **Phase 4 — Service, REST API, and Unified Share UI:**
   `share_service.go`, `api_manager.go`, `frontend/index.html`, `frontend/js/share.js`, Wails binding regeneration, and Playwright e2e tests.
5. **Phase 5 — Docs & Polish:**
   User documentation (`docs/docs/features/share-and-sync.md` or updating Share docs), `mp` CLI follow-up if desired.
