package app

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"path"
	"strings"
	"time"

	"github.com/fxamacker/cbor/v2"
)

// SyncMetaEntry is one LWW entry inside a clip's per-key metadata CRDT map.
type SyncMetaEntry struct {
	Value   string `cbor:"1,keyasint"`
	Deleted bool   `cbor:"2,keyasint"`
	HLC     HLC    `cbor:"3,keyasint"`
}

// SyncSubtagMembership is one LWW-Element-Set entry for a relative subtag path
// ("" represents the synced root tag itself; "notes" or "a/b" are subtags).
type SyncSubtagMembership struct {
	Present bool `cbor:"1,keyasint"`
	HLC     HLC  `cbor:"2,keyasint"`
}

// SyncItemState is the complete materialized CRDT state for one clip inside a
// sync group. It contains no clip body bytes; blobs are content-addressed by
// ContentHash and transferred on demand.
type SyncItemState struct {
	ItemUID     [16]byte `cbor:"1,keyasint"`
	CreatedAt   int64    `cbor:"2,keyasint"` // UTC unix seconds (origin timestamp)
	ContentHash [32]byte `cbor:"3,keyasint"`
	ContentType string   `cbor:"4,keyasint"`
	ContentSize uint64   `cbor:"5,keyasint"`
	ContentHLC  HLC      `cbor:"6,keyasint"`
	// ContentVC maps peerPrefixHex -> monotonic content-edit sequence number.
	ContentVC map[string]uint64 `cbor:"7,keyasint"`

	Filename    string `cbor:"8,keyasint"`
	FilenameHLC HLC    `cbor:"9,keyasint"`

	IsArchived  bool `cbor:"10,keyasint"`
	ArchivedHLC HLC  `cbor:"11,keyasint"`

	// ExpiresAt is canonical UTC "2006-01-02 15:04:05", or "" for no expiry.
	ExpiresAt  string `cbor:"12,keyasint"`
	ExpiresHLC HLC    `cbor:"13,keyasint"`

	Metadata   map[string]SyncMetaEntry        `cbor:"14,keyasint"`
	RelSubtags map[string]SyncSubtagMembership `cbor:"15,keyasint"`

	Deleted   bool              `cbor:"16,keyasint"`
	DeleteHLC HLC               `cbor:"17,keyasint"`
	DeleteVC  map[string]uint64 `cbor:"18,keyasint"`
	ReviveHLC HLC               `cbor:"19,keyasint"`
}

// SyncSubtagState tracks a descendant subtag's existence and color so empty
// folders and color changes replicate cleanly across peers.
type SyncSubtagState struct {
	RelPath   string `cbor:"1,keyasint"` // non-empty relative path ("notes", "a/b")
	Color     string `cbor:"2,keyasint"`
	ColorHLC  HLC    `cbor:"3,keyasint"`
	ExistsHLC HLC    `cbor:"4,keyasint"`
	Deleted   bool   `cbor:"5,keyasint"`
	DeleteHLC HLC    `cbor:"6,keyasint"`
}

// canonicalCBOREncMode produces RFC 8949 deterministic CBOR so every peer
// hashes an identical SyncItemState / SyncSubtagState to the exact same bytes.
var canonicalCBOREncMode = func() cbor.EncMode {
	em, err := cbor.CoreDetEncOptions().EncMode()
	if err != nil {
		panic(fmt.Errorf("canonical cbor enc mode: %w", err))
	}
	return em
}()

// SyncVCOrder describes the causal relation between two version vectors.
type SyncVCOrder int

const (
	VCOrderEqual SyncVCOrder = iota
	VCOrderAGreater
	VCOrderBGreater
	VCOrderConcurrent
)

// CompareVC compares two version vectors elementwise.
func CompareVC(a, b map[string]uint64) SyncVCOrder {
	aGreater := false
	bGreater := false
	for k, va := range a {
		if va == 0 {
			continue
		}
		vb := b[k]
		if va > vb {
			aGreater = true
		} else if va < vb {
			bGreater = true
		}
	}
	for k, vb := range b {
		if vb == 0 {
			continue
		}
		if _, ok := a[k]; !ok {
			bGreater = true
		}
	}
	switch {
	case aGreater && bGreater:
		return VCOrderConcurrent
	case aGreater:
		return VCOrderAGreater
	case bGreater:
		return VCOrderBGreater
	default:
		return VCOrderEqual
	}
}

// VCDominatesOrEqual reports whether a >= b componentwise.
func VCDominatesOrEqual(a, b map[string]uint64) bool {
	ord := CompareVC(a, b)
	return ord == VCOrderEqual || ord == VCOrderAGreater
}

// VCMax returns the componentwise maximum of a and b, omitting zero entries.
func VCMax(a, b map[string]uint64) map[string]uint64 {
	out := make(map[string]uint64, len(a)+len(b))
	for k, v := range a {
		if v > 0 {
			out[k] = v
		}
	}
	for k, v := range b {
		if v > out[k] {
			out[k] = v
		}
	}
	return out
}

// CloneVC returns a shallow copy omitting zero entries.
func CloneVC(vc map[string]uint64) map[string]uint64 {
	if len(vc) == 0 {
		return nil
	}
	out := make(map[string]uint64, len(vc))
	for k, v := range vc {
		if v > 0 {
			out[k] = v
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// Clone returns a deep copy of s.
func (s SyncItemState) Clone() SyncItemState {
	out := s
	out.ContentVC = CloneVC(s.ContentVC)
	out.DeleteVC = CloneVC(s.DeleteVC)
	if len(s.Metadata) > 0 {
		out.Metadata = make(map[string]SyncMetaEntry, len(s.Metadata))
		maps.Copy(out.Metadata, s.Metadata)
	} else {
		out.Metadata = nil
	}
	if len(s.RelSubtags) > 0 {
		out.RelSubtags = make(map[string]SyncSubtagMembership, len(s.RelSubtags))
		maps.Copy(out.RelSubtags, s.RelSubtags)
	} else {
		out.RelSubtags = nil
	}
	return out
}

// Normalize canonicalizes empty maps, sanitizes UTF-8 text fields, and
// recomputes the derived Deleted flag so equivalent states hash identically.
func (s *SyncItemState) Normalize() {
	s.ContentType = strings.ToValidUTF8(s.ContentType, "\uFFFD")
	s.Filename = strings.ToValidUTF8(s.Filename, "\uFFFD")
	s.ExpiresAt = strings.ToValidUTF8(s.ExpiresAt, "\uFFFD")
	s.ContentVC = CloneVC(s.ContentVC)
	s.DeleteVC = CloneVC(s.DeleteVC)

	if len(s.Metadata) == 0 {
		s.Metadata = nil
	} else {
		clean := make(map[string]SyncMetaEntry, len(s.Metadata))
		for k, v := range s.Metadata {
			ck := strings.ToValidUTF8(k, "\uFFFD")
			v.Value = strings.ToValidUTF8(v.Value, "\uFFFD")
			if prev, ok := clean[ck]; !ok || compareMetaEntry(v, prev) > 0 {
				clean[ck] = v
			}
		}
		s.Metadata = clean
	}

	if len(s.RelSubtags) == 0 {
		s.RelSubtags = nil
	} else {
		clean := make(map[string]SyncSubtagMembership, len(s.RelSubtags))
		for k, v := range s.RelSubtags {
			ck := strings.ToValidUTF8(k, "\uFFFD")
			if prev, ok := clean[ck]; !ok || compareSubtagMembership(v, prev) > 0 {
				clean[ck] = v
			}
		}
		s.RelSubtags = clean
	}

	s.Deleted = s.computeDeleted()
}

// HasActiveSubtag reports whether at least one relative subtag is Present.
func (s *SyncItemState) HasActiveSubtag() bool {
	for _, m := range s.RelSubtags {
		if m.Present {
			return true
		}
	}
	return false
}

// ActiveRelSubtags returns the active relative subtag paths (including "" for root).
func (s *SyncItemState) ActiveRelSubtags() []string {
	out := make([]string, 0, len(s.RelSubtags))
	for p, m := range s.RelSubtags {
		if m.Present {
			out = append(out, p)
		}
	}
	return out
}

// LiveMetadata returns a plain key->value map of non-deleted metadata keys.
func (s *SyncItemState) LiveMetadata() map[string]string {
	out := make(map[string]string, len(s.Metadata))
	for k, e := range s.Metadata {
		if !e.Deleted {
			out[k] = e.Value
		}
	}
	return out
}

// ContentHashHex returns the lowercase 64-char hex form matching clips.content_hash.
func (s *SyncItemState) ContentHashHex() string {
	return hex.EncodeToString(s.ContentHash[:])
}

// computeDeleted enforces edit-wins-over-concurrent-delete without mutating
// RelSubtags (keeping RelSubtags a pure associative join-semilattice):
//   - If DeleteHLC is non-zero AND DeleteVC >= ContentVC AND DeleteHLC >= ReviveHLC,
//     the item is deleted.
//   - Otherwise, if a concurrent content edit or explicit revive beat DeleteHLC/DeleteVC,
//     the item stays live even if RelSubtags currently has no Present entries
//     (materialization falls back to the local root tag).
//   - Otherwise (never deleted), the item is live iff HasActiveSubtag() is true.
func (s *SyncItemState) computeDeleted() bool {
	deleteCoversContent := !s.DeleteHLC.IsZero() &&
		VCDominatesOrEqual(s.DeleteVC, s.ContentVC) &&
		s.DeleteHLC.Compare(s.ReviveHLC) >= 0
	if deleteCoversContent {
		return true
	}
	if !s.HasActiveSubtag() {
		if !s.DeleteHLC.IsZero() {
			return false
		}
		return true
	}
	return false
}

// CanonicalBytes encodes s using deterministic RFC 8949 CBOR.
func (s SyncItemState) CanonicalBytes() ([]byte, error) {
	s.Normalize()
	return canonicalCBOREncMode.Marshal(s)
}

// StateHash returns the 32-byte SHA-256 of s's canonical encoding.
func (s SyncItemState) StateHash() ([32]byte, error) {
	b, err := s.CanonicalBytes()
	if err != nil {
		return [32]byte{}, err
	}
	return sha256.Sum256(b), nil
}

// AllHLCs returns every HLC embedded in s for remote drift validation.
func (s *SyncItemState) AllHLCs() []HLC {
	out := make([]HLC, 0, 6+len(s.Metadata)+len(s.RelSubtags))
	out = append(out, s.ContentHLC, s.FilenameHLC, s.ArchivedHLC, s.ExpiresHLC, s.DeleteHLC, s.ReviveHLC)
	for _, e := range s.Metadata {
		out = append(out, e.HLC)
	}
	for _, m := range s.RelSubtags {
		out = append(out, m.HLC)
	}
	return out
}

// isValidVCPeerKey verifies a compact version-vector key is 16 lowercase hex chars.
func isValidVCPeerKey(k string) bool {
	if len(k) != 16 {
		return false
	}
	for i := 0; i < 16; i++ {
		c := k[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

// ValidateSyncItemState checks wire-safety bounds on an untrusted remote state.
func ValidateSyncItemState(s *SyncItemState) error {
	if s.ItemUID == ([16]byte{}) {
		return fmt.Errorf("sync item has empty item_uid")
	}
	if s.ContentSize > MaxSyncableClipBytes {
		return fmt.Errorf("sync item declares %d bytes (max %d)", s.ContentSize, MaxSyncableClipBytes)
	}
	if len(s.ContentVC) > MaxSyncReceiveVCEntries || len(s.DeleteVC) > MaxSyncReceiveVCEntries {
		return fmt.Errorf("sync item version vector exceeds %d entries", MaxSyncReceiveVCEntries)
	}
	for k := range s.ContentVC {
		if !isValidVCPeerKey(k) {
			return fmt.Errorf("sync item has invalid content_vc peer key %q", k)
		}
	}
	for k := range s.DeleteVC {
		if !isValidVCPeerKey(k) {
			return fmt.Errorf("sync item has invalid delete_vc peer key %q", k)
		}
	}
	if len(s.Metadata) > MaxSyncReceiveMetadataEntries {
		return fmt.Errorf("sync item metadata exceeds %d entries", MaxSyncReceiveMetadataEntries)
	}
	if len(s.RelSubtags) > MaxSyncReceiveSubtagsPerItem {
		return fmt.Errorf("sync item subtags exceed %d entries", MaxSyncReceiveSubtagsPerItem)
	}
	if s.ExpiresAt != "" {
		if _, err := time.Parse("2006-01-02 15:04:05", s.ExpiresAt); err != nil {
			return fmt.Errorf("sync item has invalid expires_at %q: %w", s.ExpiresAt, err)
		}
	}
	headerBytes := len(s.Filename) + len(s.ContentType) + len(s.ExpiresAt) +
		len(s.ContentVC)*24 + len(s.DeleteVC)*24
	for k, v := range s.Metadata {
		headerBytes += len(k) + len(v.Value)
	}
	for rel := range s.RelSubtags {
		headerBytes += len(rel)
	}
	if headerBytes > MaxSyncHeaderFieldBytes {
		return fmt.Errorf("sync item header fields %d bytes exceed %d-byte cap", headerBytes, MaxSyncHeaderFieldBytes)
	}
	for rel := range s.RelSubtags {
		if rel != "" {
			trimmed, err := validateTagName(rel)
			if err != nil || trimmed != rel {
				return fmt.Errorf("invalid relative subtag %q", rel)
			}
		}
	}
	return nil
}

// DeriveConflictUID deterministically computes the 16-byte item_uid for a
// conflict copy so every peer encountering the same concurrent edit produces
// the exact same conflict item with zero duplicates.
func DeriveConflictUID(syncID []byte, origUID [16]byte, loserContentHLC HLC, loserContentHash [32]byte) [16]byte {
	h := sha256.New()
	h.Write([]byte(syncDomainConflict))
	h.Write(syncID)
	h.Write(origUID[:])
	hlcBytes := loserContentHLC.Bytes()
	h.Write(hlcBytes[:])
	h.Write(loserContentHash[:])
	sum := h.Sum(nil)
	var out [16]byte
	copy(out[:], sum[:16])
	return out
}

// FormatConflictFilename builds a deterministic conflict filename preserving
// any extension: "notes.md" -> "notes (conflict a3f9c1 2026-12-31).md".
func FormatConflictFilename(origFilename string, loserHLC HLC) string {
	shortPeer := DeriveSyncPeerShortLabel(loserHLC.NodeID)
	dateStr := time.UnixMilli(int64(loserHLC.WallMS)).UTC().Format("2006-01-02")
	suffix := fmt.Sprintf(" (conflict %s %s)", shortPeer, dateStr)

	name := strings.TrimSpace(origFilename)
	if name == "" {
		return "clip" + suffix
	}
	ext := path.Ext(name)
	// Treat a leading-dot filename like ".gitignore" as having no extension.
	if ext == "" || ext == name {
		return name + suffix
	}
	stem := strings.TrimSuffix(name, ext)
	return stem + suffix + ext
}

// MergeItemResult holds the deterministic output of merging two SyncItemStates.
type MergeItemResult struct {
	Merged SyncItemState
	// ConflictCopy is non-nil iff a concurrent divergent content edit occurred.
	// It is a brand-new SyncItemState with deterministic ItemUID ready to be
	// inserted/merged into the same sync group.
	ConflictCopy *SyncItemState
	// Changed reports whether Merged differs from local.
	Changed bool
	// ContentChanged reports whether Merged's ContentHash or ContentType differs
	// from local's (so the caller knows whether a blob update/fetch is required).
	ContentChanged bool
}

// MergeItemState deterministically merges local and remote states for the same
// item_uid inside syncID. The merge is commutative, associative, and idempotent.
func MergeItemState(syncID []byte, local, remote SyncItemState) MergeItemResult {
	local.Normalize()
	remote.Normalize()

	localHash, _ := local.StateHash()

	out := SyncItemState{
		ItemUID: local.ItemUID,
	}
	// Preserve earliest non-zero origin CreatedAt.
	switch {
	case local.CreatedAt == 0:
		out.CreatedAt = remote.CreatedAt
	case remote.CreatedAt == 0:
		out.CreatedAt = local.CreatedAt
	case local.CreatedAt <= remote.CreatedAt:
		out.CreatedAt = local.CreatedAt
	default:
		out.CreatedAt = remote.CreatedAt
	}

	// 0. Merge delete/revive registers FIRST so content conflict resolution
	// never selects a deleted (unfetchable) revision over a live concurrent edit.
	out.DeleteHLC = HLCMax(local.DeleteHLC, remote.DeleteHLC)
	out.DeleteVC = VCMax(local.DeleteVC, remote.DeleteVC)
	out.ReviveHLC = HLCMax(local.ReviveHLC, remote.ReviveHLC)

	isCoveredByDelete := func(vc map[string]uint64) bool {
		return !out.DeleteHLC.IsZero() &&
			VCDominatesOrEqual(out.DeleteVC, vc) &&
			out.DeleteHLC.Compare(out.ReviveHLC) >= 0
	}

	// 1. Content merge (causal version vector + conflict copy on concurrent divergence).
	var conflictCopy *SyncItemState
	vcOrd := CompareVC(local.ContentVC, remote.ContentVC)
	resolveDivergent := func(mergedVC map[string]uint64) {
		localCovered := isCoveredByDelete(local.ContentVC)
		remoteCovered := isCoveredByDelete(remote.ContentVC)
		switch {
		case localCovered && !remoteCovered:
			copyContentFields(&out, remote)
			out.ContentVC = mergedVC
		case remoteCovered && !localCovered:
			copyContentFields(&out, local)
			out.ContentVC = mergedVC
		case localCovered && remoteCovered:
			if compareContentRev(local, remote) >= 0 {
				copyContentFields(&out, local)
			} else {
				copyContentFields(&out, remote)
			}
			out.ContentVC = mergedVC
		default:
			var winner, loser SyncItemState
			if compareContentRev(local, remote) >= 0 {
				winner, loser = local, remote
			} else {
				winner, loser = remote, local
			}
			copyContentFields(&out, winner)
			out.ContentVC = mergedVC
			cc := buildConflictCopy(syncID, local.ItemUID, loser)
			conflictCopy = &cc
		}
	}

	switch vcOrd {
	case VCOrderEqual:
		mergedVC := VCMax(local.ContentVC, remote.ContentVC)
		if local.ContentHash == remote.ContentHash && local.ContentType == remote.ContentType {
			if compareContentRev(local, remote) >= 0 {
				copyContentFields(&out, local)
			} else {
				copyContentFields(&out, remote)
			}
			out.ContentVC = mergedVC
		} else {
			// Divergent bytes with identical VC (e.g. after backup restore "takeover"):
			// preserve both edits instead of silently overwriting one.
			resolveDivergent(mergedVC)
		}
	case VCOrderAGreater:
		copyContentFields(&out, local)
		out.ContentVC = CloneVC(local.ContentVC)
	case VCOrderBGreater:
		copyContentFields(&out, remote)
		out.ContentVC = CloneVC(remote.ContentVC)
	case VCOrderConcurrent:
		mergedVC := VCMax(local.ContentVC, remote.ContentVC)
		if local.ContentHash == remote.ContentHash && local.ContentType == remote.ContentType {
			// Identical offline edits: no conflict copy needed.
			if compareContentRev(local, remote) >= 0 {
				copyContentFields(&out, local)
			} else {
				copyContentFields(&out, remote)
			}
			out.ContentVC = mergedVC
		} else {
			resolveDivergent(mergedVC)
		}
	}

	// 2. Scalar LWW registers.
	if mergeLWWString(local.Filename, local.FilenameHLC, remote.Filename, remote.FilenameHLC, &out.Filename, &out.FilenameHLC) {
		// handled
	}
	mergeLWWBool(local.IsArchived, local.ArchivedHLC, remote.IsArchived, remote.ArchivedHLC, &out.IsArchived, &out.ArchivedHLC)
	mergeLWWString(local.ExpiresAt, local.ExpiresHLC, remote.ExpiresAt, remote.ExpiresHLC, &out.ExpiresAt, &out.ExpiresHLC)

	// 3. Per-key LWW metadata map.
	if len(local.Metadata) > 0 || len(remote.Metadata) > 0 {
		out.Metadata = make(map[string]SyncMetaEntry, len(local.Metadata)+len(remote.Metadata))
		for k, v := range local.Metadata {
			out.Metadata[k] = v
		}
		for k, rv := range remote.Metadata {
			lv, exists := out.Metadata[k]
			if !exists || compareMetaEntry(rv, lv) > 0 {
				out.Metadata[k] = rv
			}
		}
	}

	// 4. Per-path LWW-Element-Set for relative subtags.
	if len(local.RelSubtags) > 0 || len(remote.RelSubtags) > 0 {
		out.RelSubtags = make(map[string]SyncSubtagMembership, len(local.RelSubtags)+len(remote.RelSubtags))
		for k, v := range local.RelSubtags {
			out.RelSubtags[k] = v
		}
		for k, rv := range remote.RelSubtags {
			lv, exists := out.RelSubtags[k]
			if !exists || compareSubtagMembership(rv, lv) > 0 {
				out.RelSubtags[k] = rv
			}
		}
	}

	out.Normalize()
	mergedHash, _ := out.StateHash()

	return MergeItemResult{
		Merged:         out,
		ConflictCopy:   conflictCopy,
		Changed:        mergedHash != localHash,
		ContentChanged: out.ContentHash != local.ContentHash || out.ContentType != local.ContentType,
	}
}

func copyContentFields(dst *SyncItemState, src SyncItemState) {
	dst.ContentHash = src.ContentHash
	dst.ContentType = src.ContentType
	dst.ContentSize = src.ContentSize
	dst.ContentHLC = src.ContentHLC
}

func compareContentRev(a, b SyncItemState) int {
	if c := a.ContentHLC.Compare(b.ContentHLC); c != 0 {
		return c
	}
	if c := bytes.Compare(a.ContentHash[:], b.ContentHash[:]); c != 0 {
		return c
	}
	if c := strings.Compare(a.ContentType, b.ContentType); c != 0 {
		return c
	}
	if a.ContentSize < b.ContentSize {
		return -1
	}
	if a.ContentSize > b.ContentSize {
		return 1
	}
	return 0
}

func mergeLWWString(aVal string, aHLC HLC, bVal string, bHLC HLC, outVal *string, outHLC *HLC) bool {
	c := aHLC.Compare(bHLC)
	if c > 0 || (c == 0 && aVal >= bVal) {
		*outVal = aVal
		*outHLC = aHLC
		return false
	}
	*outVal = bVal
	*outHLC = bHLC
	return true
}

func mergeLWWBool(aVal bool, aHLC HLC, bVal bool, bHLC HLC, outVal *bool, outHLC *HLC) {
	c := aHLC.Compare(bHLC)
	if c > 0 || (c == 0 && (aVal || !bVal)) {
		*outVal = aVal
		*outHLC = aHLC
		return
	}
	*outVal = bVal
	*outHLC = bHLC
}

func compareMetaEntry(a, b SyncMetaEntry) int {
	if c := a.HLC.Compare(b.HLC); c != 0 {
		return c
	}
	if a.Deleted != b.Deleted {
		if a.Deleted {
			return 1
		}
		return -1
	}
	return strings.Compare(a.Value, b.Value)
}

func compareSubtagMembership(a, b SyncSubtagMembership) int {
	if c := a.HLC.Compare(b.HLC); c != 0 {
		return c
	}
	// Add-wins on exact HLC tie.
	if a.Present != b.Present {
		if a.Present {
			return 1
		}
		return -1
	}
	return 0
}

// buildConflictCopy constructs the deterministic conflict item for a losing
// concurrent content revision. Using a fixed initial ContentVC ({author: 1})
// ensures 3-way and N-way merges produce identical conflict items regardless of
// merge order.
func buildConflictCopy(syncID []byte, origUID [16]byte, loser SyncItemState) SyncItemState {
	uid := DeriveConflictUID(syncID, origUID, loser.ContentHLC, loser.ContentHash)
	authorPrefix := DeriveSyncPeerPrefixHex(loser.ContentHLC.NodeID)

	fnHLC := loser.FilenameHLC
	if fnHLC.IsZero() {
		fnHLC = loser.ContentHLC
	}
	archHLC := loser.ArchivedHLC
	if archHLC.IsZero() {
		archHLC = loser.ContentHLC
	}
	expHLC := loser.ExpiresHLC
	if expHLC.IsZero() {
		expHLC = loser.ContentHLC
	}

	subtags := make(map[string]SyncSubtagMembership, len(loser.RelSubtags))
	hasLive := false
	for p, m := range loser.RelSubtags {
		if m.Present {
			hasLive = true
			subtags[p] = m
		}
	}
	if !hasLive {
		subtags[""] = SyncSubtagMembership{Present: true, HLC: loser.ContentHLC}
	}

	var meta map[string]SyncMetaEntry
	if len(loser.Metadata) > 0 {
		meta = make(map[string]SyncMetaEntry, len(loser.Metadata))
		maps.Copy(meta, loser.Metadata)
	}

	cc := SyncItemState{
		ItemUID:     uid,
		CreatedAt:   loser.CreatedAt,
		ContentHash: loser.ContentHash,
		ContentType: loser.ContentType,
		ContentSize: loser.ContentSize,
		ContentHLC:  loser.ContentHLC,
		ContentVC:   map[string]uint64{authorPrefix: 1},
		Filename:    FormatConflictFilename(loser.Filename, loser.ContentHLC),
		FilenameHLC: fnHLC,
		IsArchived:  loser.IsArchived,
		ArchivedHLC: archHLC,
		ExpiresAt:   loser.ExpiresAt,
		ExpiresHLC:  expHLC,
		Metadata:    meta,
		RelSubtags:  subtags,
		Deleted:     false,
	}
	cc.Normalize()
	return cc
}

// --- Subtag CRDT ---

// Normalize sanitizes text fields and recomputes Deleted for s.
func (s *SyncSubtagState) Normalize() {
	s.RelPath = strings.ToValidUTF8(s.RelPath, "\uFFFD")
	s.Color = strings.ToValidUTF8(s.Color, "\uFFFD")
	// Add-wins on equal HLC.
	s.Deleted = !s.DeleteHLC.IsZero() && s.DeleteHLC.Compare(s.ExistsHLC) > 0
}

// CanonicalBytes encodes s using deterministic RFC 8949 CBOR.
func (s SyncSubtagState) CanonicalBytes() ([]byte, error) {
	s.Normalize()
	return canonicalCBOREncMode.Marshal(s)
}

// StateHash returns the 32-byte SHA-256 of s's canonical encoding.
func (s SyncSubtagState) StateHash() ([32]byte, error) {
	b, err := s.CanonicalBytes()
	if err != nil {
		return [32]byte{}, err
	}
	return sha256.Sum256(b), nil
}

// AllHLCs returns every HLC embedded in s.
func (s *SyncSubtagState) AllHLCs() []HLC {
	return []HLC{s.ColorHLC, s.ExistsHLC, s.DeleteHLC}
}

// ValidateSyncSubtagState validates wire safety for a remote subtag record.
func ValidateSyncSubtagState(s *SyncSubtagState) error {
	if s.RelPath == "" {
		return fmt.Errorf("sync subtag has empty rel_path")
	}
	trimmed, err := validateTagName(s.RelPath)
	if err != nil || trimmed != s.RelPath {
		return fmt.Errorf("invalid sync subtag %q", s.RelPath)
	}
	if s.Color != "" && !isValidTagColor(s.Color) {
		return fmt.Errorf("invalid sync subtag color %q", s.Color)
	}
	return nil
}

// MergeSubtagState deterministically merges local and remote subtag records.
func MergeSubtagState(local, remote SyncSubtagState) (SyncSubtagState, bool) {
	local.Normalize()
	remote.Normalize()
	localHash, _ := local.StateHash()

	out := SyncSubtagState{
		RelPath:   local.RelPath,
		ExistsHLC: HLCMax(local.ExistsHLC, remote.ExistsHLC),
		DeleteHLC: HLCMax(local.DeleteHLC, remote.DeleteHLC),
	}
	mergeLWWString(local.Color, local.ColorHLC, remote.Color, remote.ColorHLC, &out.Color, &out.ColorHLC)
	out.Normalize()
	mergedHash, _ := out.StateHash()
	return out, mergedHash != localHash
}

// XORStateDigest XORs a slice of 32-byte state hashes into one order-independent
// group digest for O(1) convergence checks during hello/checkpoint.
func XORStateDigest(hashes [][32]byte) [32]byte {
	var out [32]byte
	for _, h := range hashes {
		for i := 0; i < 32; i++ {
			out[i] ^= h[i]
		}
	}
	return out
}
