# Mahpastes Android (MVP)

Native Android app (Kotlin + Jetpack Compose) powered by Mahpastes's real Go P2P Two-Way Sync engine (`internal/app` + `internal/mobilecore`) compiled as a JNI shared library (`libmahpastes.so`).

## Included MVP Features

- **Save & view pastes:** Paste directly from the Android clipboard, compose text/Markdown pastes, import images/files, or share text/links/images/files from any Android app via the system Share sheet (`ACTION_SEND` / `ACTION_SEND_MULTIPLE`).
- **Tagging & subtags:** Create, rename, recolor, and delete tags and hierarchical subtags (`work/notes`), filter pastes by tag, and assign tags during save or from clip detail.
- **Peer-to-peer Two-Way Sync & One-Way Share:** Runs the exact same Go libp2p + CRDT + HLC + AES-256-GCM engine as Mahpastes desktop, with live SSE updates, mDNS LAN discovery (`WifiManager.MulticastLock`), DHT rendezvous, and automatic reconnect on network changes.
- **QR Code key exchange:** Built-in CameraX + ZXing QR scanner (no Play Services required) to scan QR codes shown by Mahpastes desktop, plus on-device QR generation for invites created on Android.

## Prerequisites

- Go 1.26+
- JDK 17 or 21
- Android SDK (API 35) and Android NDK r27+ (`ANDROID_SDK_ROOT` / `ANDROID_HOME` set)

## Building

From the repository root:

```bash
# 1. Build the embedded Go JNI shared libraries (arm64-v8a + x86_64)
make android-core

# 2. Build the debug APK (android/app/build/outputs/apk/debug/app-debug.apk)
make android-apk

# 3. Run Android unit tests
make android-test
```

Install on a connected phone or emulator:

```bash
adb install -r android/app/build/outputs/apk/debug/app-debug.apk
```

## Pairing with Desktop

1. In Mahpastes desktop, open **Share → Two-Way Sync** and click **+ Sync a Tag** (or click **QR** on any existing synced tag card).
2. In Mahpastes Android, open the **Sync** tab and tap **Scan QR**.
3. Pick a local tag name and tap **Join Sync**. Existing and new clips under that tag (and its subtags) will sync both ways.
