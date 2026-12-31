package app

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"

	"github.com/fxamacker/cbor/v2"
	"github.com/libp2p/go-libp2p/core/peer"
)

// Handshake wire sizes.
const (
	SyncInitHandshakeLen = 16 + 16 + 32 // sync_id || nonce_A || hmac_A
	SyncRespHandshakeLen = 16 + 32      // nonce_B || hmac_B
)

// SyncInitHandshake is the initiator's opening 64-byte handshake message.
type SyncInitHandshake struct {
	SyncID  []byte // 16
	NonceA  []byte // 16
	ProofMA []byte // 32
}

// SyncRespHandshake is the responder's 48-byte mutual-auth reply.
type SyncRespHandshake struct {
	NonceB  []byte // 16
	ProofMB []byte // 32
}

func writeLenPrefixed(w io.Writer, b []byte) {
	var lenBuf [4]byte
	binary.BigEndian.PutUint32(lenBuf[:], uint32(len(b)))
	_, _ = w.Write(lenBuf[:])
	_, _ = w.Write(b)
}

func computeSyncInitMAC(authKey, syncID []byte, initPeer, respPeer peer.ID, nonceA []byte) []byte {
	h := hmac.New(sha256.New, authKey)
	h.Write([]byte(syncDomainInitMAC))
	h.Write(syncID)
	writeLenPrefixed(h, []byte(initPeer))
	writeLenPrefixed(h, []byte(respPeer))
	h.Write(nonceA)
	return h.Sum(nil)
}

func computeSyncRespMAC(authKey, syncID []byte, respPeer, initPeer peer.ID, nonceA, nonceB []byte) []byte {
	h := hmac.New(sha256.New, authKey)
	h.Write([]byte(syncDomainRespMAC))
	h.Write(syncID)
	writeLenPrefixed(h, []byte(respPeer))
	writeLenPrefixed(h, []byte(initPeer))
	h.Write(nonceA)
	h.Write(nonceB)
	return h.Sum(nil)
}

// BuildSyncInitHandshake creates the 64-byte initiator handshake message and
// returns both the wire bytes and the generated 16-byte nonceA.
func BuildSyncInitHandshake(authKey, syncID []byte, initPeer, respPeer peer.ID) (wire []byte, nonceA []byte, err error) {
	if len(authKey) != 32 || len(syncID) != 16 {
		return nil, nil, errors.New("invalid authKey or syncID length")
	}
	nonceA = make([]byte, 16)
	if _, err := rand.Read(nonceA); err != nil {
		return nil, nil, fmt.Errorf("sync init nonce: %w", err)
	}
	mac := computeSyncInitMAC(authKey, syncID, initPeer, respPeer, nonceA)
	wire = make([]byte, 0, SyncInitHandshakeLen)
	wire = append(wire, syncID...)
	wire = append(wire, nonceA...)
	wire = append(wire, mac...)
	return wire, nonceA, nil
}

// ParseSyncInitHandshake parses the 64-byte initiator handshake without verifying.
func ParseSyncInitHandshake(b []byte) (*SyncInitHandshake, error) {
	if len(b) != SyncInitHandshakeLen {
		return nil, fmt.Errorf("sync init handshake len %d != %d", len(b), SyncInitHandshakeLen)
	}
	return &SyncInitHandshake{
		SyncID:  append([]byte(nil), b[0:16]...),
		NonceA:  append([]byte(nil), b[16:32]...),
		ProofMA: append([]byte(nil), b[32:64]...),
	}, nil
}

// VerifySyncInitHandshake verifies the initiator's HMAC binding both peer IDs.
func VerifySyncInitHandshake(authKey []byte, hs *SyncInitHandshake, initPeer, respPeer peer.ID) error {
	expected := computeSyncInitMAC(authKey, hs.SyncID, initPeer, respPeer, hs.NonceA)
	if !hmac.Equal(expected, hs.ProofMA) {
		return errors.New("sync init handshake HMAC mismatch")
	}
	return nil
}

// BuildSyncRespHandshake creates the 48-byte responder reply and returns wire + nonceB.
func BuildSyncRespHandshake(authKey, syncID []byte, respPeer, initPeer peer.ID, nonceA []byte) (wire []byte, nonceB []byte, err error) {
	if len(authKey) != 32 || len(syncID) != 16 || len(nonceA) != 16 {
		return nil, nil, errors.New("invalid sync resp handshake args")
	}
	nonceB = make([]byte, 16)
	if _, err := rand.Read(nonceB); err != nil {
		return nil, nil, fmt.Errorf("sync resp nonce: %w", err)
	}
	mac := computeSyncRespMAC(authKey, syncID, respPeer, initPeer, nonceA, nonceB)
	wire = make([]byte, 0, SyncRespHandshakeLen)
	wire = append(wire, nonceB...)
	wire = append(wire, mac...)
	return wire, nonceB, nil
}

// ParseSyncRespHandshake parses the 48-byte responder reply without verifying.
func ParseSyncRespHandshake(b []byte) (*SyncRespHandshake, error) {
	if len(b) != SyncRespHandshakeLen {
		return nil, fmt.Errorf("sync resp handshake len %d != %d", len(b), SyncRespHandshakeLen)
	}
	return &SyncRespHandshake{
		NonceB:  append([]byte(nil), b[0:16]...),
		ProofMB: append([]byte(nil), b[16:48]...),
	}, nil
}

// VerifySyncRespHandshake verifies the responder's HMAC binding both peer IDs and nonces.
func VerifySyncRespHandshake(authKey, syncID []byte, respPeer, initPeer peer.ID, nonceA []byte, hs *SyncRespHandshake) error {
	expected := computeSyncRespMAC(authKey, syncID, respPeer, initPeer, nonceA, hs.NonceB)
	if !hmac.Equal(expected, hs.ProofMB) {
		return errors.New("sync resp handshake HMAC mismatch")
	}
	return nil
}

// DeriveSyncSessionKeys derives directional AES-256-GCM session keys for
// initiator->responder (i2r) and responder->initiator (r2i) traffic.
func DeriveSyncSessionKeys(encKey, nonceA, nonceB []byte) (keyI2R, keyR2I []byte) {
	h1 := sha256.New()
	h1.Write([]byte(syncDomainSessionI2R))
	h1.Write(encKey)
	h1.Write(nonceA)
	h1.Write(nonceB)
	keyI2R = h1.Sum(nil)

	h2 := sha256.New()
	h2.Write([]byte(syncDomainSessionR2I))
	h2.Write(encKey)
	h2.Write(nonceA)
	h2.Write(nonceB)
	keyR2I = h2.Sum(nil)
	return keyI2R, keyR2I
}

// SyncSessionCipher wraps directional AES-256-GCM framing with monotonic
// frame_seq AAD binding (preventing replay, reordering, and reflection).
type SyncSessionCipher struct {
	syncID  [16]byte
	txDir   byte
	rxDir   byte
	txGCM   cipher.AEAD
	rxGCM   cipher.AEAD
	txSeq   uint64
	rxSeq   uint64
}

// NewSyncSessionCipher initializes directional GCM ciphers for one authenticated session.
func NewSyncSessionCipher(syncID, txKey, rxKey []byte, txDir, rxDir byte) (*SyncSessionCipher, error) {
	if len(syncID) != 16 || len(txKey) != 32 || len(rxKey) != 32 {
		return nil, errors.New("invalid sync session cipher key lengths")
	}
	txBlock, err := aes.NewCipher(txKey)
	if err != nil {
		return nil, err
	}
	txGCM, err := cipher.NewGCM(txBlock)
	if err != nil {
		return nil, err
	}
	rxBlock, err := aes.NewCipher(rxKey)
	if err != nil {
		return nil, err
	}
	rxGCM, err := cipher.NewGCM(rxBlock)
	if err != nil {
		return nil, err
	}
	var sid [16]byte
	copy(sid[:], syncID)
	return &SyncSessionCipher{
		syncID: sid,
		txDir:  txDir,
		rxDir:  rxDir,
		txGCM:  txGCM,
		rxGCM:  rxGCM,
	}, nil
}

func (c *SyncSessionCipher) buildAAD(dir byte, seq uint64) [25]byte {
	var aad [25]byte
	copy(aad[0:16], c.syncID[:])
	aad[16] = dir
	binary.BigEndian.PutUint64(aad[17:25], seq)
	return aad
}

func buildCounterNonce(dir byte, seq uint64) [12]byte {
	var nonce [12]byte
	nonce[0] = dir
	binary.BigEndian.PutUint64(nonce[4:12], seq)
	return nonce
}

// SealFrame encrypts plaintext into u32 length || 12B counter nonce || ciphertext || tag.
// Validates size and sequence bounds BEFORE advancing txSeq so an error never
// desynchronizes the stream. Caller must serialize calls to SealFrame.
func (c *SyncSessionCipher) SealFrame(plaintext []byte) ([]byte, error) {
	if c.txSeq == math.MaxUint64 {
		return nil, errors.New("sync session txSeq exhausted")
	}
	innerLen := c.txGCM.NonceSize() + len(plaintext) + c.txGCM.Overhead()
	if innerLen > MaxSyncFrameLen {
		return nil, fmt.Errorf("sync frame too large: %d > %d", innerLen, MaxSyncFrameLen)
	}
	nextSeq := c.txSeq + 1
	nonce := buildCounterNonce(c.txDir, nextSeq)
	aad := c.buildAAD(c.txDir, nextSeq)
	ct := c.txGCM.Seal(nil, nonce[:], plaintext, aad[:])
	c.txSeq = nextSeq

	frame := make([]byte, 4+len(nonce)+len(ct))
	binary.BigEndian.PutUint32(frame[:4], uint32(len(nonce)+len(ct)))
	copy(frame[4:4+len(nonce)], nonce[:])
	copy(frame[4+len(nonce):], ct)
	return frame, nil
}

// ReadAndOpenFrame reads one length-prefixed frame from r and decrypts it using
// the expected next rxSeq. Caller must serialize calls (single reader goroutine).
func (c *SyncSessionCipher) ReadAndOpenFrame(r io.Reader) ([]byte, error) {
	if c.rxSeq == math.MaxUint64 {
		return nil, errors.New("sync session rxSeq exhausted")
	}
	var hdr [4]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return nil, err
	}
	innerLen := binary.BigEndian.Uint32(hdr[:])
	if int(innerLen) < c.rxGCM.NonceSize()+c.rxGCM.Overhead() {
		return nil, fmt.Errorf("sync frame too short: %d", innerLen)
	}
	if int(innerLen) > MaxSyncFrameLen {
		return nil, fmt.Errorf("sync frame too large: %d > %d", innerLen, MaxSyncFrameLen)
	}
	body := make([]byte, innerLen)
	if _, err := io.ReadFull(r, body); err != nil {
		return nil, err
	}
	nextSeq := c.rxSeq + 1
	nonce := body[:c.rxGCM.NonceSize()]
	ct := body[c.rxGCM.NonceSize():]
	aad := c.buildAAD(c.rxDir, nextSeq)
	pt, err := c.rxGCM.Open(nil, nonce, ct, aad[:])
	if err != nil {
		return nil, fmt.Errorf("sync gcm open (seq=%d): %w", nextSeq, err)
	}
	c.rxSeq = nextSeq
	return pt, nil
}

// --- CBOR Wire Messages ---

type SyncHelloMsg struct {
	Kind         string   `cbor:"kind"`
	MyRev        uint64   `cbor:"my_rev"`
	KnownPeerRev uint64   `cbor:"known_peer_rev"`
	StateDigest  [32]byte `cbor:"state_digest"`
	Peers        []string `cbor:"peers,omitempty"` // libp2p peer.ID strings for PEX
}

type SyncStateBatchMsg struct {
	Kind        string            `cbor:"kind"`
	Items       []SyncItemState   `cbor:"items,omitempty"`
	Subtags     []SyncSubtagState `cbor:"subtags,omitempty"`
	BatchMaxRev uint64            `cbor:"batch_max_rev"`
	More        bool              `cbor:"more"`
	FullScan    bool              `cbor:"full_scan,omitempty"`
	Live        bool              `cbor:"live,omitempty"`
	StateDigest *[32]byte         `cbor:"state_digest,omitempty"`
}

type SyncRequestFullScanMsg struct {
	Kind string `cbor:"kind"`
}

type SyncBlobRequestMsg struct {
	Kind        string   `cbor:"kind"`
	ReqID       uint64   `cbor:"req_id"`
	ContentHash [32]byte `cbor:"content_hash"`
}

type SyncBlobStartMsg struct {
	Kind        string   `cbor:"kind"`
	ReqID       uint64   `cbor:"req_id"`
	ContentHash [32]byte `cbor:"content_hash"`
	TotalSize   uint64   `cbor:"total_size"`
	ChunkCount  uint32   `cbor:"chunk_count"`
}

type SyncBlobChunkMsg struct {
	Kind  string `cbor:"kind"`
	ReqID uint64 `cbor:"req_id"`
	Index uint32 `cbor:"index"`
	Data  []byte `cbor:"data"`
}

type SyncBlobEndMsg struct {
	Kind   string   `cbor:"kind"`
	ReqID  uint64   `cbor:"req_id"`
	SHA256 [32]byte `cbor:"sha256"`
}

type SyncBlobNotFoundMsg struct {
	Kind        string   `cbor:"kind"`
	ReqID       uint64   `cbor:"req_id"`
	ContentHash [32]byte `cbor:"content_hash"`
}

type SyncCheckpointMsg struct {
	Kind        string   `cbor:"kind"`
	AckedRev    uint64   `cbor:"acked_rev"`
	StateDigest [32]byte `cbor:"state_digest"`
}

type SyncPingMsg struct {
	Kind string `cbor:"kind"`
	TS   int64  `cbor:"ts"`
}

type SyncPongMsg struct {
	Kind string `cbor:"kind"`
	TS   int64  `cbor:"ts"`
}

// syncDecMode bounds CBOR array/map allocations on untrusted sync wire frames
// while still tolerating legacy invalid UTF-8 bytes (sanitized by Normalize).
var syncDecMode = func() cbor.DecMode {
	dm, err := cbor.DecOptions{
		UTF8:             cbor.UTF8DecodeInvalid,
		MaxArrayElements: 1024,
		MaxMapPairs:      1024,
		MaxNestedLevels:  16,
	}.DecMode()
	if err != nil {
		panic(fmt.Errorf("sync cbor decode mode: %w", err))
	}
	return dm
}()

// MarshalSyncMessage encodes any sync wire message to CBOR.
func MarshalSyncMessage(msg any) ([]byte, error) {
	return cbor.Marshal(msg)
}

// DecodeSyncMessageKind extracts the "kind" discriminator from a CBOR wire payload.
func DecodeSyncMessageKind(b []byte) (string, error) {
	var hdr struct {
		Kind string `cbor:"kind"`
	}
	if err := syncDecMode.Unmarshal(b, &hdr); err != nil {
		return "", err
	}
	return hdr.Kind, nil
}

// UnmarshalSyncMessage decodes a CBOR payload into dst using bounded syncDecMode.
func UnmarshalSyncMessage(b []byte, dst any) error {
	return syncDecMode.Unmarshal(b, dst)
}
