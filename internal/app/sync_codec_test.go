package app

import (
	"bytes"
	"crypto/rand"
	"strings"
	"testing"
)

func TestSyncInviteEncodeDecodeRoundtrip(t *testing.T) {
	peerA := make([]byte, 32)
	peerB := make([]byte, 32)
	key := make([]byte, 32)
	rand.Read(peerA)
	rand.Read(peerB)
	rand.Read(key)

	s, err := EncodeSyncInvite([][]byte{peerA}, key)
	if err != nil {
		t.Fatalf("EncodeSyncInvite: %v", err)
	}
	if !strings.HasPrefix(s, SyncStringPrefix) {
		t.Fatalf("expected prefix %q, got %q", SyncStringPrefix, s)
	}
	if len(s) > 140 {
		t.Errorf("single-seed invite too long: %d chars > 140 (%s)", len(s), s)
	}

	gotPeers, gotKey, err := DecodeSyncInvite(s)
	if err != nil {
		t.Fatalf("DecodeSyncInvite: %v", err)
	}
	if len(gotPeers) != 1 || !bytes.Equal(gotPeers[0], peerA) {
		t.Fatalf("seed peer mismatch")
	}
	if !bytes.Equal(gotKey, key) {
		t.Fatalf("symkey mismatch")
	}

	// Deduplicates identical seed peers and accepts up to MaxSyncInviteSeedPeers.
	s2, err := EncodeSyncInvite([][]byte{peerA, peerA, peerB}, key)
	if err != nil {
		t.Fatalf("EncodeSyncInvite multi: %v", err)
	}
	gotPeers2, _, err := DecodeSyncInvite("  " + s2 + "\n")
	if err != nil {
		t.Fatalf("DecodeSyncInvite whitespace: %v", err)
	}
	if len(gotPeers2) != 2 || !bytes.Equal(gotPeers2[0], peerA) || !bytes.Equal(gotPeers2[1], peerB) {
		t.Fatalf("expected 2 deduplicated seed peers, got %d", len(gotPeers2))
	}
}

func TestSyncInviteTagHintRoundtripAndBackwardCompat(t *testing.T) {
	peerA := bytes.Repeat([]byte{0x11}, 32)
	key := bytes.Repeat([]byte{0x22}, 32)

	// Without hint: TagHint is empty on decode.
	legacy, err := EncodeSyncInvite([][]byte{peerA}, key)
	if err != nil {
		t.Fatalf("EncodeSyncInvite legacy: %v", err)
	}
	_, _, gotLegacyHint, err := DecodeSyncInviteWithHint(legacy)
	if err != nil {
		t.Fatalf("DecodeSyncInviteWithHint legacy: %v", err)
	}
	if gotLegacyHint != "" {
		t.Fatalf("expected empty legacy hint, got %q", gotLegacyHint)
	}

	// With hint: preserves tag name and remains decodable by DecodeSyncInvite.
	withHint, err := EncodeSyncInvite([][]byte{peerA}, key, "glasnost")
	if err != nil {
		t.Fatalf("EncodeSyncInvite with hint: %v", err)
	}
	gotPeers, gotKey, err := DecodeSyncInvite(withHint)
	if err != nil {
		t.Fatalf("DecodeSyncInvite on hinted invite: %v", err)
	}
	if len(gotPeers) != 1 || !bytes.Equal(gotPeers[0], peerA) || !bytes.Equal(gotKey, key) {
		t.Fatalf("peer/key mismatch on hinted invite")
	}
	_, _, gotHint, err := DecodeSyncInviteWithHint(withHint)
	if err != nil {
		t.Fatalf("DecodeSyncInviteWithHint: %v", err)
	}
	if gotHint != "glasnost" {
		t.Fatalf("expected tag hint %q, got %q", "glasnost", gotHint)
	}

	// Oversized or whitespace-padded hint is trimmed/clamped cleanly.
	longHint := "  " + strings.Repeat("a", 80) + "  "
	clamped, err := EncodeSyncInvite([][]byte{peerA}, key, longHint)
	if err != nil {
		t.Fatalf("EncodeSyncInvite long hint: %v", err)
	}
	_, _, gotClamped, err := DecodeSyncInviteWithHint(clamped)
	if err != nil {
		t.Fatalf("DecodeSyncInviteWithHint clamped: %v", err)
	}
	if len(gotClamped) != 50 {
		t.Fatalf("expected clamped hint length 50, got %d (%q)", len(gotClamped), gotClamped)
	}
}

func TestSyncInviteRejectsInvalid(t *testing.T) {
	p32 := make([]byte, 32)
	k32 := make([]byte, 32)
	if _, err := EncodeSyncInvite(nil, k32); err == nil {
		t.Error("expected error for empty seedPeers")
	}
	if _, err := EncodeSyncInvite([][]byte{make([]byte, 16)}, k32); err == nil {
		t.Error("expected error for short seedPeer")
	}
	if _, err := EncodeSyncInvite([][]byte{p32}, make([]byte, 16)); err == nil {
		t.Error("expected error for short symkey")
	}
	if _, err := EncodeSyncInvite([][]byte{p32, p32, p32, p32}, k32); err == nil {
		t.Error("expected error for > MaxSyncInviteSeedPeers")
	}

	for _, bad := range []string{
		"",
		"mp-share:v1:abc",
		"mp-sync:v1:",
		"mp-sync:v1:!!!not-base64!!!",
		"mp-sync:v1:AQID", // invalid CBOR map
	} {
		if _, _, err := DecodeSyncInvite(bad); err == nil {
			t.Errorf("DecodeSyncInvite(%q) succeeded, expected error", bad)
		}
	}
}

func TestSyncKeyDerivationDomainSeparation(t *testing.T) {
	key := make([]byte, 32)
	rand.Read(key)

	syncID := DeriveSyncID(key)
	encKey := DeriveSyncEncKey(key)
	authKey := DeriveSyncAuthKey(key)
	shareID := DeriveShareID(key)
	cid1 := DeriveSyncRendezvousCID(key)

	if len(syncID) != 16 || len(encKey) != 32 || len(authKey) != 32 {
		t.Fatalf("unexpected derived lengths")
	}
	if bytes.Equal(syncID, shareID) {
		t.Error("sync_id collided with share_id")
	}
	if bytes.Equal(encKey, authKey) || bytes.Equal(encKey, key) || bytes.Equal(authKey, key) {
		t.Error("derived keys must be domain-separated from each other and symkey")
	}
	if !cid1.Defined() {
		t.Error("rendezvous CID undefined")
	}
	// Deterministic.
	if cid1 != DeriveSyncRendezvousCID(key) {
		t.Error("rendezvous CID not deterministic")
	}
}
