package app

import "time"

// Sync wire protocol constants.
const (
	SyncProtocolID   = "/mahpastes/sync/1.0.0"
	SyncStringPrefix = "mp-sync:v1:"

	// Wire message kinds (CBOR "kind" discriminator).
	SyncKindHello           = "hello"
	SyncKindStateBatch      = "state_batch"
	SyncKindRequestFullScan = "request_full_scan"
	SyncKindBlobRequest     = "blob_request"
	SyncKindBlobStart       = "blob_start"
	SyncKindBlobChunk       = "blob_chunk"
	SyncKindBlobEnd         = "blob_end"
	SyncKindBlobNotFound    = "blob_not_found"
	SyncKindCheckpoint      = "checkpoint"
	SyncKindPing            = "ping"
	SyncKindPong            = "pong"

	// Key derivation domain separators.
	syncDomainID         = "mp-sync-v1-id"
	syncDomainRendezvous = "mp-sync-v1-rendezvous"
	syncDomainEnc        = "mp-sync-v1-enc"
	syncDomainAuth       = "mp-sync-v1-auth"
	syncDomainInitMAC    = "mp-sync-v1-init"
	syncDomainRespMAC    = "mp-sync-v1-resp"
	syncDomainSessionI2R = "mp-sync-v1-i2r"
	syncDomainSessionR2I = "mp-sync-v1-r2i"
	syncDomainConflict   = "mp-sync-v1-conflict"

	// Size and concurrency limits.
	MaxSyncableClipBytes          = 100 * (1 << 20) // 100 MiB (matches REST maxClipUploadBytes)
	MaxSyncHeaderFieldBytes       = MaxClipStartFieldBytes
	MaxSyncFrameLen               = ChunkSize + 4096 // 1 MiB chunk + framing/CBOR/GCM margin
	MaxSyncBatchBytes             = 768 * 1024       // byte budget per state_batch frame
	MaxSyncInviteBytes            = 1024
	MaxSyncedLocalTagNameLen      = 256
	SyncStateBatchCap             = 200
	SyncPEXCap                    = 32
	MaxSyncInviteSeedPeers        = 3
	MaxActivePeersPerSync         = 8
	MaxStoredPeersPerSync         = 64
	MaxStreamsPerSync             = 32
	MaxConcurrentBlobPulls        = 2
	MaxSyncMetadataEntries        = 256
	MaxSyncReceiveMetadataEntries = 1024
	MaxSyncRelSubtagsPerItem      = 128
	MaxSyncReceiveSubtagsPerItem  = 512
	MaxSyncVCEntries              = 128
	MaxSyncReceiveVCEntries       = 512
	SyncSendQueueFramesCap        = 256
	SyncSendQueueBytesCap         = 32 * (1 << 20)
	// MaxSyncClockDriftMS and SyncClockForwardClampMS are intentionally equal
	// so every accepted remote HLC advances the local logical frontier without
	// clamping below it (preserving causal monotonicity e1 -> e2 => HLC1 < HLC2).
	MaxSyncClockDriftMS     = int64(10 * time.Minute / time.Millisecond)
	SyncClockForwardClampMS = MaxSyncClockDriftMS
	SyncDirInitToResp  byte = 0x01
	SyncDirRespToInit  byte = 0x02
)

// Sync protocol timing constants.
const (
	SyncHandshakeTimeout       = 5 * time.Second
	SyncKeepaliveInterval      = 30 * time.Second
	SyncIdleTimeout            = 90 * time.Second
	SyncDHTProvideInterval     = 20 * time.Minute
	SyncDHTDiscoverInterval    = 5 * time.Minute
	SyncTombstoneTTL           = 90 * 24 * time.Hour
	SyncTombstoneSweepInterval = 24 * time.Hour
)

// SyncInfo — one entry in the Two-Way Sync list (frontend & REST DTO).
type SyncInfo struct {
	ID           int64  `json:"id"`
	LocalTagID   int64  `json:"local_tag_id"`
	LocalTagName string `json:"local_tag_name"`
	InviteString string `json:"invite_string"`
	// "paused" | "syncing" | "synced" | "waiting"
	Status       string `json:"status"`
	Paused       bool   `json:"paused"`
	OnlinePeers  int    `json:"online_peers"`
	KnownPeers   int    `json:"known_peers"`
	ClipCount    int64  `json:"clip_count"`
	LastSyncedAt *int64 `json:"last_synced_at"`
	CreatedAt    int64  `json:"created_at"`
}
