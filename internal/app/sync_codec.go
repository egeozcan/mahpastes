package app

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"

	"github.com/fxamacker/cbor/v2"
	"github.com/ipfs/go-cid"
	mh "github.com/multiformats/go-multihash"
)

// syncInvitePayload is the CBOR payload inside an mp-sync:v1: invite string.
// Integer keys keep the string compact (~120 chars for 1 seed peer, QR-friendly).
// Key 3 (TagHint) is optional and ignored by older clients.
type syncInvitePayload struct {
	SeedPeers [][]byte `cbor:"1,keyasint"`
	Key       []byte   `cbor:"2,keyasint"`
	TagHint   string   `cbor:"3,keyasint,omitempty"`
}

func sanitizeInviteTagHint(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	runes := []rune(trimmed)
	if len(runes) > 50 {
		trimmed = strings.TrimSpace(string(runes[:50]))
	}
	return trimmed
}

// EncodeSyncInvite builds "mp-sync:v1:<base64url(CBOR{seed_peers, key, tag_hint?})>".
func EncodeSyncInvite(seedPeers [][]byte, symkey []byte, tagHint ...string) (string, error) {
	if len(symkey) != 32 {
		return "", fmt.Errorf("symkey must be 32 bytes (got %d)", len(symkey))
	}
	if len(seedPeers) == 0 || len(seedPeers) > MaxSyncInviteSeedPeers {
		return "", fmt.Errorf("seed_peers must contain 1..%d entries (got %d)", MaxSyncInviteSeedPeers, len(seedPeers))
	}
	dedup := make([][]byte, 0, len(seedPeers))
	for i, sp := range seedPeers {
		if len(sp) != 32 {
			return "", fmt.Errorf("seed_peers[%d] must be 32 bytes (got %d)", i, len(sp))
		}
		dup := false
		for _, prev := range dedup {
			if bytes.Equal(prev, sp) {
				dup = true
				break
			}
		}
		if !dup {
			dedup = append(dedup, append([]byte(nil), sp...))
		}
	}
	hint := ""
	if len(tagHint) > 0 {
		hint = sanitizeInviteTagHint(tagHint[0])
	}
	body, err := cbor.Marshal(syncInvitePayload{
		SeedPeers: dedup,
		Key:       symkey,
		TagHint:   hint,
	})
	if err != nil {
		return "", fmt.Errorf("cbor marshal sync invite: %w", err)
	}
	return SyncStringPrefix + base64.RawURLEncoding.EncodeToString(body), nil
}

// DecodeSyncInvite parses an mp-sync:v1: string and returns deduplicated
// 32-byte raw Ed25519 seed public keys plus the 32-byte symkey.
func DecodeSyncInvite(s string) (seedPeers [][]byte, symkey []byte, err error) {
	seedPeers, symkey, _, err = DecodeSyncInviteWithHint(s)
	return seedPeers, symkey, err
}

// DecodeSyncInviteWithHint parses an mp-sync:v1: string and returns seed peers,
// symkey, and the optional sender tag hint (empty when absent).
func DecodeSyncInviteWithHint(s string) (seedPeers [][]byte, symkey []byte, tagHint string, err error) {
	s = strings.TrimSpace(s)
	if len(s) > MaxSyncInviteBytes {
		return nil, nil, "", errors.New("invalid sync invite: string too long")
	}
	if !strings.HasPrefix(s, SyncStringPrefix) {
		return nil, nil, "", errors.New("invalid sync invite: missing prefix")
	}
	rest := strings.TrimPrefix(s, SyncStringPrefix)
	if rest == "" {
		return nil, nil, "", errors.New("invalid sync invite: empty payload")
	}
	body, err := base64.RawURLEncoding.DecodeString(rest)
	if err != nil {
		return nil, nil, "", fmt.Errorf("invalid sync invite: base64: %w", err)
	}
	var p syncInvitePayload
	if err := cbor.Unmarshal(body, &p); err != nil {
		return nil, nil, "", fmt.Errorf("invalid sync invite: cbor: %w", err)
	}
	if len(p.Key) != 32 {
		return nil, nil, "", errors.New("invalid sync invite: wrong key size")
	}
	if len(p.SeedPeers) == 0 || len(p.SeedPeers) > MaxSyncInviteSeedPeers {
		return nil, nil, "", fmt.Errorf("invalid sync invite: expected 1..%d seed peers", MaxSyncInviteSeedPeers)
	}
	dedup := make([][]byte, 0, len(p.SeedPeers))
	for _, sp := range p.SeedPeers {
		if len(sp) != 32 {
			return nil, nil, "", errors.New("invalid sync invite: wrong seed peer size")
		}
		dup := false
		for _, prev := range dedup {
			if bytes.Equal(prev, sp) {
				dup = true
				break
			}
		}
		if !dup {
			dedup = append(dedup, append([]byte(nil), sp...))
		}
	}
	return dedup, append([]byte(nil), p.Key...), sanitizeInviteTagHint(p.TagHint), nil
}

func deriveSyncHash(domain string, symkey []byte) [32]byte {
	h := sha256.New()
	h.Write([]byte(domain))
	h.Write(symkey)
	var out [32]byte
	h.Sum(out[:0])
	return out
}

// DeriveSyncID returns the 16-byte public identifier for a sync group.
func DeriveSyncID(symkey []byte) []byte {
	sum := deriveSyncHash(syncDomainID, symkey)
	out := make([]byte, 16)
	copy(out, sum[:16])
	return out
}

// DeriveSyncEncKey returns the 32-byte base encryption key for a sync group.
func DeriveSyncEncKey(symkey []byte) []byte {
	sum := deriveSyncHash(syncDomainEnc, symkey)
	out := make([]byte, 32)
	copy(out, sum[:])
	return out
}

// DeriveSyncAuthKey returns the 32-byte mutual-handshake HMAC key.
func DeriveSyncAuthKey(symkey []byte) []byte {
	sum := deriveSyncHash(syncDomainAuth, symkey)
	out := make([]byte, 32)
	copy(out, sum[:])
	return out
}

// DeriveSyncRendezvousCID returns an opaque CIDv1 used for Kademlia DHT
// Provide / FindProviders mesh discovery. Observers cannot derive symkey,
// sync_id, enc_key, or auth_key from this CID.
func DeriveSyncRendezvousCID(symkey []byte) cid.Cid {
	raw := deriveSyncHash(syncDomainRendezvous, symkey)
	mhash, err := mh.Encode(raw[:], mh.SHA2_256)
	if err != nil {
		// SHA2_256 with 32 bytes cannot fail.
		panic(fmt.Errorf("multihash encode: %w", err))
	}
	return cid.NewCidV1(cid.Raw, mhash)
}

// DeriveSyncPeerPrefixHex returns a stable 16-char lowercase hex identifier
// (first 8 bytes of SHA-256(nodeID)) for compact version-vector map keys.
func DeriveSyncPeerPrefixHex(nodeID [32]byte) string {
	sum := sha256.Sum256(nodeID[:])
	return hex.EncodeToString(sum[:8])
}

// DeriveSyncPeerShortLabel returns a 6-char lowercase hex label for conflict
// filenames (first 3 bytes of SHA-256(nodeID)).
func DeriveSyncPeerShortLabel(nodeID [32]byte) string {
	sum := sha256.Sum256(nodeID[:])
	return hex.EncodeToString(sum[:3])
}
