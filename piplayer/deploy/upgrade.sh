#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."

DEST="${CAMCOREEQ_DEST:-/opt/camcoreeq}"
SERVICE_NAME="${CAMCOREEQ_SERVICE:-camcoreeq-integration.service}"
LISTEN_ADDR="${CAMCOREEQ_LISTEN:-127.0.0.1:8080}"
SOURCE_HTML="${UPSTREAM_INDEX:-../index.html}"

if [ ! -f "$SOURCE_HTML" ]; then
    echo "Pinned upstream index.html not found at $SOURCE_HTML" >&2
    exit 1
fi

# Build as the normal SSH user before requesting elevation.
mkdir -p bin
python3 prepare.py "$SOURCE_HTML"
go test ./...
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -o bin/camcoreeq-linux-arm64 .

sudo -v
sudo test -f "$DEST/camcoreeq"
sudo test -d "$DEST/web"
backup="$DEST/backup-$(date +%Y%m%d-%H%M%S)"
sudo install -d -m 0755 "$backup"
sudo cp -a "$DEST/camcoreeq" "$DEST/web" "$backup/"

sudo install -m 0755 bin/camcoreeq-linux-arm64 "$DEST/camcoreeq.new"
sudo mv -f "$DEST/camcoreeq.new" "$DEST/camcoreeq"
sudo install -m 0644 web/index.html web/integration.css "$DEST/web/"
sudo systemctl restart "$SERVICE_NAME"
sleep 1
if ! sudo systemctl is-active --quiet "$SERVICE_NAME" || ! curl -fsS --max-time 15 "http://$LISTEN_ADDR/api/config" >/dev/null; then
    echo "Health check failed after restart. Roll back with:" >&2
    echo "  bash deploy/rollback.sh $backup" >&2
    sudo systemctl status "$SERVICE_NAME" --no-pager || true
    exit 1
fi
sudo systemctl status "$SERVICE_NAME" --no-pager
echo "Previous installation backed up to $backup"
echo "Rollback command: bash deploy/rollback.sh $backup"
