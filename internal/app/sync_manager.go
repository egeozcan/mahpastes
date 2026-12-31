package app

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ipfs/go-cid"
	libp2pcrypto "github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
)

// SyncCallbacks lets App plug cache invalidation and temp-file cleanup into
// SyncManager without SyncManager holding a direct *App reference.
type SyncCallbacks struct {
	OnContentChanged func(clipIDs []int64)
	OnClipsDeleted   func(clipIDs []int64)
}

// SyncClipRef identifies one synced item captured BEFORE a local clip deletion
// (because ON DELETE SET NULL clears sync_items.local_clip_id when the clip row
// is deleted).
type SyncClipRef struct {
	SyncRowID int64
	ItemUID   [16]byte
}

// SyncManager owns all two-way sync groups, sharing ShareManager's libp2p host,
// identity, DHT, mDNS, log buffer, and goroutine drain WaitGroup.
type SyncManager struct {
	parent *ShareManager
	nodeID [32]byte

	mu       sync.RWMutex
	groups   map[int64]*syncGroup    // keyed by syncs.id
	bySyncID map[[16]byte]*syncGroup // keyed by 16-byte sync_id

	cbMu      sync.RWMutex
	callbacks SyncCallbacks

	// test-only override; 0 uses MaxSyncableClipBytes.
	maxClipBytesOverride int64
}

type syncGroup struct {
	id            int64
	localTagID    int64
	symkey        []byte
	syncID        [16]byte
	encKey        []byte
	authKey       []byte
	rendezvousCID cid.Cid
	clock         *HLCClock

	ctx    context.Context
	cancel context.CancelFunc
	wake   chan struct{}

	mu           sync.Mutex
	paused       bool
	removed      bool
	sessions     map[peer.ID]*syncPeerSession
	syncingPeers map[*syncPeerSession]struct{}
	dialing      map[peer.ID]bool
	peerBackoff  map[peer.ID]time.Time
	peerStreak   map[peer.ID]int
}

type syncBlobPull struct {
	reqID       uint64
	contentHash [32]byte
	totalSize   uint64
	chunkCount  uint32
	nextChunk   uint32
	written     uint64
	started     bool
	file        *os.File
	filePath    string
	hasher      hash.Hash
}

func (p *syncBlobPull) cleanup() {
	if p.file != nil {
		_ = p.file.Close()
		p.file = nil
	}
	if p.filePath != "" {
		_ = os.Remove(p.filePath)
		p.filePath = ""
	}
}

type syncOutboundJob struct {
	deltaSince *uint64
	fullScan   bool
	blobReq    *SyncBlobRequestMsg
}

type syncPeerSession struct {
	mgr         *SyncManager
	group       *syncGroup
	remotePeer  peer.ID
	isInitiator bool
	stream      network.Stream
	cipher      *SyncSessionCipher
	ctx         context.Context
	cancel      context.CancelFunc

	sendMu      sync.Mutex
	sendCond    *sync.Cond
	sendCh      chan []byte // plaintext CBOR payloads; writerLoop seals & writes in order
	sendPending int64
	sendClosed  bool

	outboundCh chan syncOutboundJob // async worker for delta & blob responses

	sessMu            sync.Mutex
	syncing           bool
	fullScanQueued    bool
	nextReqID         uint64
	pendingByHash     map[[32]byte][]SyncItemState
	inFlightPulls     map[uint64]*syncBlobPull
	inFlightByHash    map[[32]byte]uint64
	queuedPulls       [][32]byte
	remoteMaxRev      uint64
	remoteBatchDone   bool
	hadBlobMiss       bool
	fullScanRequested bool
	remoteDigest      [32]byte
	hasRemoteDigest   bool
}

// NewSyncManager constructs a SyncManager attached to parent's libp2p host.
func NewSyncManager(parent *ShareManager) (*SyncManager, error) {
	pubRaw, err := PublicKeyBytes(parent.host.Peerstore().PrivKey(parent.host.ID()))
	if err != nil || len(pubRaw) != 32 {
		return nil, fmt.Errorf("sync node pubkey: %w", err)
	}
	var nid [32]byte
	copy(nid[:], pubRaw)

	sm := &SyncManager{
		parent:   parent,
		nodeID:   nid,
		groups:   map[int64]*syncGroup{},
		bySyncID: map[[16]byte]*syncGroup{},
	}
	parent.host.SetStreamHandler(SyncProtocolID, sm.handleIncomingStream)
	return sm, nil
}

// SetCallbacks installs post-commit cache invalidation / cleanup callbacks.
func (sm *SyncManager) SetCallbacks(cb SyncCallbacks) {
	sm.cbMu.Lock()
	defer sm.cbMu.Unlock()
	sm.callbacks = cb
}

func (sm *SyncManager) maxClipBytes() int64 {
	if sm.maxClipBytesOverride > 0 {
		return sm.maxClipBytesOverride
	}
	return MaxSyncableClipBytes
}

func (sm *SyncManager) logInfo(syncID int64, msg string) {
	sm.parent.logs.append(ShareLogEntry{Level: "info", Scope: "sync", SyncID: syncID, Message: msg})
}

func (sm *SyncManager) logWarn(syncID int64, msg string) {
	sm.parent.logs.append(ShareLogEntry{Level: "warn", Scope: "sync", SyncID: syncID, Message: msg})
}

func (sm *SyncManager) emitSyncUpdated(syncRowID int64) {
	if info, ok := sm.getSyncInfoByID(syncRowID); ok {
		ev := info
		ev.InviteString = "" // never broadcast secret invite strings over SSE
		sm.parent.emitEvent("share:sync-updated", ev)
	} else {
		sm.parent.emitEvent("share:sync-updated", map[string]any{"id": syncRowID, "removed": true})
	}
}

func (sm *SyncManager) emitApplySideEffects(syncRowID int64, out syncApplyOutcome) {
	if !out.Changed {
		return
	}
	sm.cbMu.RLock()
	cb := sm.callbacks
	sm.cbMu.RUnlock()

	if len(out.ContentChangedClipIDs) > 0 && cb.OnContentChanged != nil {
		cb.OnContentChanged(out.ContentChangedClipIDs)
	}
	if len(out.DeletedClipIDs) > 0 && cb.OnClipsDeleted != nil {
		cb.OnClipsDeleted(out.DeletedClipIDs)
	}
	if len(out.CreatedClipIDs) > 0 {
		sm.parent.emitEvent("clip:created", map[string]any{"clip_ids": out.CreatedClipIDs, "source": "sync"})
	}
	if len(out.UpdatedClipIDs) > 0 {
		sm.parent.emitEvent("clip:updated", map[string]any{"clip_ids": out.UpdatedClipIDs, "source": "sync"})
	}
	if len(out.DeletedClipIDs) > 0 {
		sm.parent.emitEvent("clip:deleted", map[string]any{"clip_ids": out.DeletedClipIDs, "source": "sync"})
	}
	if out.TagChanged {
		sm.parent.emitEvent("tag:changed", map[string]any{"source": "sync"})
	}
	sm.emitSyncUpdated(syncRowID)
}

// Stop marks all sync groups removed and closes active sessions. Called by
// ShareManager.Stop before closing the host and waiting on loopWG.
func (sm *SyncManager) Stop() {
	sm.mu.Lock()
	groups := make([]*syncGroup, 0, len(sm.groups))
	for _, g := range sm.groups {
		groups = append(groups, g)
	}
	sm.mu.Unlock()

	for _, g := range groups {
		g.mu.Lock()
		g.removed = true
		sessions := make([]*syncPeerSession, 0, len(g.sessions))
		for _, s := range g.sessions {
			sessions = append(sessions, s)
		}
		g.sessions = map[peer.ID]*syncPeerSession{}
		g.syncingPeers = map[*syncPeerSession]struct{}{}
		g.mu.Unlock()
		for _, s := range sessions {
			s.close()
		}
		g.cancel()
	}
}

// ResumeAll loads every persisted sync group from SQLite, runs a self-healing
// subtree reconciliation pass, and starts background discovery/dial loops.
func (sm *SyncManager) ResumeAll() error {
	rows, err := sm.parent.db.Query(`
		SELECT s.id, s.local_tag_id, s.symkey, s.sync_id,
		       s.hlc_wall_ms, s.hlc_counter, s.paused
		  FROM syncs s`)
	if err != nil {
		if isSQLiteNoSuchTable(err) {
			return nil
		}
		return fmt.Errorf("query syncs: %w", err)
	}
	type rowData struct {
		id, tagID int64
		sym, sid  []byte
		wall      uint64
		ctr       uint16
		paused    bool
	}
	var list []rowData
	for rows.Next() {
		var r rowData
		var wall int64
		var ctr, paused int
		if err := rows.Scan(&r.id, &r.tagID, &r.sym, &r.sid, &wall, &ctr, &paused); err != nil {
			rows.Close()
			return err
		}
		if len(r.sym) != 32 || len(r.sid) != 16 {
			log.Printf("sync: skipping malformed sync row %d", r.id)
			continue
		}
		if wall > 0 {
			r.wall = uint64(wall)
		}
		if ctr > 0 {
			r.ctr = uint16(ctr)
		}
		r.paused = paused != 0
		list = append(list, r)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	for _, r := range list {
		g := sm.registerGroup(r.id, r.tagID, r.sym, r.sid, r.wall, r.ctr, r.paused)
		// Self-healing reconcile: enroll any untracked clips/subtags and
		// tombstone any live sync_items whose local_clip_id became NULL.
		if err := sm.reconcileLocalSubtree(g); err != nil {
			log.Printf("sync: startup reconcile group %d: %v", g.id, err)
		}
		if !sm.parent.spawnLoop(func() { sm.runGroupLoop(g) }) {
			log.Printf("sync: manager stopping; group %d gets no loop this run", g.id)
		}
	}
	return nil
}

// StartSweeper starts the periodic 90-day tombstone garbage collector.
func (sm *SyncManager) StartSweeper() {
	sm.parent.spawnLoop(func() {
		if n, err := sweepSyncTombstones(sm.parent.db, time.Now().Unix()); err != nil {
			log.Printf("sync: initial tombstone sweep: %v", err)
		} else if n > 0 {
			sm.logInfo(0, fmt.Sprintf("swept %d expired tombstones", n))
		}
		t := time.NewTicker(SyncTombstoneSweepInterval)
		defer t.Stop()
		for {
			select {
			case <-sm.parent.ctx.Done():
				return
			case <-t.C:
				if _, err := sweepSyncTombstones(sm.parent.db, time.Now().Unix()); err != nil {
					log.Printf("sync: tombstone sweep: %v", err)
				}
			}
		}
	})
}

// NotifyPeerConnected wakes active sync groups that know about pid (e.g. after
// mDNS connects two peers on a LAN or localhost).
func (sm *SyncManager) NotifyPeerConnected(pid peer.ID) {
	if pid == "" || pid == sm.parent.host.ID() {
		return
	}
	sm.mu.RLock()
	groups := make([]*syncGroup, 0, len(sm.groups))
	for _, g := range sm.groups {
		groups = append(groups, g)
	}
	sm.mu.RUnlock()

	pidStr := pid.String()
	for _, g := range groups {
		var exists int
		if err := sm.parent.db.QueryRow(
			`SELECT COUNT(*) FROM sync_peers WHERE sync_row_id = ? AND peer_id = ?`,
			g.id, pidStr,
		).Scan(&exists); err == nil && exists > 0 {
			g.mu.Lock()
			delete(g.peerBackoff, pid)
			g.peerStreak[pid] = 0
			g.mu.Unlock()
			g.kick()
		}
	}
}

func (g *syncGroup) kick() {
	select {
	case g.wake <- struct{}{}:
	default:
	}
}

func (sm *SyncManager) registerGroup(id, tagID int64, symkey, syncIDBytes []byte, hlcWall uint64, hlcCtr uint16, paused bool) *syncGroup {
	var sid [16]byte
	copy(sid[:], syncIDBytes)
	gctx, gcancel := context.WithCancel(sm.parent.ctx)
	g := &syncGroup{
		id:            id,
		localTagID:    tagID,
		symkey:        append([]byte(nil), symkey...),
		syncID:        sid,
		encKey:        DeriveSyncEncKey(symkey),
		authKey:       DeriveSyncAuthKey(symkey),
		rendezvousCID: DeriveSyncRendezvousCID(symkey),
		clock:         NewHLCClock(sm.nodeID, hlcWall, hlcCtr),
		ctx:           gctx,
		cancel:        gcancel,
		wake:          make(chan struct{}, 1),
		paused:        paused,
		sessions:      map[peer.ID]*syncPeerSession{},
		syncingPeers:  map[*syncPeerSession]struct{}{},
		dialing:       map[peer.ID]bool{},
		peerBackoff:   map[peer.ID]time.Time{},
		peerStreak:    map[peer.ID]int{},
	}
	sm.mu.Lock()
	sm.groups[id] = g
	sm.bySyncID[sid] = g
	sm.mu.Unlock()
	return g
}

// reconcileLocalSubtree enrolls untracked local clips/subtags under g's root
// tag and tombstones any live sync_items whose local_clip_id was set to NULL.
func (sm *SyncManager) reconcileLocalSubtree(g *syncGroup) error {
	tx, err := beginWriteTx(sm.parent.db, "sync_items")
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var rootName string
	if err := tx.QueryRow(`SELECT name FROM tags WHERE id = ?`, g.localTagID).Scan(&rootName); err != nil {
		return err
	}

	// 1. Tombstone any live sync_items whose local_clip_id became NULL (e.g. crash
	// between clip deletion and hook).
	rows, err := tx.Query(
		`SELECT item_uid, state_cbor FROM sync_items WHERE sync_row_id = ? AND deleted = 0 AND local_clip_id IS NULL`,
		g.id,
	)
	if err != nil {
		return err
	}
	type orphanItem struct {
		uid [16]byte
		raw []byte
	}
	var orphans []orphanItem
	for rows.Next() {
		var uidB, raw []byte
		if err := rows.Scan(&uidB, &raw); err != nil {
			rows.Close()
			return err
		}
		var o orphanItem
		copy(o.uid[:], uidB)
		o.raw = raw
		orphans = append(orphans, o)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	rev, err := readSyncRevTx(tx, g.id)
	if err != nil {
		return err
	}
	nowUnix := time.Now().Unix()
	changed := false
	for _, o := range orphans {
		var st SyncItemState
		if err := UnmarshalSyncMessage(o.raw, &st); err != nil {
			continue
		}
		st.Normalize()
		hlc := g.clock.Now()
		st.DeleteHLC = HLCMax(st.DeleteHLC, hlc)
		st.DeleteVC = VCMax(st.DeleteVC, st.ContentVC)
		st.Normalize()
		rev++
		if err := upsertSyncItemTx(tx, g.id, nil, rev, st, nowUnix); err != nil {
			return err
		}
		changed = true
	}
	if changed {
		if err := writeSyncRevAndHLCTx(tx, g.id, rev, g.clock); err != nil {
			return err
		}
	}

	// 2. Enroll any untracked local clips and subtags in the subtree.
	_, _, err = enrollLocalSubtreeTx(tx, g.id, rootName, g.clock, sm.nodeID, sm.maxClipBytes(), func(w string) {
		sm.logWarn(g.id, w)
	})
	if err != nil {
		return err
	}
	return tx.Commit()
}

// --- Public Lifecycle API ---

// StartSync enables two-way sync on tagID (and its subtags), enrolling all
// existing clips in the subtree and returning the SyncInfo + invite string.
func (sm *SyncManager) StartSync(tagID int64) (SyncInfo, error) {
	var info SyncInfo
	tx, err := beginWriteTx(sm.parent.db, "syncs")
	if err != nil {
		return info, err
	}
	defer tx.Rollback()

	var tagName string
	if err := tx.QueryRow(`SELECT name FROM tags WHERE id = ?`, tagID).Scan(&tagName); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return info, fmt.Errorf("tag %d not found", tagID)
		}
		return info, err
	}
	if err := checkSyncTagOverlap(tx, tagName, 0); err != nil {
		return info, err
	}

	symkey := make([]byte, 32)
	if _, err := rand.Read(symkey); err != nil {
		return info, fmt.Errorf("rand: %w", err)
	}
	syncID := DeriveSyncID(symkey)
	now := time.Now().Unix()

	res, err := tx.Exec(
		`INSERT INTO syncs (local_tag_id, symkey, sync_id, created_at) VALUES (?, ?, ?, ?)`,
		tagID, symkey, syncID, now,
	)
	if err != nil {
		return info, fmt.Errorf("insert sync: %w", err)
	}
	id, _ := res.LastInsertId()

	clk := NewHLCClock(sm.nodeID, 0, 0)
	_, _, err = enrollLocalSubtreeTx(tx, id, tagName, clk, sm.nodeID, sm.maxClipBytes(), func(w string) {
		sm.logWarn(id, w)
	})
	if err != nil {
		return info, fmt.Errorf("enroll subtree: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return info, err
	}

	wall, ctr := clk.State()
	g := sm.registerGroup(id, tagID, symkey, syncID, wall, ctr, false)
	sm.parent.EnsureNetworkStarted()
	if !sm.parent.spawnLoop(func() { sm.runGroupLoop(g) }) {
		log.Printf("sync: manager stopping; new group %d gets no loop", g.id)
	}
	sm.logInfo(id, fmt.Sprintf("started two-way sync on tag %q", tagName))
	sm.emitSyncUpdated(id)

	info, _ = sm.getSyncInfoByID(id)
	return info, nil
}

func (sm *SyncManager) decodeInviteAndCheck(inviteString string) (seedPeers []peer.ID, symkey []byte, syncID []byte, err error) {
	rawPeers, symkey, err := DecodeSyncInvite(inviteString)
	if err != nil {
		return nil, nil, nil, err
	}
	syncID = DeriveSyncID(symkey)
	var sid [16]byte
	copy(sid[:], syncID)

	// Reject joining a sync group we already belong to.
	sm.mu.RLock()
	existing := sm.bySyncID[sid]
	sm.mu.RUnlock()
	if existing != nil {
		var tname string
		_ = sm.parent.db.QueryRow(`SELECT name FROM tags WHERE id = ?`, existing.localTagID).Scan(&tname)
		return nil, nil, nil, fmt.Errorf("already syncing this group under tag %q", tname)
	}

	selfID := sm.parent.host.ID()
	for _, raw := range rawPeers {
		pub, err := libp2pcrypto.UnmarshalEd25519PublicKey(raw)
		if err != nil {
			return nil, nil, nil, fmt.Errorf("invalid seed peer key: %w", err)
		}
		pid, err := peer.IDFromPublicKey(pub)
		if err != nil {
			return nil, nil, nil, fmt.Errorf("derive seed peer id: %w", err)
		}
		if pid != selfID {
			seedPeers = append(seedPeers, pid)
		}
	}
	if len(seedPeers) == 0 {
		return nil, nil, nil, errors.New("this is your own sync invite — you can't join yourself")
	}
	return seedPeers, symkey, syncID, nil
}

// TestSyncConnection probes reachability of at least one seed peer in the invite
// string without persisting anything (5s timeout).
func (sm *SyncManager) TestSyncConnection(inviteString string) error {
	seedPeers, _, _, err := sm.decodeInviteAndCheck(inviteString)
	if err != nil {
		return err
	}
	sm.parent.EnsureNetworkStarted()
	dctx, cancel := context.WithTimeout(sm.parent.ctx, 5*time.Second)
	defer cancel()
	var lastErr error
	for _, pid := range seedPeers {
		if err := sm.parent.dialByPeerID(dctx, pid); err == nil {
			return nil
		} else {
			lastErr = err
		}
	}
	return fmt.Errorf("initial dial: %w", lastErr)
}

// JoinSync validates the invite string, dials a seed peer, commits the sync
// group under localTagName (creating the tag if needed and merging any existing
// clips), and starts syncing immediately.
func (sm *SyncManager) JoinSync(inviteString, localTagName string) (SyncInfo, error) {
	seedPeers, symkey, syncID, err := sm.decodeInviteAndCheck(inviteString)
	if err != nil {
		return SyncInfo{}, err
	}
	sm.parent.EnsureNetworkStarted()
	dctx, cancel := context.WithTimeout(sm.parent.ctx, 10*time.Second)
	defer cancel()
	var dialed bool
	var lastErr error
	for _, pid := range seedPeers {
		if err := sm.parent.dialByPeerID(dctx, pid); err == nil {
			dialed = true
			break
		} else {
			lastErr = err
		}
	}
	if !dialed {
		return SyncInfo{}, fmt.Errorf("initial dial: %w", lastErr)
	}
	return sm.joinSyncCommit(seedPeers, symkey, syncID, localTagName)
}

// JoinSyncWithoutDial commits a sync group even when seed peers are currently
// offline; background discovery & reconnect will sync when any peer comes online.
func (sm *SyncManager) JoinSyncWithoutDial(inviteString, localTagName string) (SyncInfo, error) {
	seedPeers, symkey, syncID, err := sm.decodeInviteAndCheck(inviteString)
	if err != nil {
		return SyncInfo{}, err
	}
	sm.parent.EnsureNetworkStarted()
	return sm.joinSyncCommit(seedPeers, symkey, syncID, localTagName)
}

func (sm *SyncManager) joinSyncCommit(seedPeers []peer.ID, symkey, syncID []byte, localTagName string) (SyncInfo, error) {
	var info SyncInfo
	localTagName, err := validateTagName(localTagName)
	if err != nil {
		return info, err
	}

	tx, err := beginWriteTx(sm.parent.db, "syncs")
	if err != nil {
		return info, err
	}
	defer tx.Rollback()

	if err := checkSyncTagOverlap(tx, localTagName, 0); err != nil {
		return info, err
	}
	localTagID, tagCreated, err := ensureTagHierarchyTx(tx, localTagName, "")
	if err != nil {
		return info, err
	}

	now := time.Now().Unix()
	res, err := tx.Exec(
		`INSERT INTO syncs (local_tag_id, symkey, sync_id, created_at) VALUES (?, ?, ?, ?)`,
		localTagID, symkey, syncID, now,
	)
	if err != nil {
		return info, fmt.Errorf("insert sync: %w", err)
	}
	id, _ := res.LastInsertId()

	for _, pid := range seedPeers {
		if _, err := tx.Exec(
			`INSERT OR IGNORE INTO sync_peers (sync_row_id, peer_id, last_remote_rev, added_at) VALUES (?, ?, 0, ?)`,
			id, pid.String(), now,
		); err != nil {
			return info, err
		}
	}

	clk := NewHLCClock(sm.nodeID, 0, 0)
	_, _, err = enrollLocalSubtreeTx(tx, id, localTagName, clk, sm.nodeID, sm.maxClipBytes(), func(w string) {
		sm.logWarn(id, w)
	})
	if err != nil {
		return info, fmt.Errorf("enroll local subtree: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return info, err
	}

	wall, ctr := clk.State()
	g := sm.registerGroup(id, localTagID, symkey, syncID, wall, ctr, false)
	if !sm.parent.spawnLoop(func() { sm.runGroupLoop(g) }) {
		log.Printf("sync: manager stopping; joined group %d gets no loop", g.id)
	}
	sm.logInfo(id, fmt.Sprintf("joined two-way sync into local tag %q", localTagName))
	if tagCreated {
		sm.parent.emitEvent("tag:changed", map[string]any{"source": "sync"})
	}
	sm.emitSyncUpdated(id)

	info, _ = sm.getSyncInfoByID(id)
	return info, nil
}

// StopSync leaves the sync group, closes all streams, and removes the syncs row
// (cascading sync_items/sync_subtags/sync_peers). Local clips and tags are NOT deleted.
func (sm *SyncManager) StopSync(syncRowID int64) error {
	sm.mu.Lock()
	g, ok := sm.groups[syncRowID]
	if ok {
		delete(sm.groups, syncRowID)
		delete(sm.bySyncID, g.syncID)
	}
	sm.mu.Unlock()

	if ok {
		g.mu.Lock()
		g.removed = true
		sessions := make([]*syncPeerSession, 0, len(g.sessions))
		for _, s := range g.sessions {
			sessions = append(sessions, s)
		}
		g.sessions = map[peer.ID]*syncPeerSession{}
		g.syncingPeers = map[*syncPeerSession]struct{}{}
		g.mu.Unlock()
		for _, s := range sessions {
			s.close()
		}
		g.cancel()
	}

	res, err := sm.parent.db.Exec(`DELETE FROM syncs WHERE id = ?`, syncRowID)
	if err != nil {
		return fmt.Errorf("delete sync %d: %w", syncRowID, err)
	}
	if n, _ := res.RowsAffected(); n == 0 && !ok {
		return fmt.Errorf("no sync group %d", syncRowID)
	}
	sm.logInfo(syncRowID, "stopped two-way sync (local clips preserved)")
	sm.emitSyncUpdated(syncRowID)
	return nil
}

// PauseSync closes active peer sessions and halts networking for syncRowID
// while continuing to record local edits into sync_items.
func (sm *SyncManager) PauseSync(syncRowID int64) error {
	sm.mu.RLock()
	g, ok := sm.groups[syncRowID]
	sm.mu.RUnlock()
	if !ok {
		return fmt.Errorf("no sync group %d", syncRowID)
	}
	if _, err := sm.parent.db.Exec(`UPDATE syncs SET paused = 1 WHERE id = ?`, syncRowID); err != nil {
		return err
	}
	g.mu.Lock()
	g.paused = true
	sessions := make([]*syncPeerSession, 0, len(g.sessions))
	for _, s := range g.sessions {
		sessions = append(sessions, s)
	}
	g.sessions = map[peer.ID]*syncPeerSession{}
	g.mu.Unlock()
	for _, s := range sessions {
		s.close()
	}
	sm.logInfo(syncRowID, "paused two-way sync")
	sm.emitSyncUpdated(syncRowID)
	return nil
}

// ResumeSync clears paused and immediately triggers discovery & peer dialing.
func (sm *SyncManager) ResumeSync(syncRowID int64) error {
	sm.mu.RLock()
	g, ok := sm.groups[syncRowID]
	sm.mu.RUnlock()
	if !ok {
		return fmt.Errorf("no sync group %d", syncRowID)
	}
	if _, err := sm.parent.db.Exec(`UPDATE syncs SET paused = 0 WHERE id = ?`, syncRowID); err != nil {
		return err
	}
	g.mu.Lock()
	g.paused = false
	g.peerBackoff = map[peer.ID]time.Time{}
	g.peerStreak = map[peer.ID]int{}
	g.mu.Unlock()
	sm.parent.EnsureNetworkStarted()
	g.kick()
	sm.logInfo(syncRowID, "resumed two-way sync")
	sm.emitSyncUpdated(syncRowID)
	return nil
}

// ReconnectSync resets peer backoffs, triggers immediate rediscovery/redial,
// and forces a digest check on already-connected peers.
func (sm *SyncManager) ReconnectSync(syncRowID int64) error {
	sm.mu.RLock()
	g, ok := sm.groups[syncRowID]
	sm.mu.RUnlock()
	if !ok {
		return fmt.Errorf("no sync group %d", syncRowID)
	}
	g.mu.Lock()
	if g.paused {
		g.mu.Unlock()
		return nil
	}
	g.peerBackoff = map[peer.ID]time.Time{}
	g.peerStreak = map[peer.ID]int{}
	sessions := make([]*syncPeerSession, 0, len(g.sessions))
	for _, s := range g.sessions {
		sessions = append(sessions, s)
	}
	g.mu.Unlock()

	for _, s := range sessions {
		_ = s.sendMsg(SyncRequestFullScanMsg{Kind: SyncKindRequestFullScan})
	}
	sm.parent.EnsureNetworkStarted()
	g.kick()
	sm.logInfo(syncRowID, "manual sync refresh requested")
	return nil
}

// GetSyncStatus returns DTOs for all sync groups.
func (sm *SyncManager) GetSyncStatus() []SyncInfo {
	sm.mu.RLock()
	ids := make([]int64, 0, len(sm.groups))
	for id := range sm.groups {
		ids = append(ids, id)
	}
	sm.mu.RUnlock()
	slices.Sort(ids)

	out := make([]SyncInfo, 0, len(ids))
	for _, id := range ids {
		if info, ok := sm.getSyncInfoByID(id); ok {
			out = append(out, info)
		}
	}
	return out
}

func (sm *SyncManager) getSyncInfoByID(syncRowID int64) (SyncInfo, bool) {
	sm.mu.RLock()
	g, ok := sm.groups[syncRowID]
	sm.mu.RUnlock()
	if !ok {
		return SyncInfo{}, false
	}
	row, err := loadSyncGroupRow(sm.parent.db, syncRowID)
	if err != nil {
		return SyncInfo{}, false
	}

	var clipCount int64
	_ = sm.parent.db.QueryRow(
		`SELECT COUNT(*) FROM sync_items WHERE sync_row_id = ? AND deleted = 0`,
		syncRowID,
	).Scan(&clipCount)
	var knownPeers int
	_ = sm.parent.db.QueryRow(
		`SELECT COUNT(*) FROM sync_peers WHERE sync_row_id = ?`,
		syncRowID,
	).Scan(&knownPeers)

	g.mu.Lock()
	paused := g.paused
	online := len(g.sessions)
	syncing := len(g.syncingPeers) > 0
	g.mu.Unlock()

	status := "waiting"
	switch {
	case paused:
		status = "paused"
	case syncing:
		status = "syncing"
	case online > 0:
		status = "synced"
	}

	invite, _ := EncodeSyncInvite([][]byte{sm.nodeID[:]}, g.symkey, row.LocalTagName)
	return SyncInfo{
		ID:           row.ID,
		LocalTagID:   row.LocalTagID,
		LocalTagName: row.LocalTagName,
		InviteString: invite,
		Status:       status,
		Paused:       paused,
		OnlinePeers:  online,
		KnownPeers:   knownPeers,
		ClipCount:    clipCount,
		LastSyncedAt: row.LastSyncedAt,
		CreatedAt:    row.CreatedAt,
	}, true
}

// GetSyncLogs returns newest-first log entries for syncRowID (or all sync logs if <= 0).
func (sm *SyncManager) GetSyncLogs(syncRowID int64) []ShareLogEntry {
	return sm.parent.logs.snapshotSync(syncRowID)
}

// --- Background Group Discovery & Dial Loop ---

func (sm *SyncManager) runGroupLoop(g *syncGroup) {
	wanEnabled := os.Getenv("MAHPASTES_SHARE_DISABLE_WAN_BOOTSTRAP") != "1"
	var lastProvide, lastDiscover time.Time

	tick := time.NewTicker(1 * time.Second)
	defer tick.Stop()

	for {
		g.mu.Lock()
		paused := g.paused
		removed := g.removed
		g.mu.Unlock()
		if removed {
			return
		}

		if !paused {
			now := time.Now()
			if wanEnabled && sm.parent.dht != nil {
				if now.Sub(lastProvide) >= SyncDHTProvideInterval {
					lastProvide = now
					sm.spawnDHTProvide(g)
				}
				if now.Sub(lastDiscover) >= SyncDHTDiscoverInterval {
					lastDiscover = now
					sm.spawnDHTDiscover(g)
				}
			}
			sm.dialKnownPeers(g, now)
		}

		select {
		case <-g.ctx.Done():
			return
		case <-g.wake:
			// Immediate dial pass (and allow fresh DHT discover on manual refresh).
			if wanEnabled && sm.parent.dht != nil {
				lastDiscover = time.Time{}
			}
		case <-tick.C:
		}
	}
}

func (sm *SyncManager) spawnDHTProvide(g *syncGroup) {
	sm.parent.spawnLoop(func() {
		pctx, cancel := context.WithTimeout(g.ctx, 30*time.Second)
		defer cancel()
		if err := sm.parent.dht.Provide(pctx, g.rendezvousCID, true); err != nil && g.ctx.Err() == nil {
			// Non-fatal: DHT routing table may still be populating.
			return
		}
	})
}

func (sm *SyncManager) spawnDHTDiscover(g *syncGroup) {
	sm.parent.spawnLoop(func() {
		dctx, cancel := context.WithTimeout(g.ctx, 20*time.Second)
		defer cancel()
		ch := sm.parent.dht.FindProvidersAsync(dctx, g.rendezvousCID, 16)
		selfID := sm.parent.host.ID()
		for pi := range ch {
			if pi.ID == "" || pi.ID == selfID {
				continue
			}
			if len(pi.Addrs) > 0 {
				sm.parent.host.Peerstore().AddAddrs(pi.ID, pi.Addrs, time.Hour)
			}
			// Dial candidate directly; only persisted into sync_peers after
			// passing mutual HMAC authentication!
			sm.trySpawnOutboundDial(g, pi.ID)
		}
	})
}

func (sm *SyncManager) dialKnownPeers(g *syncGroup, now time.Time) {
	peers, _, err := listSyncPeers(sm.parent.db, g.id)
	if err != nil {
		return
	}
	selfID := sm.parent.host.ID()
	for _, pidStr := range peers {
		pid, err := peer.Decode(pidStr)
		if err != nil || pid == selfID {
			continue
		}
		g.mu.Lock()
		if g.paused || g.removed || len(g.sessions)+len(g.dialing) >= MaxActivePeersPerSync {
			g.mu.Unlock()
			return
		}
		_, connected := g.sessions[pid]
		inFlight := g.dialing[pid]
		nextTry := g.peerBackoff[pid]
		g.mu.Unlock()

		if connected || inFlight || now.Before(nextTry) {
			continue
		}
		sm.trySpawnOutboundDial(g, pid)
	}
}

func (sm *SyncManager) trySpawnOutboundDial(g *syncGroup, pid peer.ID) {
	if pid == "" || pid == sm.parent.host.ID() {
		return
	}
	g.mu.Lock()
	if g.paused || g.removed || g.dialing[pid] || g.sessions[pid] != nil || len(g.sessions)+len(g.dialing) >= MaxActivePeersPerSync {
		g.mu.Unlock()
		return
	}
	g.dialing[pid] = true
	g.mu.Unlock()

	if !sm.parent.spawnLoop(func() {
		defer func() {
			g.mu.Lock()
			delete(g.dialing, pid)
			g.mu.Unlock()
		}()
		err := sm.runOutboundSession(g, pid)
		if err != nil && g.ctx.Err() == nil {
			ft := sm.parent.followTiming()
			g.mu.Lock()
			streak := g.peerStreak[pid] + 1
			g.peerStreak[pid] = streak
			wait := ft.floor
			for i := 1; i < streak && wait < ft.cap; i++ {
				wait *= 2
			}
			if wait > ft.cap {
				wait = ft.cap
			}
			g.peerBackoff[pid] = time.Now().Add(wait)
			g.mu.Unlock()
		}
	}) {
		g.mu.Lock()
		delete(g.dialing, pid)
		g.mu.Unlock()
	}
}

// --- Handshake & Session Wiring ---

func (sm *SyncManager) runOutboundSession(g *syncGroup, remotePeer peer.ID) error {
	dctx, dcancel := context.WithTimeout(g.ctx, 10*time.Second)
	defer dcancel()
	if err := sm.parent.dialByPeerID(dctx, remotePeer); err != nil {
		return err
	}
	s, err := sm.parent.host.NewStream(dctx, remotePeer, SyncProtocolID)
	if err != nil {
		return err
	}

	_ = s.SetDeadline(time.Now().Add(SyncHandshakeTimeout))
	selfPeer := sm.parent.host.ID()
	initWire, nonceA, err := BuildSyncInitHandshake(g.authKey, g.syncID[:], selfPeer, remotePeer)
	if err != nil {
		_ = s.Reset()
		return err
	}
	if _, err := s.Write(initWire); err != nil {
		_ = s.Reset()
		return err
	}
	respBuf := make([]byte, SyncRespHandshakeLen)
	if _, err := io.ReadFull(s, respBuf); err != nil {
		_ = s.Reset()
		return err
	}
	parsedResp, err := ParseSyncRespHandshake(respBuf)
	if err != nil {
		_ = s.Reset()
		return err
	}
	if err := VerifySyncRespHandshake(g.authKey, g.syncID[:], remotePeer, selfPeer, nonceA, parsedResp); err != nil {
		_ = s.Reset()
		return err
	}
	_ = s.SetDeadline(time.Time{})

	keyI2R, keyR2I := DeriveSyncSessionKeys(g.encKey, nonceA, parsedResp.NonceB)
	ciph, err := NewSyncSessionCipher(g.syncID[:], keyI2R, keyR2I, SyncDirInitToResp, SyncDirRespToInit)
	if err != nil {
		_ = s.Reset()
		return err
	}

	g.mu.Lock()
	g.peerStreak[remotePeer] = 0
	delete(g.peerBackoff, remotePeer)
	g.mu.Unlock()

	return sm.runAuthenticatedSession(g, remotePeer, true, s, ciph)
}

func (sm *SyncManager) handleIncomingStream(s network.Stream) {
	if !sm.parent.admitLoop() {
		_ = s.Reset()
		return
	}
	defer sm.parent.loopWG.Done()

	_ = s.SetDeadline(time.Now().Add(SyncHandshakeTimeout))
	initBuf := make([]byte, SyncInitHandshakeLen)
	if _, err := io.ReadFull(s, initBuf); err != nil {
		_ = s.Reset()
		return
	}
	hs, err := ParseSyncInitHandshake(initBuf)
	if err != nil {
		_ = s.Reset()
		return
	}
	var sid [16]byte
	copy(sid[:], hs.SyncID)

	sm.mu.RLock()
	g := sm.bySyncID[sid]
	sm.mu.RUnlock()
	if g == nil {
		_ = s.Reset()
		return
	}
	g.mu.Lock()
	inactive := g.removed || g.paused
	g.mu.Unlock()
	if inactive {
		_ = s.Reset()
		return
	}

	remotePeer := s.Conn().RemotePeer()
	selfPeer := sm.parent.host.ID()
	if err := VerifySyncInitHandshake(g.authKey, hs, remotePeer, selfPeer); err != nil {
		_ = s.Reset()
		return
	}

	respWire, nonceB, err := BuildSyncRespHandshake(g.authKey, g.syncID[:], selfPeer, remotePeer, hs.NonceA)
	if err != nil {
		_ = s.Reset()
		return
	}
	if _, err := s.Write(respWire); err != nil {
		_ = s.Reset()
		return
	}
	_ = s.SetDeadline(time.Time{})

	keyI2R, keyR2I := DeriveSyncSessionKeys(g.encKey, hs.NonceA, nonceB)
	ciph, err := NewSyncSessionCipher(g.syncID[:], keyR2I, keyI2R, SyncDirRespToInit, SyncDirInitToResp)
	if err != nil {
		_ = s.Reset()
		return
	}

	_ = sm.runAuthenticatedSession(g, remotePeer, false, s, ciph)
}

func (sm *SyncManager) registerSession(g *syncGroup, sess *syncPeerSession) bool {
	selfPeer := sm.parent.host.ID()
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.removed || g.paused {
		return false
	}
	if existing, ok := g.sessions[sess.remotePeer]; ok {
		if existing.isInitiator != sess.isInitiator {
			// Simultaneous dial: lexicographically smaller initiator peer.ID wins.
			winnerIsInitiator := string(selfPeer) < string(sess.remotePeer)
			if sess.isInitiator != winnerIsInitiator {
				return false
			}
		}
		// Replace existing (either won simultaneous-dial tiebreak or newer reconnect).
		existing.close()
	} else if len(g.sessions) >= MaxStreamsPerSync {
		return false
	}
	g.sessions[sess.remotePeer] = sess
	return true
}

func (sm *SyncManager) unregisterSession(g *syncGroup, sess *syncPeerSession) {
	sess.setSyncing(false)
	g.mu.Lock()
	if g.sessions[sess.remotePeer] == sess {
		delete(g.sessions, sess.remotePeer)
	}
	g.mu.Unlock()
}

func (sm *SyncManager) runAuthenticatedSession(
	g *syncGroup,
	remotePeer peer.ID,
	isInitiator bool,
	s network.Stream,
	ciph *SyncSessionCipher,
) error {
	sctx, scancel := context.WithCancel(g.ctx)
	sess := &syncPeerSession{
		mgr:            sm,
		group:          g,
		remotePeer:     remotePeer,
		isInitiator:    isInitiator,
		stream:         s,
		cipher:         ciph,
		ctx:            sctx,
		cancel:         scancel,
		sendCh:         make(chan []byte, SyncSendQueueFramesCap),
		outboundCh:     make(chan syncOutboundJob, 32),
		pendingByHash:  map[[32]byte][]SyncItemState{},
		inFlightPulls:  map[uint64]*syncBlobPull{},
		inFlightByHash: map[[32]byte]uint64{},
	}
	sess.sendCond = sync.NewCond(&sess.sendMu)

	if !sm.registerSession(g, sess) {
		_ = s.Close()
		scancel()
		return nil
	}
	defer func() {
		sess.close()
		sess.cleanupAllPulls()
		sm.unregisterSession(g, sess)
		sm.emitSyncUpdated(g.id)
	}()

	now := time.Now().Unix()
	_ = upsertSyncPeer(sm.parent.db, g.id, remotePeer.String(), &now, now)
	sm.logInfo(g.id, fmt.Sprintf("connected to sync peer %s", remotePeer.String()))
	sm.emitSyncUpdated(g.id)

	// Start single writer goroutine (owns SealFrame + stream.Write) and
	// outbound worker (handles delta streaming and blob serving with
	// backpressure off the read goroutine).
	writerDone := make(chan struct{})
	go func() {
		defer close(writerDone)
		sess.writerLoop()
	}()
	workerDone := make(chan struct{})
	go func() {
		defer close(workerDone)
		sess.outboundWorkerLoop()
	}()
	defer func() {
		sess.close()
		<-workerDone
		<-writerDone
	}()

	// Keepalive ticker.
	go func() {
		t := time.NewTicker(SyncKeepaliveInterval)
		defer t.Stop()
		for {
			select {
			case <-sess.ctx.Done():
				return
			case <-t.C:
				_ = sess.sendMsg(SyncPingMsg{Kind: SyncKindPing, TS: time.Now().Unix()})
			}
		}
	}()

	// Send opening hello.
	if err := sess.sendHello(); err != nil {
		return err
	}

	// Read loop.
	for {
		_ = s.SetReadDeadline(time.Now().Add(SyncIdleTimeout))
		pt, err := ciph.ReadAndOpenFrame(s)
		if err != nil {
			if sess.ctx.Err() != nil {
				return nil
			}
			return err
		}
		if err := sess.handleFrame(pt); err != nil {
			sm.logWarn(g.id, fmt.Sprintf("peer %s session error: %v", remotePeer.String(), err))
			return err
		}
	}
}

// --- Session Framing & Message Handlers ---

func (sess *syncPeerSession) setSyncing(v bool) {
	sess.sessMu.Lock()
	changed := sess.syncing != v
	sess.syncing = v
	sess.sessMu.Unlock()
	if !changed {
		return
	}
	sess.group.mu.Lock()
	if v {
		sess.group.syncingPeers[sess] = struct{}{}
	} else {
		delete(sess.group.syncingPeers, sess)
	}
	sess.group.mu.Unlock()
	sess.mgr.emitSyncUpdated(sess.group.id)
}

func (sess *syncPeerSession) sendMsg(msg any) error {
	b, err := MarshalSyncMessage(msg)
	if err != nil {
		return err
	}
	sess.sendMu.Lock()
	if sess.sendClosed {
		sess.sendMu.Unlock()
		return io.ErrClosedPipe
	}
	if sess.sendPending+int64(len(b)) > SyncSendQueueBytesCap {
		sess.closeLocked()
		sess.sendMu.Unlock()
		return errors.New("sync send queue byte cap exceeded")
	}
	select {
	case sess.sendCh <- b:
		sess.sendPending += int64(len(b))
		sess.sendMu.Unlock()
		return nil
	default:
		sess.closeLocked()
		sess.sendMu.Unlock()
		return errors.New("sync send queue full")
	}
}

// sendMsgBlocking applies smooth backpressure for bulk delta/blob streaming
// (e.g. 100 MiB clips or large libraries) instead of shedding the session.
// Reserves headroom (4 MiB and 32 frames) below the hard sendMsg cap so
// control frames (ping/pong/checkpoint/blob_request) and live pushes never
// tear down a healthy bulk transfer.
func (sess *syncPeerSession) sendMsgBlocking(msg any) error {
	b, err := MarshalSyncMessage(msg)
	if err != nil {
		return err
	}
	const bulkByteReserve = 4 * (1 << 20)
	const bulkSlotReserve = 32
	softBytes := int64(SyncSendQueueBytesCap) - bulkByteReserve
	softSlots := cap(sess.sendCh) - bulkSlotReserve

	sess.sendMu.Lock()
	for !sess.sendClosed && ((sess.sendPending > 0 && sess.sendPending+int64(len(b)) > softBytes) || len(sess.sendCh) >= softSlots) {
		sess.sendCond.Wait()
	}
	if sess.sendClosed {
		sess.sendMu.Unlock()
		return io.ErrClosedPipe
	}
	sess.sendCh <- b
	sess.sendPending += int64(len(b))
	sess.sendMu.Unlock()
	return nil
}

func (sess *syncPeerSession) close() {
	sess.sendMu.Lock()
	sess.closeLocked()
	sess.sendMu.Unlock()
}

func (sess *syncPeerSession) closeLocked() {
	if sess.sendClosed {
		return
	}
	sess.sendClosed = true
	close(sess.sendCh)
	if sess.sendCond != nil {
		sess.sendCond.Broadcast()
	}
	sess.cancel()
	if sess.stream != nil {
		_ = sess.stream.Reset()
	}
}

func (sess *syncPeerSession) writerLoop() {
	for pt := range sess.sendCh {
		sess.sendMu.Lock()
		sess.sendPending -= int64(len(pt))
		if sess.sendCond != nil {
			sess.sendCond.Broadcast()
		}
		sess.sendMu.Unlock()

		frame, err := sess.cipher.SealFrame(pt)
		if err != nil {
			sess.close()
			return
		}
		_ = sess.stream.SetWriteDeadline(time.Now().Add(30 * time.Second))
		if _, err := sess.stream.Write(frame); err != nil {
			sess.close()
			return
		}
	}
}

// enqueueOutbound hands a delta or blob-serve job to outboundWorkerLoop
// WITHOUT blocking the session read loop. Coalesces duplicate full-scan
// requests and rejects peers that flood beyond the bounded queue.
func (sess *syncPeerSession) enqueueOutbound(job syncOutboundJob) error {
	if job.deltaSince != nil && job.fullScan {
		sess.sessMu.Lock()
		if sess.fullScanQueued {
			sess.sessMu.Unlock()
			return nil
		}
		sess.fullScanQueued = true
		sess.sessMu.Unlock()
	}
	select {
	case sess.outboundCh <- job:
		return nil
	case <-sess.ctx.Done():
		return io.ErrClosedPipe
	default:
		if job.deltaSince != nil && job.fullScan {
			sess.sessMu.Lock()
			sess.fullScanQueued = false
			sess.sessMu.Unlock()
		}
		return errors.New("sync outbound job queue full")
	}
}

func (sess *syncPeerSession) outboundWorkerLoop() {
	for {
		select {
		case <-sess.ctx.Done():
			return
		case job := <-sess.outboundCh:
			if job.deltaSince != nil {
				if job.fullScan {
					sess.sessMu.Lock()
					sess.fullScanQueued = false
					sess.sessMu.Unlock()
				}
				if err := sess.sendDeltaSince(*job.deltaSince, job.fullScan); err != nil && sess.ctx.Err() == nil {
					sess.mgr.logWarn(sess.group.id, fmt.Sprintf("peer %s delta send error: %v", sess.remotePeer.String(), err))
					sess.close()
					return
				}
			}
			if job.blobReq != nil {
				if err := sess.serveBlobRequest(*job.blobReq); err != nil && sess.ctx.Err() == nil {
					sess.mgr.logWarn(sess.group.id, fmt.Sprintf("peer %s blob serve error: %v", sess.remotePeer.String(), err))
					sess.close()
					return
				}
			}
		}
	}
}

func (sess *syncPeerSession) cleanupAllPulls() {
	sess.sessMu.Lock()
	defer sess.sessMu.Unlock()
	for _, p := range sess.inFlightPulls {
		p.cleanup()
	}
	sess.inFlightPulls = map[uint64]*syncBlobPull{}
	sess.inFlightByHash = map[[32]byte]uint64{}
	sess.pendingByHash = map[[32]byte][]SyncItemState{}
	sess.queuedPulls = nil
}

func (sess *syncPeerSession) sendHello() error {
	row, err := loadSyncGroupRow(sess.mgr.parent.db, sess.group.id)
	if err != nil {
		return err
	}
	digest, err := computeSyncDigestDB(sess.mgr.parent.db, sess.group.id)
	if err != nil {
		return err
	}
	peers, cursors, err := listSyncPeers(sess.mgr.parent.db, sess.group.id)
	if err != nil {
		return err
	}
	knownRev := cursors[sess.remotePeer.String()]

	selfStr := sess.mgr.parent.host.ID().String()
	remoteStr := sess.remotePeer.String()
	pex := make([]string, 0, min(len(peers), SyncPEXCap))
	for _, p := range peers {
		if p == selfStr || p == remoteStr {
			continue
		}
		pex = append(pex, p)
		if len(pex) >= SyncPEXCap {
			break
		}
	}

	return sess.sendMsg(SyncHelloMsg{
		Kind:         SyncKindHello,
		MyRev:        row.LocalRev,
		KnownPeerRev: knownRev,
		StateDigest:  digest,
		Peers:        pex,
	})
}

func (sess *syncPeerSession) handleFrame(pt []byte) error {
	kind, err := DecodeSyncMessageKind(pt)
	if err != nil {
		return fmt.Errorf("decode message kind: %w", err)
	}
	switch kind {
	case SyncKindHello:
		var msg SyncHelloMsg
		if err := UnmarshalSyncMessage(pt, &msg); err != nil {
			return err
		}
		return sess.onHello(msg)
	case SyncKindStateBatch:
		var msg SyncStateBatchMsg
		if err := UnmarshalSyncMessage(pt, &msg); err != nil {
			return err
		}
		return sess.onStateBatch(msg)
	case SyncKindRequestFullScan:
		zero := uint64(0)
		return sess.enqueueOutbound(syncOutboundJob{deltaSince: &zero, fullScan: true})
	case SyncKindBlobRequest:
		var msg SyncBlobRequestMsg
		if err := UnmarshalSyncMessage(pt, &msg); err != nil {
			return err
		}
		return sess.enqueueOutbound(syncOutboundJob{blobReq: &msg})
	case SyncKindBlobStart:
		var msg SyncBlobStartMsg
		if err := UnmarshalSyncMessage(pt, &msg); err != nil {
			return err
		}
		return sess.onBlobStart(msg)
	case SyncKindBlobChunk:
		var msg SyncBlobChunkMsg
		if err := UnmarshalSyncMessage(pt, &msg); err != nil {
			return err
		}
		return sess.onBlobChunk(msg)
	case SyncKindBlobEnd:
		var msg SyncBlobEndMsg
		if err := UnmarshalSyncMessage(pt, &msg); err != nil {
			return err
		}
		return sess.onBlobEnd(msg)
	case SyncKindBlobNotFound:
		var msg SyncBlobNotFoundMsg
		if err := UnmarshalSyncMessage(pt, &msg); err != nil {
			return err
		}
		return sess.onBlobNotFound(msg)
	case SyncKindCheckpoint:
		var msg SyncCheckpointMsg
		if err := UnmarshalSyncMessage(pt, &msg); err != nil {
			return err
		}
		return sess.onCheckpoint(msg)
	case SyncKindPing:
		var msg SyncPingMsg
		if err := UnmarshalSyncMessage(pt, &msg); err != nil {
			return err
		}
		return sess.sendMsg(SyncPongMsg{Kind: SyncKindPong, TS: msg.TS})
	case SyncKindPong:
		return nil
	default:
		return fmt.Errorf("unknown sync message kind %q", kind)
	}
}

func (sess *syncPeerSession) onHello(msg SyncHelloMsg) error {
	// 1. Absorb authenticated PEX peer IDs.
	selfID := sess.mgr.parent.host.ID()
	now := time.Now().Unix()
	addedPeer := false
	for i, pStr := range msg.Peers {
		if i >= SyncPEXCap {
			break
		}
		pid, err := peer.Decode(pStr)
		if err != nil || pid == selfID || pid == sess.remotePeer {
			continue
		}
		if err := upsertSyncPeer(sess.mgr.parent.db, sess.group.id, pid.String(), nil, now); err == nil {
			addedPeer = true
		}
	}
	if addedPeer {
		sess.group.kick()
	}

	// 2. Compare digests: fast-path if already converged, else stream delta.
	myDigest, err := computeSyncDigestDB(sess.mgr.parent.db, sess.group.id)
	if err != nil {
		return err
	}
	sess.sessMu.Lock()
	sess.remoteDigest = msg.StateDigest
	sess.hasRemoteDigest = true
	sess.sessMu.Unlock()

	if msg.StateDigest == myDigest {
		sess.sessMu.Lock()
		sess.remoteBatchDone = true
		if msg.MyRev > sess.remoteMaxRev {
			sess.remoteMaxRev = msg.MyRev
		}
		sess.sessMu.Unlock()
		_ = updateSyncPeerCursor(sess.mgr.parent.db, sess.group.id, sess.remotePeer.String(), msg.MyRev, now)
		_, _ = sess.mgr.parent.db.Exec(`UPDATE syncs SET last_synced_at = ? WHERE id = ?`, now, sess.group.id)
		sess.setSyncing(false)
		sess.mgr.emitSyncUpdated(sess.group.id)
		return sess.sendMsg(SyncCheckpointMsg{
			Kind:        SyncKindCheckpoint,
			AckedRev:    msg.MyRev,
			StateDigest: myDigest,
		})
	}

	sess.setSyncing(true)
	since := msg.KnownPeerRev
	return sess.enqueueOutbound(syncOutboundJob{deltaSince: &since, fullScan: since == 0})
}

func (sess *syncPeerSession) sendDeltaSince(sinceRev uint64, fullScan bool) error {
	row, err := loadSyncGroupRow(sess.mgr.parent.db, sess.group.id)
	if err != nil {
		return err
	}
	cursor := sinceRev
	sentAny := false
	for {
		items, subtags, maxRev, more, err := readSyncDelta(sess.mgr.parent.db, sess.group.id, cursor, SyncStateBatchCap)
		if err != nil {
			return err
		}
		if len(items) == 0 && len(subtags) == 0 {
			if !sentAny {
				d, err := computeSyncDigestDB(sess.mgr.parent.db, sess.group.id)
				if err != nil {
					return err
				}
				return sess.sendMsgBlocking(SyncStateBatchMsg{
					Kind:        SyncKindStateBatch,
					BatchMaxRev: row.LocalRev,
					More:        false,
					FullScan:    fullScan,
					StateDigest: &d,
				})
			}
			return nil
		}
		sentAny = true
		var digestPtr *[32]byte
		if !more {
			d, err := computeSyncDigestDB(sess.mgr.parent.db, sess.group.id)
			if err != nil {
				return err
			}
			digestPtr = &d
		}
		if err := sess.sendMsgBlocking(SyncStateBatchMsg{
			Kind:        SyncKindStateBatch,
			Items:       items,
			Subtags:     subtags,
			BatchMaxRev: maxRev,
			More:        more,
			FullScan:    fullScan,
			StateDigest: digestPtr,
		}); err != nil {
			return err
		}
		if !more {
			return nil
		}
		cursor = maxRev
	}
}

func (sess *syncPeerSession) onStateBatch(msg SyncStateBatchMsg) error {
	if len(msg.Items) > SyncStateBatchCap || len(msg.Subtags) > SyncStateBatchCap {
		return fmt.Errorf("state_batch exceeds cap (%d items, %d subtags)", len(msg.Items), len(msg.Subtags))
	}

	// Validate all incoming subtags, items, and HLC drift BEFORE touching DB.
	for i := range msg.Subtags {
		msg.Subtags[i].Normalize()
		if err := ValidateSyncSubtagState(&msg.Subtags[i]); err != nil {
			return fmt.Errorf("invalid remote subtag: %w", err)
		}
		for _, h := range msg.Subtags[i].AllHLCs() {
			if err := sess.group.clock.Observe(h); err != nil {
				return fmt.Errorf("remote subtag HLC drift: %w", err)
			}
		}
	}
	for i := range msg.Items {
		msg.Items[i].Normalize()
		if err := ValidateSyncItemState(&msg.Items[i]); err != nil {
			return fmt.Errorf("invalid remote item: %w", err)
		}
		for _, h := range msg.Items[i].AllHLCs() {
			if err := sess.group.clock.Observe(h); err != nil {
				return fmt.Errorf("remote item HLC drift: %w", err)
			}
		}
	}

	// Partition items into immediately-applicable vs needing blob download.
	var readyItems []SyncItemState
	var needBlobs []struct {
		hash [32]byte
		item SyncItemState
	}
	for _, it := range msg.Items {
		needHash, err := planRemoteItemBlobNeed(sess.mgr.parent.db, sess.group.id, sess.group.syncID[:], it)
		if err != nil {
			return err
		}
		if needHash != nil {
			needBlobs = append(needBlobs, struct {
				hash [32]byte
				item SyncItemState
			}{hash: *needHash, item: it})
		} else {
			readyItems = append(readyItems, it)
		}
	}

	// Apply subtags + ready items in one atomic transaction.
	var out syncApplyOutcome
	if len(msg.Subtags) > 0 || len(readyItems) > 0 {
		tx, err := beginWriteTx(sess.mgr.parent.db, "sync_items")
		if err != nil {
			return err
		}
		var rootName string
		if err := tx.QueryRow(`SELECT name FROM tags WHERE id = ?`, sess.group.localTagID).Scan(&rootName); err != nil {
			_ = tx.Rollback()
			return err
		}
		rev, err := readSyncRevTx(tx, sess.group.id)
		if err != nil {
			_ = tx.Rollback()
			return err
		}
		nowUnix := time.Now().Unix()

		for _, st := range msg.Subtags {
			if err := applyRemoteSubtagTx(tx, sess.group.id, rootName, st, sess.group.clock, &rev, nowUnix, &out); err != nil {
				_ = tx.Rollback()
				return err
			}
		}
		for _, it := range readyItems {
			err := applyRemoteItemTx(tx, sess.group.id, sess.group.syncID[:], rootName, it, nil, nil, &rev, nowUnix, &out)
			if err != nil {
				var bn errSyncBlobNeeded
				if errors.As(err, &bn) {
					// Race: local clip holding the hash was deleted right before commit.
					needBlobs = append(needBlobs, struct {
						hash [32]byte
						item SyncItemState
					}{hash: bn.ContentHash, item: it})
					continue
				}
				_ = tx.Rollback()
				return err
			}
		}
		if err := pruneDeletedSyncSubtagsTx(tx, sess.group.id, rootName, &out); err != nil {
			_ = tx.Rollback()
			return err
		}
		if err := writeSyncRevAndHLCTx(tx, sess.group.id, rev, sess.group.clock); err != nil {
			_ = tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}

	if out.Changed {
		sess.mgr.emitApplySideEffects(sess.group.id, out)
		sess.mgr.broadcastToOtherPeers(sess.group, sess.remotePeer, out.BroadcastItems, out.BroadcastSubtags)
	}

	// Queue any missing blobs for on-demand pull.
	sess.sessMu.Lock()
	if msg.FullScan && !msg.More {
		sess.hadBlobMiss = false
	}
	if msg.StateDigest != nil {
		sess.remoteDigest = *msg.StateDigest
		sess.hasRemoteDigest = true
	}
	if !msg.Live {
		if msg.BatchMaxRev > sess.remoteMaxRev {
			sess.remoteMaxRev = msg.BatchMaxRev
		}
		if !msg.More {
			sess.remoteBatchDone = true
		}
	} else if sess.remoteBatchDone && msg.BatchMaxRev > sess.remoteMaxRev {
		// Only advance cursor on live pushes after initial/full delta completed.
		sess.remoteMaxRev = msg.BatchMaxRev
	}
	for _, nb := range needBlobs {
		sess.pendingByHash[nb.hash] = append(sess.pendingByHash[nb.hash], nb.item)
		sess.enqueueBlobPullLocked(nb.hash)
	}
	hasPending := len(sess.pendingByHash) > 0 || len(sess.inFlightPulls) > 0
	sess.sessMu.Unlock()

	if hasPending {
		sess.setSyncing(true)
		sess.pumpBlobPulls()
	} else if !msg.More {
		return sess.maybeSendCheckpoint()
	}
	return nil
}

func (sess *syncPeerSession) enqueueBlobPullLocked(h [32]byte) {
	if _, active := sess.inFlightByHash[h]; active {
		return
	}
	for _, q := range sess.queuedPulls {
		if q == h {
			return
		}
	}
	sess.queuedPulls = append(sess.queuedPulls, h)
}

func (sess *syncPeerSession) pumpBlobPulls() {
	var toSend []SyncBlobRequestMsg
	sess.sessMu.Lock()
	for len(sess.inFlightPulls) < MaxConcurrentBlobPulls && len(sess.queuedPulls) > 0 {
		h := sess.queuedPulls[0]
		sess.queuedPulls = sess.queuedPulls[1:]
		if _, active := sess.inFlightByHash[h]; active {
			continue
		}
		if len(sess.pendingByHash[h]) == 0 {
			continue
		}
		sess.nextReqID++
		reqID := sess.nextReqID
		sess.inFlightPulls[reqID] = &syncBlobPull{
			reqID:       reqID,
			contentHash: h,
		}
		sess.inFlightByHash[h] = reqID
		toSend = append(toSend, SyncBlobRequestMsg{
			Kind:        SyncKindBlobRequest,
			ReqID:       reqID,
			ContentHash: h,
		})
	}
	sess.sessMu.Unlock()

	for _, req := range toSend {
		if err := sess.sendMsg(req); err != nil {
			return
		}
	}
}

func (sess *syncPeerSession) serveBlobRequest(msg SyncBlobRequestMsg) error {
	hashHex := hex.EncodeToString(msg.ContentHash[:])
	clipID, totalSize, ok, err := lookupAuthorizedSyncBlob(sess.mgr.parent.db, sess.group.id, hashHex)
	if err != nil {
		// Transient DB error (e.g. SQLITE_BUSY) must not masquerade as blob_not_found.
		return fmt.Errorf("lookup authorized blob: %w", err)
	}
	if !ok || totalSize < 0 || totalSize > sess.mgr.maxClipBytes() {
		return sess.sendMsgBlocking(SyncBlobNotFoundMsg{
			Kind:        SyncKindBlobNotFound,
			ReqID:       msg.ReqID,
			ContentHash: msg.ContentHash,
		})
	}

	chunkCount := expectedChunkCount(uint64(totalSize))
	if err := sess.sendMsgBlocking(SyncBlobStartMsg{
		Kind:        SyncKindBlobStart,
		ReqID:       msg.ReqID,
		ContentHash: msg.ContentHash,
		TotalSize:   uint64(totalSize),
		ChunkCount:  chunkCount,
	}); err != nil {
		return err
	}

	hasher := sha256.New()
	if totalSize == 0 {
		if err := sess.sendMsgBlocking(SyncBlobChunkMsg{
			Kind:  SyncKindBlobChunk,
			ReqID: msg.ReqID,
			Index: 0,
			Data:  []byte{},
		}); err != nil {
			return err
		}
	} else {
		var offset int64
		for idx := uint32(0); idx < chunkCount; idx++ {
			want := int64(ChunkSize)
			if totalSize-offset < want {
				want = totalSize - offset
			}
			var chunk []byte
			// Re-verify content_hash so a concurrent local edit mid-stream never sends mixed bytes.
			err := sess.mgr.parent.db.QueryRow(
				`SELECT SUBSTR(CAST(data AS BLOB), ?, ?) FROM clips WHERE id = ? AND content_hash = ?`,
				offset+1, want, clipID, hashHex,
			).Scan(&chunk)
			if errors.Is(err, sql.ErrNoRows) || (err == nil && int64(len(chunk)) != want) {
				return sess.sendMsgBlocking(SyncBlobNotFoundMsg{
					Kind:        SyncKindBlobNotFound,
					ReqID:       msg.ReqID,
					ContentHash: msg.ContentHash,
				})
			}
			if err != nil {
				return fmt.Errorf("read blob chunk: %w", err)
			}
			hasher.Write(chunk)
			if err := sess.sendMsgBlocking(SyncBlobChunkMsg{
				Kind:  SyncKindBlobChunk,
				ReqID: msg.ReqID,
				Index: idx,
				Data:  chunk,
			}); err != nil {
				return err
			}
			offset += want
		}
	}

	var sum [32]byte
	hasher.Sum(sum[:0])
	if sum != msg.ContentHash {
		return sess.sendMsgBlocking(SyncBlobNotFoundMsg{
			Kind:        SyncKindBlobNotFound,
			ReqID:       msg.ReqID,
			ContentHash: msg.ContentHash,
		})
	}
	return sess.sendMsgBlocking(SyncBlobEndMsg{
		Kind:   SyncKindBlobEnd,
		ReqID:  msg.ReqID,
		SHA256: sum,
	})
}

func (sess *syncPeerSession) onBlobStart(msg SyncBlobStartMsg) error {
	sess.sessMu.Lock()
	defer sess.sessMu.Unlock()

	pull, ok := sess.inFlightPulls[msg.ReqID]
	if !ok {
		return fmt.Errorf("unexpected blob_start for unknown req_id %d", msg.ReqID)
	}
	if pull.started {
		return fmt.Errorf("duplicate blob_start for req_id %d", msg.ReqID)
	}
	if msg.ContentHash != pull.contentHash {
		return fmt.Errorf("blob_start hash mismatch for req_id %d", msg.ReqID)
	}
	if msg.TotalSize > MaxSyncableClipBytes {
		return fmt.Errorf("blob_start declares %d bytes > %d", msg.TotalSize, MaxSyncableClipBytes)
	}
	if want := expectedChunkCount(msg.TotalSize); msg.ChunkCount != want {
		return fmt.Errorf("blob_start declares %d chunks for %d bytes (want %d)", msg.ChunkCount, msg.TotalSize, want)
	}

	stagingDir := filepath.Join(sess.mgr.parent.dataDir, ShareStagingDirName)
	if err := os.MkdirAll(stagingDir, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(stagingDir, fmt.Sprintf("sync-g%d-r%d-*.bin", sess.group.id, msg.ReqID))
	if err != nil {
		return err
	}
	pull.started = true
	pull.totalSize = msg.TotalSize
	pull.chunkCount = msg.ChunkCount
	pull.nextChunk = 0
	pull.written = 0
	pull.file = f
	pull.filePath = f.Name()
	pull.hasher = sha256.New()
	return nil
}

func (sess *syncPeerSession) onBlobChunk(msg SyncBlobChunkMsg) error {
	sess.sessMu.Lock()
	defer sess.sessMu.Unlock()

	pull, ok := sess.inFlightPulls[msg.ReqID]
	if !ok || !pull.started || pull.file == nil {
		return fmt.Errorf("unexpected blob_chunk for req_id %d", msg.ReqID)
	}
	if msg.Index != pull.nextChunk {
		return fmt.Errorf("blob_chunk index %d != expected %d", msg.Index, pull.nextChunk)
	}
	if msg.Index >= pull.chunkCount {
		return fmt.Errorf("blob_chunk index %d >= chunk_count %d", msg.Index, pull.chunkCount)
	}
	if pull.written+uint64(len(msg.Data)) > pull.totalSize {
		return fmt.Errorf("blob_chunk overruns declared total_size %d", pull.totalSize)
	}
	if len(msg.Data) > 0 {
		if _, err := pull.file.Write(msg.Data); err != nil {
			return err
		}
		pull.hasher.Write(msg.Data)
		pull.written += uint64(len(msg.Data))
	}
	pull.nextChunk++
	return nil
}

func (sess *syncPeerSession) onBlobEnd(msg SyncBlobEndMsg) error {
	sess.sessMu.Lock()
	pull, ok := sess.inFlightPulls[msg.ReqID]
	if !ok || !pull.started || pull.file == nil {
		sess.sessMu.Unlock()
		return fmt.Errorf("unexpected blob_end for req_id %d", msg.ReqID)
	}
	delete(sess.inFlightPulls, msg.ReqID)
	delete(sess.inFlightByHash, pull.contentHash)
	items := sess.pendingByHash[pull.contentHash]
	delete(sess.pendingByHash, pull.contentHash)
	sess.sessMu.Unlock()

	defer pull.cleanup()

	if pull.nextChunk != pull.chunkCount || pull.written != pull.totalSize {
		return fmt.Errorf("blob_end incomplete (%d/%d chunks, %d/%d bytes)",
			pull.nextChunk, pull.chunkCount, pull.written, pull.totalSize)
	}
	var gotSum [32]byte
	pull.hasher.Sum(gotSum[:0])
	if gotSum != msg.SHA256 || gotSum != pull.contentHash {
		return fmt.Errorf("blob_end sha256 mismatch")
	}
	if _, err := pull.file.Seek(0, io.SeekStart); err != nil {
		return err
	}
	body, err := io.ReadAll(pull.file)
	if err != nil {
		return err
	}

	// Atomically apply all pending items that were waiting for this blob.
	var reQueue []struct {
		hash [32]byte
		item SyncItemState
	}
	if len(items) > 0 {
		tx, err := beginWriteTx(sess.mgr.parent.db, "sync_items")
		if err != nil {
			return err
		}
		var rootName string
		if err := tx.QueryRow(`SELECT name FROM tags WHERE id = ?`, sess.group.localTagID).Scan(&rootName); err != nil {
			_ = tx.Rollback()
			return err
		}
		rev, err := readSyncRevTx(tx, sess.group.id)
		if err != nil {
			_ = tx.Rollback()
			return err
		}
		nowUnix := time.Now().Unix()
		var out syncApplyOutcome
		for _, it := range items {
			err := applyRemoteItemTx(tx, sess.group.id, sess.group.syncID[:], rootName, it, body, &gotSum, &rev, nowUnix, &out)
			if err != nil {
				var bn errSyncBlobNeeded
				if errors.As(err, &bn) && bn.ContentHash != gotSum {
					reQueue = append(reQueue, struct {
						hash [32]byte
						item SyncItemState
					}{hash: bn.ContentHash, item: it})
					continue
				}
				_ = tx.Rollback()
				return err
			}
		}
		if err := pruneDeletedSyncSubtagsTx(tx, sess.group.id, rootName, &out); err != nil {
			_ = tx.Rollback()
			return err
		}
		if err := writeSyncRevAndHLCTx(tx, sess.group.id, rev, sess.group.clock); err != nil {
			_ = tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
		if out.Changed {
			sess.mgr.emitApplySideEffects(sess.group.id, out)
			sess.mgr.broadcastToOtherPeers(sess.group, sess.remotePeer, out.BroadcastItems, out.BroadcastSubtags)
		}
	}

	if len(reQueue) > 0 {
		sess.sessMu.Lock()
		for _, rq := range reQueue {
			sess.pendingByHash[rq.hash] = append(sess.pendingByHash[rq.hash], rq.item)
			sess.enqueueBlobPullLocked(rq.hash)
		}
		sess.sessMu.Unlock()
	}

	sess.pumpBlobPulls()
	return sess.maybeSendCheckpoint()
}

func (sess *syncPeerSession) onBlobNotFound(msg SyncBlobNotFoundMsg) error {
	sess.sessMu.Lock()
	if pull, ok := sess.inFlightPulls[msg.ReqID]; ok {
		pull.cleanup()
		delete(sess.inFlightPulls, msg.ReqID)
		delete(sess.inFlightByHash, pull.contentHash)
		delete(sess.pendingByHash, pull.contentHash)
		sess.hadBlobMiss = true
	}
	sess.sessMu.Unlock()

	sess.mgr.logInfo(sess.group.id, fmt.Sprintf("peer %s no longer holds blob %x (clip updated or deleted)", sess.remotePeer.String(), msg.ContentHash[:6]))
	sess.pumpBlobPulls()
	return sess.maybeSendCheckpoint()
}

func (sess *syncPeerSession) maybeSendCheckpoint() error {
	sess.sessMu.Lock()
	ready := sess.remoteBatchDone && len(sess.pendingByHash) == 0 && len(sess.inFlightPulls) == 0
	ackedRev := sess.remoteMaxRev
	hadMiss := sess.hadBlobMiss
	sess.sessMu.Unlock()
	if !ready {
		return nil
	}

	now := time.Now().Unix()
	if !hadMiss {
		_ = updateSyncPeerCursor(sess.mgr.parent.db, sess.group.id, sess.remotePeer.String(), ackedRev, now)
	}
	digest, err := computeSyncDigestDB(sess.mgr.parent.db, sess.group.id)
	if err != nil {
		return err
	}

	sess.sessMu.Lock()
	matched := sess.hasRemoteDigest && sess.remoteDigest == digest
	if matched {
		sess.fullScanRequested = false
		sess.hadBlobMiss = false
	}
	sess.sessMu.Unlock()
	if matched {
		_, _ = sess.mgr.parent.db.Exec(`UPDATE syncs SET last_synced_at = ? WHERE id = ?`, now, sess.group.id)
		sess.setSyncing(false)
		sess.mgr.emitSyncUpdated(sess.group.id)
	}
	return sess.sendMsg(SyncCheckpointMsg{
		Kind:        SyncKindCheckpoint,
		AckedRev:    ackedRev,
		StateDigest: digest,
	})
}

func (sess *syncPeerSession) onCheckpoint(msg SyncCheckpointMsg) error {
	digest, err := computeSyncDigestDB(sess.mgr.parent.db, sess.group.id)
	if err != nil {
		return err
	}
	now := time.Now().Unix()
	sess.sessMu.Lock()
	prevMatched := sess.hasRemoteDigest && sess.remoteDigest == msg.StateDigest
	sess.remoteDigest = msg.StateDigest
	sess.hasRemoteDigest = true
	ackedRev := sess.remoteMaxRev
	pending := len(sess.pendingByHash) > 0 || len(sess.inFlightPulls) > 0
	alreadyFullScanned := sess.fullScanRequested
	if msg.StateDigest == digest {
		sess.fullScanRequested = false
		sess.hadBlobMiss = false
		sess.sessMu.Unlock()
		_, _ = sess.mgr.parent.db.Exec(`UPDATE syncs SET last_synced_at = ? WHERE id = ?`, now, sess.group.id)
		sess.setSyncing(false)
		sess.mgr.emitSyncUpdated(sess.group.id)
		// If the peer's digest just converged to ours (e.g. after a live push),
		// echo one checkpoint so the peer also exits "syncing" cleanly.
		if !prevMatched {
			return sess.sendMsg(SyncCheckpointMsg{
				Kind:        SyncKindCheckpoint,
				AckedRev:    ackedRev,
				StateDigest: digest,
			})
		}
		return nil
	}
	if !pending && !alreadyFullScanned {
		sess.fullScanRequested = true
		sess.sessMu.Unlock()
		// Self-heal: digests still differ after incremental delta; request 1 full scan.
		return sess.sendMsg(SyncRequestFullScanMsg{Kind: SyncKindRequestFullScan})
	}
	sess.sessMu.Unlock()
	return nil
}

// broadcastToOtherPeers sends live state updates to all connected sessions in g
// except excludePeer (pass "" to broadcast to all peers for a local mutation).
// Respects both SyncStateBatchCap and MaxSyncBatchBytes with independent cursors
// so neither items nor subtags are ever dropped or exceed MaxSyncFrameLen.
func (sm *SyncManager) broadcastToOtherPeers(g *syncGroup, excludePeer peer.ID, items []SyncItemState, subtags []SyncSubtagState) {
	if len(items) == 0 && len(subtags) == 0 {
		return
	}
	g.mu.Lock()
	if g.paused || g.removed || len(g.sessions) == 0 {
		g.mu.Unlock()
		return
	}
	targets := make([]*syncPeerSession, 0, len(g.sessions))
	for pid, s := range g.sessions {
		if pid != excludePeer {
			targets = append(targets, s)
		}
	}
	g.mu.Unlock()
	if len(targets) == 0 {
		return
	}

	row, err := loadSyncGroupRow(sm.parent.db, g.id)
	if err != nil {
		return
	}
	digest, err := computeSyncDigestDB(sm.parent.db, g.id)
	if err != nil {
		return
	}

	itemIdx, subtagIdx := 0, 0
	for itemIdx < len(items) || subtagIdx < len(subtags) {
		var batchItems []SyncItemState
		var batchSubtags []SyncSubtagState
		var batchBytes int
		count := 0

		for itemIdx < len(items) && count < SyncStateBatchCap {
			raw, _ := items[itemIdx].CanonicalBytes()
			if count > 0 && batchBytes+len(raw) > MaxSyncBatchBytes {
				break
			}
			batchItems = append(batchItems, items[itemIdx])
			batchBytes += len(raw)
			count++
			itemIdx++
		}
		for subtagIdx < len(subtags) && count < SyncStateBatchCap {
			raw, _ := subtags[subtagIdx].CanonicalBytes()
			if count > 0 && batchBytes+len(raw) > MaxSyncBatchBytes {
				break
			}
			batchSubtags = append(batchSubtags, subtags[subtagIdx])
			batchBytes += len(raw)
			count++
			subtagIdx++
		}

		more := itemIdx < len(items) || subtagIdx < len(subtags)
		var digestPtr *[32]byte
		if !more {
			d := digest
			digestPtr = &d
		}
		msg := SyncStateBatchMsg{
			Kind:        SyncKindStateBatch,
			Items:       batchItems,
			Subtags:     batchSubtags,
			BatchMaxRev: row.LocalRev,
			More:        more,
			Live:        true,
			StateDigest: digestPtr,
		}
		for _, s := range targets {
			_ = s.sendMsg(msg)
		}
	}
}

// --- Local Mutation Hooks (called post-commit from App) ---

// CaptureSyncClipRefs reads (sync_row_id, item_uid) for clipIDs BEFORE they are
// deleted from clips (since ON DELETE SET NULL clears local_clip_id).
func (sm *SyncManager) CaptureSyncClipRefs(clipIDs []int64) []SyncClipRef {
	if len(clipIDs) == 0 {
		return nil
	}
	sm.mu.RLock()
	empty := len(sm.groups) == 0
	sm.mu.RUnlock()
	if empty {
		return nil
	}

	placeholders := strings.Repeat("?,", len(clipIDs))
	placeholders = placeholders[:len(placeholders)-1]
	args := make([]any, len(clipIDs))
	for i, id := range clipIDs {
		args[i] = id
	}
	rows, err := sm.parent.db.Query(
		`SELECT sync_row_id, item_uid FROM sync_items WHERE deleted = 0 AND local_clip_id IN (`+placeholders+`)`,
		args...,
	)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var refs []SyncClipRef
	for rows.Next() {
		var r SyncClipRef
		var uidB []byte
		if err := rows.Scan(&r.SyncRowID, &uidB); err != nil {
			continue
		}
		if len(uidB) == 16 {
			copy(r.ItemUID[:], uidB)
			refs = append(refs, r)
		}
	}
	return refs
}

func (sm *SyncManager) snapshotGroups() []*syncGroup {
	sm.mu.RLock()
	defer sm.mu.RUnlock()
	out := make([]*syncGroup, 0, len(sm.groups))
	for _, g := range sm.groups {
		out = append(out, g)
	}
	return out
}

// OnClipTagsChanged reconciles a clip's synced state across all sync groups
// after a tag add, remove, or clip creation with tag.
func (sm *SyncManager) OnClipTagsChanged(clipID int64) {
	groups := sm.snapshotGroups()
	if len(groups) == 0 {
		return
	}
	peerPrefix := DeriveSyncPeerPrefixHex(sm.nodeID)
	for _, g := range groups {
		sm.syncClipTagsForGroup(g, clipID, peerPrefix)
	}
}

func (sm *SyncManager) syncClipTagsForGroup(g *syncGroup, clipID int64, peerPrefix string) {
	tx, err := beginWriteTx(sm.parent.db, "sync_items")
	if err != nil {
		return
	}
	defer tx.Rollback()

	var rootName string
	if err := tx.QueryRow(`SELECT name FROM tags WHERE id = ?`, g.localTagID).Scan(&rootName); err != nil {
		return
	}

	snap, skip, reason, err := readClipSyncSnapshotTx(tx, clipID, rootName, sm.maxClipBytes())
	if err != nil {
		return
	}

	existing, found, err := loadSyncItemByClipIDTx(tx, g.id, clipID)
	if err != nil {
		return
	}

	rev, err := readSyncRevTx(tx, g.id)
	if err != nil {
		return
	}
	nowUnix := time.Now().Unix()

	if skip || len(snap.RelSubtags) == 0 {
		if skip && reason != "" && !found {
			sm.logWarn(g.id, reason)
		}
		if !found || existing.Deleted {
			return
		}
		// Clip left this sync group's subtree: mark its subtags absent + delete tombstone.
		hlc := g.clock.Now()
		for rel, m := range existing.RelSubtags {
			if m.Present {
				existing.RelSubtags[rel] = SyncSubtagMembership{Present: false, HLC: hlc}
			}
		}
		existing.DeleteHLC = HLCMax(existing.DeleteHLC, hlc)
		existing.DeleteVC = VCMax(existing.DeleteVC, existing.ContentVC)
		existing.Normalize()
		rev++
		if err := upsertSyncItemTx(tx, g.id, nil, rev, existing, nowUnix); err != nil {
			return
		}
		if err := writeSyncRevAndHLCTx(tx, g.id, rev, g.clock); err != nil {
			return
		}
		if err := tx.Commit(); err != nil {
			return
		}
		sm.broadcastToOtherPeers(g, "", []SyncItemState{existing}, nil)
		sm.emitSyncUpdated(g.id)
		return
	}

	// Clip has >= 1 tag in rootName's subtree.
	var updated SyncItemState
	if !found {
		uid, err := newRandomItemUID()
		if err != nil {
			return
		}
		hlc := g.clock.Now()
		updated = buildInitialSyncItemState(uid, snap, hlc, peerPrefix)
	} else {
		updated = existing.Clone()
		want := map[string]bool{}
		for _, rel := range snap.RelSubtags {
			want[rel] = true
		}
		changed := false
		hlc := g.clock.Now()
		if updated.RelSubtags == nil {
			updated.RelSubtags = map[string]SyncSubtagMembership{}
		}
		for rel := range want {
			if cur, ok := updated.RelSubtags[rel]; !ok || !cur.Present {
				updated.RelSubtags[rel] = SyncSubtagMembership{Present: true, HLC: hlc}
				changed = true
			}
		}
		for rel, cur := range updated.RelSubtags {
			if cur.Present && !want[rel] {
				updated.RelSubtags[rel] = SyncSubtagMembership{Present: false, HLC: hlc}
				changed = true
			}
		}
		if updated.Deleted {
			updated.ReviveHLC = HLCMax(updated.ReviveHLC, hlc)
			changed = true
		}
		if !changed {
			return
		}
		updated.Normalize()
	}

	rev++
	cid := clipID
	if err := upsertSyncItemTx(tx, g.id, &cid, rev, updated, nowUnix); err != nil {
		return
	}
	if err := writeSyncRevAndHLCTx(tx, g.id, rev, g.clock); err != nil {
		return
	}
	if err := tx.Commit(); err != nil {
		return
	}
	sm.broadcastToOtherPeers(g, "", []SyncItemState{updated}, nil)
	sm.emitSyncUpdated(g.id)
}

// OnClipContentUpdated updates content_hash, content_type, content_size,
// content_vc[self]++, filename (if changed), and content_hlc for any sync group
// tracking clipID.
func (sm *SyncManager) OnClipContentUpdated(clipID int64) {
	sm.mutateTrackedClip(clipID, func(g *syncGroup, snap *localClipSnapshot, st *SyncItemState) bool {
		hlc := g.clock.Now()
		changed := false
		if st.ContentHash != snap.ContentHash || st.ContentType != snap.ContentType || st.ContentSize != snap.ContentSize {
			st.ContentHash = snap.ContentHash
			st.ContentType = snap.ContentType
			st.ContentSize = snap.ContentSize
			st.ContentHLC = hlc
			if st.ContentVC == nil {
				st.ContentVC = map[string]uint64{}
			}
			prefix := DeriveSyncPeerPrefixHex(sm.nodeID)
			st.ContentVC[prefix] = st.ContentVC[prefix] + 1
			changed = true
		}
		if snap.Filename != st.Filename {
			st.Filename = snap.Filename
			st.FilenameHLC = hlc
			changed = true
		}
		return changed
	})
}

// OnClipRenamed updates filename + filename_hlc (and Markdown-promoted content_type if needed).
func (sm *SyncManager) OnClipRenamed(clipID int64) {
	sm.mutateTrackedClip(clipID, func(g *syncGroup, snap *localClipSnapshot, st *SyncItemState) bool {
		if st.Filename == snap.Filename && st.ContentType == snap.ContentType {
			return false
		}
		hlc := g.clock.Now()
		if st.Filename != snap.Filename {
			st.Filename = snap.Filename
			st.FilenameHLC = hlc
		}
		if st.ContentType != snap.ContentType {
			st.ContentType = snap.ContentType
			st.ContentHLC = hlc
			if st.ContentVC == nil {
				st.ContentVC = map[string]uint64{}
			}
			prefix := DeriveSyncPeerPrefixHex(sm.nodeID)
			st.ContentVC[prefix] = st.ContentVC[prefix] + 1
		}
		return true
	})
}

// OnClipMetadataChanged diffs current clips.metadata JSON against the CRDT
// metadata map and updates changed/added/deleted keys with a fresh HLC.
func (sm *SyncManager) OnClipMetadataChanged(clipID int64) {
	sm.mutateTrackedClip(clipID, func(g *syncGroup, snap *localClipSnapshot, st *SyncItemState) bool {
		hlc := g.clock.Now()
		changed := false
		if st.Metadata == nil {
			st.Metadata = map[string]SyncMetaEntry{}
		}
		for k, v := range snap.Metadata {
			cur, ok := st.Metadata[k]
			if !ok || cur.Deleted || cur.Value != v {
				st.Metadata[k] = SyncMetaEntry{Value: v, Deleted: false, HLC: hlc}
				changed = true
			}
		}
		for k, cur := range st.Metadata {
			if !cur.Deleted {
				if _, exists := snap.Metadata[k]; !exists {
					st.Metadata[k] = SyncMetaEntry{Value: "", Deleted: true, HLC: hlc}
					changed = true
				}
			}
		}
		return changed
	})
}

// OnClipArchiveChanged updates is_archived + archived_hlc for each clipID.
func (sm *SyncManager) OnClipArchiveChanged(clipIDs []int64) {
	for _, cid := range clipIDs {
		sm.mutateTrackedClip(cid, func(g *syncGroup, snap *localClipSnapshot, st *SyncItemState) bool {
			if st.IsArchived == snap.IsArchived {
				return false
			}
			st.IsArchived = snap.IsArchived
			st.ArchivedHLC = g.clock.Now()
			return true
		})
	}
}

// OnClipExpirationChanged updates expires_at + expires_hlc for each clipID.
func (sm *SyncManager) OnClipExpirationChanged(clipIDs []int64) {
	for _, cid := range clipIDs {
		sm.mutateTrackedClip(cid, func(g *syncGroup, snap *localClipSnapshot, st *SyncItemState) bool {
			if st.ExpiresAt == snap.ExpiresAt {
				return false
			}
			st.ExpiresAt = snap.ExpiresAt
			st.ExpiresHLC = g.clock.Now()
			return true
		})
	}
}

func (sm *SyncManager) mutateTrackedClip(clipID int64, fn func(g *syncGroup, snap *localClipSnapshot, st *SyncItemState) bool) {
	for _, g := range sm.snapshotGroups() {
		tx, err := beginWriteTx(sm.parent.db, "sync_items")
		if err != nil {
			continue
		}
		existing, found, err := loadSyncItemByClipIDTx(tx, g.id, clipID)
		if err != nil || !found || existing.Deleted {
			_ = tx.Rollback()
			continue
		}
		var rootName string
		if err := tx.QueryRow(`SELECT name FROM tags WHERE id = ?`, g.localTagID).Scan(&rootName); err != nil {
			_ = tx.Rollback()
			continue
		}
		snap, skip, reason, err := readClipSyncSnapshotTx(tx, clipID, rootName, sm.maxClipBytes())
		if err != nil || skip {
			if skip && reason != "" {
				sm.logWarn(g.id, reason)
			}
			_ = tx.Rollback()
			continue
		}
		updated := existing.Clone()
		if !fn(g, snap, &updated) {
			_ = tx.Rollback()
			continue
		}
		updated.Normalize()
		rev, err := readSyncRevTx(tx, g.id)
		if err != nil {
			_ = tx.Rollback()
			continue
		}
		rev++
		cid := clipID
		if err := upsertSyncItemTx(tx, g.id, &cid, rev, updated, time.Now().Unix()); err != nil {
			_ = tx.Rollback()
			continue
		}
		if err := writeSyncRevAndHLCTx(tx, g.id, rev, g.clock); err != nil {
			_ = tx.Rollback()
			continue
		}
		if err := tx.Commit(); err != nil {
			continue
		}
		sm.broadcastToOtherPeers(g, "", []SyncItemState{updated}, nil)
	}
}

// OnClipsDeleted tombstones previously captured clip refs and broadcasts them.
func (sm *SyncManager) OnClipsDeleted(refs []SyncClipRef) {
	if len(refs) == 0 {
		return
	}
	byGroup := map[int64][][16]byte{}
	for _, r := range refs {
		byGroup[r.SyncRowID] = append(byGroup[r.SyncRowID], r.ItemUID)
	}
	for gid, uids := range byGroup {
		sm.mu.RLock()
		g := sm.groups[gid]
		sm.mu.RUnlock()
		if g == nil {
			continue
		}
		tx, err := beginWriteTx(sm.parent.db, "sync_items")
		if err != nil {
			continue
		}
		rev, err := readSyncRevTx(tx, g.id)
		if err != nil {
			_ = tx.Rollback()
			continue
		}
		nowUnix := time.Now().Unix()
		var tombstones []SyncItemState
		for _, uid := range uids {
			st, _, found, err := loadSyncItemByUIDTx(tx, g.id, uid)
			if err != nil || !found || st.Deleted {
				continue
			}
			hlc := g.clock.Now()
			st.DeleteHLC = HLCMax(st.DeleteHLC, hlc)
			st.DeleteVC = VCMax(st.DeleteVC, st.ContentVC)
			st.Normalize()
			rev++
			if err := upsertSyncItemTx(tx, g.id, nil, rev, st, nowUnix); err != nil {
				_ = tx.Rollback()
				tombstones = nil
				break
			}
			tombstones = append(tombstones, st)
		}
		if len(tombstones) == 0 {
			_ = tx.Rollback()
			continue
		}
		if err := writeSyncRevAndHLCTx(tx, g.id, rev, g.clock); err != nil {
			_ = tx.Rollback()
			continue
		}
		if err := tx.Commit(); err != nil {
			continue
		}
		sm.broadcastToOtherPeers(g, "", tombstones, nil)
		sm.emitSyncUpdated(g.id)
	}
}

// OnTagCreated records a new descendant subtag if name falls under a synced root.
func (sm *SyncManager) OnTagCreated(name, color string) {
	for _, g := range sm.snapshotGroups() {
		tx, err := beginWriteTx(sm.parent.db, "sync_subtags")
		if err != nil {
			continue
		}
		var rootName string
		if err := tx.QueryRow(`SELECT name FROM tags WHERE id = ?`, g.localTagID).Scan(&rootName); err != nil {
			_ = tx.Rollback()
			continue
		}
		rel, ok := syncRelPath(rootName, name)
		if !ok || rel == "" {
			_ = tx.Rollback()
			continue
		}
		existing, found, err := loadSyncSubtagTx(tx, g.id, rel)
		if err != nil {
			_ = tx.Rollback()
			continue
		}
		hlc := g.clock.Now()
		st := SyncSubtagState{
			RelPath:   rel,
			Color:     color,
			ColorHLC:  hlc,
			ExistsHLC: hlc,
		}
		if found {
			st.DeleteHLC = existing.DeleteHLC
		}
		st.Normalize()
		rev, err := readSyncRevTx(tx, g.id)
		if err != nil {
			_ = tx.Rollback()
			continue
		}
		rev++
		if err := upsertSyncSubtagTx(tx, g.id, rev, st, time.Now().Unix()); err != nil {
			_ = tx.Rollback()
			continue
		}
		if err := writeSyncRevAndHLCTx(tx, g.id, rev, g.clock); err != nil {
			_ = tx.Rollback()
			continue
		}
		if err := tx.Commit(); err != nil {
			continue
		}
		sm.broadcastToOtherPeers(g, "", nil, []SyncSubtagState{st})
	}
}

// OnTagUpdated handles color changes, subtag renames, move-into-subtree, and
// move-out-of-subtree across all sync groups. Renaming a synced root tag itself
// is strictly local and emits nothing.
func (sm *SyncManager) OnTagUpdated(tagID int64, oldName, newName, color string) {
	for _, g := range sm.snapshotGroups() {
		if g.localTagID == tagID {
			// Local root tag rename/color is purely local; emit UI refresh only.
			sm.emitSyncUpdated(g.id)
			continue
		}
		var rootName string
		if err := sm.parent.db.QueryRow(`SELECT name FROM tags WHERE id = ?`, g.localTagID).Scan(&rootName); err == nil {
			if isDescendantOf(rootName, oldName) || (newName != "" && isDescendantOf(rootName, newName)) {
				// An ancestor of this sync's local root tag was renamed; refresh UI label.
				sm.emitSyncUpdated(g.id)
				continue
			}
		}
		sm.syncTagTreeChangeForGroup(g, oldName, newName, color)
	}
}

// OnSubtagDeleted handles deletion of a descendant subtag under any sync group.
func (sm *SyncManager) OnSubtagDeleted(oldName string) {
	for _, g := range sm.snapshotGroups() {
		sm.syncTagTreeChangeForGroup(g, oldName, "", "")
	}
}

// syncTagTreeChangeForGroup reconciles sync_subtags and sync_items in g when
// tag oldName was renamed to newName (or deleted when newName == ""), or had
// its color updated (when oldName == newName).
func (sm *SyncManager) syncTagTreeChangeForGroup(g *syncGroup, oldName, newName, color string) {
	tx, err := beginWriteTx(sm.parent.db, "sync_items")
	if err != nil {
		return
	}
	defer tx.Rollback()

	var rootName string
	if err := tx.QueryRow(`SELECT name FROM tags WHERE id = ?`, g.localTagID).Scan(&rootName); err != nil {
		return
	}
	oldRel, wasIn := syncRelPath(rootName, oldName)
	newRel, isIn := falseStrRel(rootName, newName)

	if !wasIn && !isIn {
		return
	}

	rev, err := readSyncRevTx(tx, g.id)
	if err != nil {
		return
	}
	nowUnix := time.Now().Unix()
	var bItems []SyncItemState
	var bSubtags []SyncSubtagState

	// Case 1: Color-only update on a descendant subtag.
	if wasIn && isIn && oldRel == newRel && oldRel != "" {
		st, found, err := loadSyncSubtagTx(tx, g.id, oldRel)
		if err != nil {
			return
		}
		hlc := g.clock.Now()
		if !found {
			st = SyncSubtagState{RelPath: oldRel, ExistsHLC: hlc}
		}
		if st.Color != color {
			st.Color = color
			st.ColorHLC = hlc
			st.Normalize()
			rev++
			if err := upsertSyncSubtagTx(tx, g.id, rev, st, nowUnix); err != nil {
				return
			}
			bSubtags = append(bSubtags, st)
		}
	} else {
		// Case 2: Subtag deleted, renamed within subtree, moved out, or moved in.
		if wasIn && oldRel != "" {
			// DeleteTag deletes ONLY the single tag (leaving child tags intact),
			// whereas rename/move cascades to descendants.
			var query string
			var args []any
			if newName == "" {
				query = `SELECT rel_path, state_cbor FROM sync_subtags WHERE sync_row_id = ? AND deleted = 0 AND rel_path = ?`
				args = []any{g.id, oldRel}
			} else {
				query = `SELECT rel_path, state_cbor FROM sync_subtags WHERE sync_row_id = ? AND deleted = 0 AND (rel_path = ? OR ` + underTagSQL("rel_path") + `)`
				args = []any{g.id, oldRel, oldRel, oldRel}
			}
			rows, err := tx.Query(query, args...)
			if err != nil {
				return
			}
			var toDel []SyncSubtagState
			for rows.Next() {
				var rp string
				var raw []byte
				if err := rows.Scan(&rp, &raw); err != nil {
					rows.Close()
					return
				}
				var st SyncSubtagState
				if err := UnmarshalSyncMessage(raw, &st); err == nil {
					st.Normalize()
					toDel = append(toDel, st)
				}
			}
			rows.Close()
			for _, st := range toDel {
				st.DeleteHLC = HLCMax(st.DeleteHLC, g.clock.Now())
				st.Normalize()
				rev++
				if err := upsertSyncSubtagTx(tx, g.id, rev, st, nowUnix); err != nil {
					return
				}
				bSubtags = append(bSubtags, st)
			}
		}

		if isIn {
			// Upsert newRel (if non-empty) and all current live descendant tags
			// under newName (including when merging a tag directly into rootName).
			var rows *sql.Rows
			var err error
			if newRel != "" {
				rows, err = tx.Query(
					`SELECT name, COALESCE(color, '') FROM tags WHERE name = ? OR `+underTagSQL("name"),
					newName, newName, newName,
				)
			} else {
				rows, err = tx.Query(
					`SELECT name, COALESCE(color, '') FROM tags WHERE `+underTagSQL("name"),
					rootName, rootName,
				)
			}
			if err != nil {
				return
			}
			type tRec struct{ name, color string }
			var liveTags []tRec
			for rows.Next() {
				var r tRec
				if err := rows.Scan(&r.name, &r.color); err == nil {
					liveTags = append(liveTags, r)
				}
			}
			rows.Close()
			for _, r := range liveTags {
				rel, ok := syncRelPath(rootName, r.name)
				if !ok || rel == "" {
					continue
				}
				existing, found, err := loadSyncSubtagTx(tx, g.id, rel)
				if err != nil {
					return
				}
				// When merging into rootName, only upsert subtags that are missing
				// or were previously deleted (avoid churning unchanged live subtags).
				if newRel == "" && found && !existing.Deleted {
					continue
				}
				hlc := g.clock.Now()
				st := SyncSubtagState{
					RelPath:   rel,
					Color:     r.color,
					ColorHLC:  hlc,
					ExistsHLC: hlc,
				}
				if found {
					st.DeleteHLC = existing.DeleteHLC
				}
				st.Normalize()
				rev++
				if err := upsertSyncSubtagTx(tx, g.id, rev, st, nowUnix); err != nil {
					return
				}
				bSubtags = append(bSubtags, st)
			}
		}

		// Re-sync RelSubtags for all live tracked clips in g (catches renames,
		// moves out, and subtag deletions cleanly).
		itemRows, err := tx.Query(
			`SELECT local_clip_id, state_cbor FROM sync_items WHERE sync_row_id = ? AND deleted = 0 AND local_clip_id IS NOT NULL`,
			g.id,
		)
		if err != nil {
			return
		}
		type tracked struct {
			clipID int64
			state  SyncItemState
		}
		var list []tracked
		for itemRows.Next() {
			var cid int64
			var raw []byte
			if err := itemRows.Scan(&cid, &raw); err == nil {
				var st SyncItemState
				if err := UnmarshalSyncMessage(raw, &st); err == nil {
					st.Normalize()
					list = append(list, tracked{clipID: cid, state: st})
				}
			}
		}
		itemRows.Close()

		for _, tr := range list {
			snap, skip, _, err := readClipSyncSnapshotTx(tx, tr.clipID, rootName, sm.maxClipBytes())
			if err != nil || skip {
				continue
			}
			want := map[string]bool{}
			for _, rel := range snap.RelSubtags {
				want[rel] = true
			}
			st := tr.state.Clone()
			changed := false
			hlc := g.clock.Now()
			if st.RelSubtags == nil {
				st.RelSubtags = map[string]SyncSubtagMembership{}
			}
			for rel := range want {
				if cur, ok := st.RelSubtags[rel]; !ok || !cur.Present {
					st.RelSubtags[rel] = SyncSubtagMembership{Present: true, HLC: hlc}
					changed = true
				}
			}
			for rel, cur := range st.RelSubtags {
				if cur.Present && !want[rel] {
					st.RelSubtags[rel] = SyncSubtagMembership{Present: false, HLC: hlc}
					changed = true
				}
			}
			if !changed {
				continue
			}
			var clipPtr *int64
			if len(want) == 0 {
				st.DeleteHLC = HLCMax(st.DeleteHLC, hlc)
				st.DeleteVC = VCMax(st.DeleteVC, st.ContentVC)
			} else {
				cidCopy := tr.clipID
				clipPtr = &cidCopy
			}
			st.Normalize()
			rev++
			if err := upsertSyncItemTx(tx, g.id, clipPtr, rev, st, nowUnix); err != nil {
				return
			}
			bItems = append(bItems, st)
		}

		// If tags moved INTO this subtree, enroll newly arrived clips as well.
		if isIn {
			if err := writeSyncRevAndHLCTx(tx, g.id, rev, g.clock); err != nil {
				return
			}
			eItems, eSubtags, err := enrollLocalSubtreeTx(tx, g.id, rootName, g.clock, sm.nodeID, sm.maxClipBytes(), func(w string) {
				sm.logWarn(g.id, w)
			})
			if err != nil {
				return
			}
			bItems = append(bItems, eItems...)
			bSubtags = append(bSubtags, eSubtags...)
			rev, _ = readSyncRevTx(tx, g.id)
		}
	}

	if len(bItems) == 0 && len(bSubtags) == 0 {
		return
	}
	if err := writeSyncRevAndHLCTx(tx, g.id, rev, g.clock); err != nil {
		return
	}
	if err := tx.Commit(); err != nil {
		return
	}
	sm.broadcastToOtherPeers(g, "", bItems, bSubtags)
	sm.emitSyncUpdated(g.id)
}

func falseStrRel(rootName, tagName string) (string, bool) {
	if tagName == "" {
		return "", false
	}
	return syncRelPath(rootName, tagName)
}

// suppress unused import guards
var _ = bytes.Equal
var _ = json.Marshal
