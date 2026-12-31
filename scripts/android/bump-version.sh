#!/usr/bin/env bash
# Bump Android versionName, increment versionCode, append a matching F-Droid build
# entry (preserving previous Builds entries), and scaffold a Fastlane changelog file.
# All file edits are staged and verified before any tracked file is replaced.
#
# Usage: bash scripts/android/bump-version.sh <versionName> [versionCode]
# Example: bash scripts/android/bump-version.sh 1.11.0
set -euo pipefail

if [[ $# -lt 1 || $# -gt 2 ]]; then
    echo "Usage: $0 <versionName> [versionCode]" >&2
    exit 1
fi

VERSION_NAME="${1#v}"
if [[ ! "$VERSION_NAME" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
    echo "error: versionName must be semver (e.g. 1.11.0), got '$VERSION_NAME'" >&2
    exit 1
fi

ROOT_DIR="$(cd "$(dirname "$0")/../.." && pwd)"
GRADLE_FILE="$ROOT_DIR/android/app/build.gradle.kts"
FDROID_FILE="$ROOT_DIR/android/fdroid/com.mahpastes.android.yml"
CHANGELOG_DIR="$ROOT_DIR/fastlane/metadata/android/en-US/changelogs"

CURRENT_CODE="$(sed -nE 's/^[[:space:]]*versionCode[[:space:]]*=[[:space:]]*([0-9]+).*$/\1/p' "$GRADLE_FILE" | head -n 1)"
if [[ -z "$CURRENT_CODE" || ! "$CURRENT_CODE" =~ ^[1-9][0-9]*$ ]]; then
    echo "error: could not parse valid current versionCode from $GRADLE_FILE" >&2
    exit 1
fi

MAX_INT32=2147483647
if [[ $# -eq 2 ]]; then
    VERSION_CODE="$2"
else
    if (( 10#$CURRENT_CODE >= MAX_INT32 )); then
        echo "error: current versionCode ($CURRENT_CODE) is already at Int32 max" >&2
        exit 1
    fi
    VERSION_CODE="$((10#$CURRENT_CODE + 1))"
fi

# Require canonical positive decimal integer (rejects leading zeros like 08, negatives, non-digits)
if [[ ! "$VERSION_CODE" =~ ^[1-9][0-9]*$ ]]; then
    echo "error: versionCode must be a canonical positive decimal integer, got '$VERSION_CODE'" >&2
    exit 1
fi
if (( ${#VERSION_CODE} > 10 )) || (( 10#$VERSION_CODE > MAX_INT32 )); then
    echo "error: versionCode ($VERSION_CODE) exceeds Kotlin Int max ($MAX_INT32)" >&2
    exit 1
fi
if (( 10#$VERSION_CODE <= 10#$CURRENT_CODE )); then
    echo "error: versionCode ($VERSION_CODE) must be strictly greater than current versionCode ($CURRENT_CODE)" >&2
    exit 1
fi

if [[ -f "$FDROID_FILE" ]] && ! command -v python3 >/dev/null 2>&1; then
    echo "error: python3 is required to update $FDROID_FILE" >&2
    exit 1
fi

STAGE_DIR="$(mktemp -d)"
trap 'rm -rf "$STAGE_DIR"' EXIT

# 1. Stage & verify Gradle update
STAGED_GRADLE="$STAGE_DIR/build.gradle.kts"
sed -E \
    -e "s/(versionCode[[:space:]]*=[[:space:]]*)[0-9]+/\1$VERSION_CODE/" \
    -e "s/(versionName[[:space:]]*=[[:space:]]*\")[^\"]*\"/\1$VERSION_NAME\"/" \
    "$GRADLE_FILE" > "$STAGED_GRADLE"

grep -qE "^[[:space:]]*versionCode = ${VERSION_CODE}$" "$STAGED_GRADLE" || {
    echo "error: failed to verify versionCode=$VERSION_CODE in staged Gradle file" >&2
    exit 1
}
grep -qE "^[[:space:]]*versionName = \"${VERSION_NAME}\"$" "$STAGED_GRADLE" || {
    echo "error: failed to verify versionName=\"$VERSION_NAME\" in staged Gradle file" >&2
    exit 1
}

# 2. Stage & verify F-Droid recipe update (preserving all prior Builds entries)
STAGED_FDROID=""
if [[ -f "$FDROID_FILE" ]]; then
    STAGED_FDROID="$STAGE_DIR/com.mahpastes.android.yml"
    python3 - "$FDROID_FILE" "$STAGED_FDROID" "$VERSION_NAME" "$VERSION_CODE" <<'PY'
import re
import sys
from pathlib import Path

src = Path(sys.argv[1])
dst = Path(sys.argv[2])
version_name = sys.argv[3]
version_code = sys.argv[4]
text = src.read_text(encoding="utf-8")

marker = "\nAutoUpdateMode:"
idx = text.find(marker)
if idx == -1:
    sys.exit(f"error: could not locate AutoUpdateMode section in {src}")

builds_section = text[:idx]
tail_section = text[idx:]

if not re.search(rf"^\s*versionCode:\s*{re.escape(version_code)}\s*$", builds_section, re.M):
    entries = list(re.finditer(r"^  - versionName:.*?(?=^  - versionName:|\Z)", builds_section, re.M | re.S))
    if not entries:
        sys.exit(f"error: no existing Builds entries found in {src}")
    template = entries[-1].group(0).rstrip("\n")
    new_entry = re.sub(r"^(  - versionName:\s*).*$", rf"\g<1>{version_name}", template, count=1, flags=re.M)
    new_entry = re.sub(r"^(    versionCode:\s*).*$", rf"\g<1>{version_code}", new_entry, count=1, flags=re.M)
    new_entry = re.sub(r"^(    commit:\s*).*$", rf"\g<1>v{version_name}", new_entry, count=1, flags=re.M)
    builds_section = builds_section.rstrip("\n") + "\n\n" + new_entry + "\n"

tail_section, n_ver = re.subn(r"^(CurrentVersion:\s*).*$", rf"\g<1>{version_name}", tail_section, flags=re.M)
tail_section, n_code = re.subn(r"^(CurrentVersionCode:\s*).*$", rf"\g<1>{version_code}", tail_section, flags=re.M)
if n_ver != 1 or n_code != 1:
    sys.exit(f"error: failed to update CurrentVersion/CurrentVersionCode in {src}")

updated = builds_section + tail_section
if not re.search(rf"^\s*-\s*versionName:\s*{re.escape(version_name)}\s*$", builds_section, re.M):
    sys.exit(f"error: staged Builds entry missing versionName {version_name}")
if not re.search(rf"^\s*versionCode:\s*{re.escape(version_code)}\s*$", builds_section, re.M):
    sys.exit(f"error: staged Builds entry missing versionCode {version_code}")

dst.write_text(updated, encoding="utf-8")
PY
fi

# 3. All validations passed — atomically move staged files into place
mv "$STAGED_GRADLE" "$GRADLE_FILE"
if [[ -n "$STAGED_FDROID" ]]; then
    mv "$STAGED_FDROID" "$FDROID_FILE"
fi

mkdir -p "$CHANGELOG_DIR"
CHANGELOG_FILE="$CHANGELOG_DIR/$VERSION_CODE.txt"
if [[ ! -f "$CHANGELOG_FILE" ]]; then
    cat > "$CHANGELOG_FILE" <<EOF
Mahpastes $VERSION_NAME:
- Release updates and improvements.
EOF
    echo "Created $CHANGELOG_FILE (edit release notes before tagging)"
fi

echo "Updated Android release metadata: versionName=$VERSION_NAME versionCode=$VERSION_CODE"
