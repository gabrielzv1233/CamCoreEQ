#!/bin/bash
set -euo pipefail

BACKUP="${1:?Usage: bash deploy/rollback.sh /opt/camcoreeq/backup-TIMESTAMP}"
DEST="${CAMCOREEQ_DEST:-/opt/camcoreeq}"
SERVICE_NAME="${CAMCOREEQ_SERVICE:-camcoreeq-integration.service}"
LISTEN_ADDR="${CAMCOREEQ_LISTEN:-127.0.0.1:8080}"

case "$BACKUP" in
    *..*) echo "Invalid backup directory (path traversal rejected): $BACKUP" >&2; exit 1 ;;
    "$DEST"/backup-*) ;;
    *) echo "Invalid backup directory: $BACKUP" >&2; exit 1 ;;
esac

sudo test -f "$BACKUP/camcoreeq"
sudo test -d "$BACKUP/web"
sudo test -f "$BACKUP/web/index.html"
sudo test -f "$BACKUP/web/integration.css"
sudo test -d "$DEST/web"

sudo install -m 0644 "$BACKUP/web/index.html" "$BACKUP/web/integration.css" "$DEST/web/"
sudo install -m 0755 "$BACKUP/camcoreeq" "$DEST/camcoreeq.rollback"
sudo mv -f "$DEST/camcoreeq.rollback" "$DEST/camcoreeq"

if ! sudo systemctl restart "$SERVICE_NAME"; then
    echo "Service restart failed during rollback." >&2
    sudo systemctl status "$SERVICE_NAME" --no-pager || true
    exit 1
fi

health_ok=0
for _ in $(seq 1 10); do
    if sudo systemctl is-active --quiet "$SERVICE_NAME" && curl -fsS --max-time 15 "http://$LISTEN_ADDR/api/config" >/dev/null 2>&1; then
        health_ok=1
        break
    fi
    sleep 1
done
if [ "$health_ok" -ne 1 ]; then
    echo "Health check failed after rollback restart." >&2
    sudo systemctl status "$SERVICE_NAME" --no-pager || true
    exit 1
fi

sudo systemctl status "$SERVICE_NAME" --no-pager
echo "Rolled back to $BACKUP"
