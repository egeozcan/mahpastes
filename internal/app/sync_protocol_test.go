package app

import (
	"bytes"
	"crypto/rand"
	"testing"

	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/peer"
)

func testPeerID(t *testing.T) peer.ID {
	t.Helper()
	priv, _, err := crypto.GenerateEd25519Key(rand.Reader)
	if err != nil {
		t.Fatalf("GenerateEd25519Key: %v", err)
	}
	return PeerIDFromPrivKey(priv)
}

func TestSyncMutualHandshakeAndPeerBinding(t *testing.T) {
	symkey := make([]byte, 32)
	rand.Read(symkey)
	syncID := DeriveSyncID(symkey)
	authKey := DeriveSyncAuthKey(symkey)

	peerA := testPeerID(t)
	peerB := testPeerID(t)
	peerEvil := testPeerID(t)

	initWire, nonceA, err := BuildSyncInitHandshake(authKey, syncID, peerA, peerB)
	if err != nil {
		t.Fatalf("BuildSyncInitHandshake: %v", err)
	}
	parsedInit, err := ParseSyncInitHandshake(initWire)
	if err != nil {
		t.Fatalf("ParseSyncInitHandshake: %v", err)
	}
	if err := VerifySyncInitHandshake(authKey, parsedInit, peerA, peerB); err != nil {
		t.Fatalf("VerifySyncInitHandshake: %v", err)
	}
	// Wrong peer ID (relay/reflection attempt) must fail.
	if err := VerifySyncInitHandshake(authKey, parsedInit, peerEvil, peerB); err == nil {
		t.Error("expected handshake failure for wrong initiator peer")
	}
	if err := VerifySyncInitHandshake(authKey, parsedInit, peerA, peerEvil); err == nil {
		t.Error("expected handshake failure for wrong responder peer")
	}
	// Wrong key must fail.
	wrongKey := make([]byte, 32)
	rand.Read(wrongKey)
	if err := VerifySyncInitHandshake(wrongKey, parsedInit, peerA, peerB); err == nil {
		t.Error("expected handshake failure for wrong authKey")
	}

	respWire, nonceB, err := BuildSyncRespHandshake(authKey, syncID, peerB, peerA, nonceA)
	if err != nil {
		t.Fatalf("BuildSyncRespHandshake: %v", err)
	}
	parsedResp, err := ParseSyncRespHandshake(respWire)
	if err != nil {
		t.Fatalf("ParseSyncRespHandshake: %v", err)
	}
	if err := VerifySyncRespHandshake(authKey, syncID, peerB, peerA, nonceA, parsedResp); err != nil {
		t.Fatalf("VerifySyncRespHandshake: %v", err)
	}
	if err := VerifySyncRespHandshake(authKey, syncID, peerB, peerEvil, nonceA, parsedResp); err == nil {
		t.Error("expected responder handshake failure for wrong peer")
	}
	if bytes.Equal(nonceA, nonceB) {
		t.Error("nonces unexpectedly equal")
	}
}

func TestSyncSessionCipherDirectionAndReplayProtection(t *testing.T) {
	symkey := make([]byte, 32)
	rand.Read(symkey)
	syncID := DeriveSyncID(symkey)
	encKey := DeriveSyncEncKey(symkey)
	nonceA, nonceB := make([]byte, 16), make([]byte, 16)
	rand.Read(nonceA)
	rand.Read(nonceB)

	keyI2R, keyR2I := DeriveSyncSessionKeys(encKey, nonceA, nonceB)
	if bytes.Equal(keyI2R, keyR2I) {
		t.Fatal("directional keys must differ")
	}

	initCipher, err := NewSyncSessionCipher(syncID, keyI2R, keyR2I, SyncDirInitToResp, SyncDirRespToInit)
	if err != nil {
		t.Fatalf("initCipher: %v", err)
	}
	respCipher, err := NewSyncSessionCipher(syncID, keyR2I, keyI2R, SyncDirRespToInit, SyncDirInitToResp)
	if err != nil {
		t.Fatalf("respCipher: %v", err)
	}

	// Bidirectional roundtrip.
	msg1, _ := MarshalSyncMessage(SyncPingMsg{Kind: SyncKindPing, TS: 123})
	f1, err := initCipher.SealFrame(msg1)
	if err != nil {
		t.Fatalf("SealFrame 1: %v", err)
	}
	f2, err := initCipher.SealFrame([]byte("second"))
	if err != nil {
		t.Fatalf("SealFrame 2: %v", err)
	}

	// Receiving in order succeeds.
	pt1, err := respCipher.ReadAndOpenFrame(bytes.NewReader(f1))
	if err != nil || !bytes.Equal(pt1, msg1) {
		t.Fatalf("ReadAndOpenFrame 1 failed: %v", err)
	}
	// Replaying f1 at seq=2 must fail GCM authentication!
	if _, err := respCipher.ReadAndOpenFrame(bytes.NewReader(f1)); err == nil {
		t.Fatal("replayed frame must fail GCM open")
	}

	// Reflecting f1 back to initiator must fail (wrong key + direction byte).
	if _, err := initCipher.ReadAndOpenFrame(bytes.NewReader(f1)); err == nil {
		t.Fatal("reflected frame must fail GCM open")
	}

	// f2 cannot be decrypted after seq drifted; fresh session decrypts f1 then f2 cleanly.
	respCipher2, _ := NewSyncSessionCipher(syncID, keyR2I, keyI2R, SyncDirRespToInit, SyncDirInitToResp)
	if _, err := respCipher2.ReadAndOpenFrame(bytes.NewReader(f1)); err != nil {
		t.Fatalf("fresh open f1: %v", err)
	}
	pt2, err := respCipher2.ReadAndOpenFrame(bytes.NewReader(f2))
	if err != nil || string(pt2) != "second" {
		t.Fatalf("fresh open f2: %v %q", err, pt2)
	}
}

// Regression test for P1-3: SealFrame error must NOT advance txSeq and desync the session.
func TestSyncSessionCipherOversizedFrameDoesNotDesync(t *testing.T) {
	symkey := make([]byte, 32)
	rand.Read(symkey)
	syncID := DeriveSyncID(symkey)
	encKey := DeriveSyncEncKey(symkey)
	nA, nB := make([]byte, 16), make([]byte, 16)
	rand.Read(nA)
	rand.Read(nB)
	k1, k2 := DeriveSyncSessionKeys(encKey, nA, nB)

	tx, _ := NewSyncSessionCipher(syncID, k1, k2, SyncDirInitToResp, SyncDirRespToInit)
	rx, _ := NewSyncSessionCipher(syncID, k2, k1, SyncDirRespToInit, SyncDirInitToResp)

	// Oversized frame fails BEFORE incrementing txSeq.
	tooBig := make([]byte, MaxSyncFrameLen+1)
	if _, err := tx.SealFrame(tooBig); err == nil {
		t.Fatal("expected error for oversized frame")
	}

	// Next valid frame still decrypts cleanly at seq=1!
	okFrame, err := tx.SealFrame([]byte("still-in-sync"))
	if err != nil {
		t.Fatalf("SealFrame valid: %v", err)
	}
	pt, err := rx.ReadAndOpenFrame(bytes.NewReader(okFrame))
	if err != nil || string(pt) != "still-in-sync" {
		t.Fatalf("ReadAndOpenFrame after oversized error failed: %v %q", err, pt)
	}
}
