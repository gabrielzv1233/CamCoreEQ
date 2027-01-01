#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."

DEST="${CAMCOREEQ_DEST:-/opt/camcoreeq}"
SERVICE_NAME="${CAMCOREEQ_SERVICE:-camcoreeq-integration.service}"
LISTEN_ADDR="${CAMCOREEQ_LISTEN:-127.0.0.1:8080}"
SOURCE_HTML="${UPSTREAM_INDEX:-../index.html}"
BACKUP=""
MODIFIED=0

on_exit() {
    local rc=$?
    if [ "$rc" -ne 0 ] && [ "$MODIFIED" -eq 1 ] && [ -n "$BACKUP" ]; then
        echo "" >&2
        echo "Upgrade failed after modifying installation. Roll back with:" >&2
        echo "  bash deploy/rollback.sh $BACKUP" >&2
    fi
}
trap on_exit EXIT

if [ ! -f "$SOURCE_HTML" ]; then
    echo "Pinned upstream index.html not found at $SOURCE_HTML" >&2
    exit 1
fi
if [ ! -f web/integration.css ]; then
    echo "Missing web/integration.css" >&2
    exit 1
fi

# Build as the normal SSH user before requesting elevation.
mkdir -p bin
python3 prepare.py "$SOURCE_HTML"
test -f web/index.html
go vet ./...
go test ./...
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -o bin/camcoreeq-linux-arm64 .

sudo -v
sudo test -f "$DEST/camcoreeq"
sudo test -d "$DEST/web"
sudo test -f "$DEST/web/index.html"
sudo test -f "$DEST/web/integration.css"

BACKUP="$DEST/backup-$(date +%Y%m%d-%H%M%S)"
sudo install -d -m 0755 "$BACKUP"
sudo cp -a "$DEST/camcoreeq" "$DEST/web" "$BACKUP/"
sudo test -f "$BACKUP/camcoreeq"
sudo test -f "$BACKUP/web/index.html"
sudo test -f "$BACKUP/web/integration.css"

MODIFIED=1
sudo install -m 0644 web/index.html web/integration.css "$DEST/web/"
sudo install -m 0755 bin/camcoreeq-linux-arm64 "$DEST/camcoreeq.new"
sudo mv -f "$DEST/camcoreeq.new" "$DEST/camcoreeq"
sudo systemctl restart "$SERVICE_NAME"

health_ok=0
for _ in $(seq 1 10); do
    if sudo systemctl is-active --quiet "$SERVICE_NAME" && curl -fsS --max-time 15 "http://$LISTEN_ADDR/api/config" >/dev/null 2>&1; then
        health_ok=1
        break
    fi
    sleep 1
done
if [ "$health_ok" -ne 1 ]; then
    echo "Health check failed after restart." >&2
    sudo systemctl status "$SERVICE_NAME" --no-pager || true
    exit 1
fi

sudo systemctl status "$SERVICE_NAME" --no-pager
echo "Previous installation backed up to $BACKUP"
echo "Rollback command: bash deploy/rollback.sh $BACKUP"
