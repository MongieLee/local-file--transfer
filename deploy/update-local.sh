#!/bin/bash
# Installed locally as ~/.local-file-transfer/deploy/update-local.sh.
set -euo pipefail
export PATH="/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin"
export GIT_SSH_COMMAND="ssh -o BatchMode=yes -o ConnectTimeout=15"
BASE="$HOME/.local-file-transfer/deploy"
REMOTE="git@github.com:MongieLee/local-file--transfer.git"
SERVICE="gui/$(id -u)/com.local-file-transfer.backend"
mkdir -p "$BASE/releases"
# launchd serializes scheduled runs; also protect manual invocations.
if ! mkdir "$BASE/lock" 2>/dev/null; then
    owner=$(cat "$BASE/lock/pid" 2>/dev/null || true)
    if [ -z "$owner" ] || kill -0 "$owner" 2>/dev/null; then exit 0; fi
    # Recover the lock left by an interrupted run or a reboot.
    unlink "$BASE/lock/pid"
    rmdir "$BASE/lock" || exit 0
    mkdir "$BASE/lock" || exit 0
fi
printf '%s\n' "$$" > "$BASE/lock/pid"
trap 'unlink "$BASE/lock/pid"; rmdir "$BASE/lock"' EXIT
trap 'echo "[$(date -u +%FT%TZ)] Deployment failed at line $LINENO; current version retained unless rollback was reported." >&2' ERR
if [ ! -d "$BASE/source/.git" ]; then
    git init -q "$BASE/source"
    git -C "$BASE/source" remote add origin "$REMOTE"
fi
git -C "$BASE/source" fetch --quiet origin main
revision=$(git -C "$BASE/source" rev-parse FETCH_HEAD)
if [ "${1:-}" != "--build-only" ] && [ -f "$BASE/observed-revision" ] && [ "$(cat "$BASE/observed-revision")" = "$revision" ]; then exit 0; fi
echo "[$(date -u +%FT%TZ)] Building $revision"
git -C "$BASE/source" checkout --quiet -B deployed "$revision"
release=$(mktemp -d "$BASE/releases/${revision}.XXXXXX")
(cd "$BASE/source/frontend" && pnpm install --frozen-lockfile && pnpm build)
(cd "$BASE/source/backend" && go test -timeout 120s ./... && go build -o "$release/server" .)
codesign --force --sign - "$release/server"
mkdir -p "$release/web"
cp -R "$BASE/source/frontend/dist/." "$release/web/"
printf '%s\n' "$revision" > "$release/revision"
if [ "${1:-}" = "--build-only" ]; then
    echo "Build verified: $release (not activated)"
    exit 0
fi
switch_release() {
    python3 - "$BASE/current" "$1" <<'PY'
import os, sys
link, target = sys.argv[1:]
temp = link + '.next'
if os.path.lexists(temp): os.unlink(temp)
os.symlink(target, temp)
os.replace(temp, link)
PY
}
previous=$(readlink "$BASE/current")
switch_release "$release"
healthy=false
if launchctl kickstart -k "$SERVICE"; then
    for attempt in $(seq 1 20); do
        status=$(curl --max-time 2 -s -o /dev/null -w '%{http_code}' http://127.0.0.1:9527/api/rooms/deployment-probe/session || true)
        if [ "$status" = 401 ] && curl --max-time 2 -fsS http://127.0.0.1:9527/ -o /dev/null; then
            healthy=true
            break
        fi
        sleep 1
    done
fi
if [ "$healthy" != true ]; then
    echo 'Health check failed; rolling back.' >&2
    switch_release "$previous"
    launchctl kickstart -k "$SERVICE"
    exit 1
fi
printf '%s\n' "$revision" > "$BASE/observed-revision.next"
mv "$BASE/observed-revision.next" "$BASE/observed-revision"
echo "[$(date -u +%FT%TZ)] Deployed $revision at http://localhost:9527"
