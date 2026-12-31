# Mahpastes Android

Native Android app (Kotlin + Jetpack Compose) powered by Mahpastes's real Go P2P Two-Way Sync engine (`internal/app` + `internal/mobilecore`) compiled as a JNI shared library (`libmahpastes.so`).

## Included Features

- **Fast capture everywhere:**
  - Dedicated translucent **Share sheet overlay** (`ACTION_SEND` / `ACTION_SEND_MULTIPLE`) with one-tap **Recent Tags** quick picks and **Save** / **Save & Open** so sharing stays right over your current app.
  - **Quick Settings Tile** ("Paste to Mahpastes"), **Launcher App Shortcuts** (Paste clipboard, New note, Scan QR), and a **Home Screen Widget** with quick capture buttons and recent clips.
  - Direct clipboard paste, text/Markdown composer, and image/file import.
- **Rich viewing & export:**
  - Pinch-to-zoom image viewer, inline **Markdown preview / raw** toggle, inline **PDF viewer**, inline **audio & video playback**, **Open with…** external apps, and **Save to device** (Pictures / Movies / Music / Downloads via `MediaStore`).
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

# 3. Build the minified R8 release APK
make android-release

# 4. Run Android JVM unit tests
make android-test
```

Install on a connected phone or emulator:

```bash
adb install -r android/app/build/outputs/apk/debug/app-debug.apk
```

## Release Signing & GitHub Releases

Release builds enable R8 code shrinking and resource shrinking (`isMinifyEnabled = true`, `isShrinkResources = true`).

To sign release APKs locally or in GitHub Actions (`.github/workflows/build.yml` + `.github/workflows/release.yml`), configure:

- **Local env vars:** `ANDROID_KEYSTORE_PATH`, `ANDROID_KEYSTORE_PASSWORD`, `ANDROID_KEY_ALIAS`, `ANDROID_KEY_PASSWORD`
- **GitHub Actions secrets:** `ANDROID_KEYSTORE_BASE64` (base64-encoded JKS/PKCS12 keystore), `ANDROID_KEYSTORE_PASSWORD`, `ANDROID_KEY_ALIAS`, `ANDROID_KEY_PASSWORD`

When all four secrets are set, tagged releases publish a verified signed `mahpastes-android.apk` alongside `SHA256SUMS`. Without signing secrets, CI still tests and builds an unsigned `mahpastes-android-unsigned.apk`.

To bump Android version metadata (Gradle `versionName` + incremented `versionCode`, F-Droid recipe, and Fastlane changelog stub) before tagging a release:

```bash
bash scripts/android/bump-version.sh 1.11.0
```

## Pairing with Desktop

1. In Mahpastes desktop, open **Share → Two-Way Sync** and click **+ Sync a Tag** (or click **QR** on any existing synced tag card).
2. In Mahpastes Android, open the **Sync** tab and tap **Scan QR**.
3. Pick a local tag name and tap **Join Sync**. Existing and new clips under that tag (and its subtags) will sync both ways.

## Publishing to F-Droid

The repository is configured for F-Droid inclusion:

- **FOSS License:** MIT (`LICENSE` at repository root), zero Google Play Services, zero analytics/tracking.
- **APK metadata:** `dependenciesInfo { includeInApk = false; includeInBundle = false }` in `android/app/build.gradle.kts` disables AGP's encrypted Play dependency block.
- **Store listing:** Fastlane metadata lives in `fastlane/metadata/android/en-US/` (automatically synced by F-Droid on every release).
- **Build recipe:** A ready-to-submit F-Droid metadata recipe is provided at `android/fdroid/com.mahpastes.android.yml`.

### Submitting to Official F-Droid

1. **Fastest route (Merge Request to `fdroid/fdroiddata`):**
   - Fork [https://gitlab.com/fdroid/fdroiddata](https://gitlab.com/fdroid/fdroiddata) on GitLab.
   - Copy `android/fdroid/com.mahpastes.android.yml` to `metadata/com.mahpastes.android.yml` in your fork.
   - Open a Merge Request targeting `master` — F-Droid's CI will automatically lint and test-build the recipe.
2. **Alternative route (Request For Packaging):**
   - Open a new RFP issue at [https://gitlab.com/fdroid/rfp/-/issues/new](https://gitlab.com/fdroid/rfp/-/issues/new) referencing `https://github.com/egeozcan/mahpastes` and `android/fdroid/com.mahpastes.android.yml`.
