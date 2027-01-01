#!/bin/bash
set -euo pipefail

BACKUP="${1:?Usage: bash deploy/rollback.sh /opt/camcoreeq/backup-TIMESTAMP}"
DEST="${CAMCOREEQ_DEST:-/opt/camcoreeq}"
SERVICE_NAME="${CAMCOREEQ_SERVICE:-camcoreeq-integration.service}"
LISTEN_ADDR="${CAMCOREEQ_LISTEN:-127.0.0.1:8080}"

case "$BACKUP" in
    "$DEST"/backup-*) ;;
    *) echo "Invalid backup directory: $BACKUP" >&2; exit 1 ;;
esac

sudo test -f "$BACKUP/camcoreeq"
sudo test -d "$BACKUP/web"
sudo test -f "$BACKUP/web/index.html"
sudo test -f "$BACKUP/web/integration.css"

sudo install -m 0755 "$BACKUP/camcoreeq" "$DEST/camcoreeq.rollback"
sudo mv -f "$DEST/camcoreeq.rollback" "$DEST/camcoreeq"
sudo install -m 0644 "$BACKUP/web/index.html" "$BACKUP/web/integration.css" "$DEST/web/"
sudo systemctl restart "$SERVICE_NAME"
sleep 1
sudo systemctl status "$SERVICE_NAME" --no-pager
curl -fsS --max-time 15 "http://$LISTEN_ADDR/api/config" >/dev/null
echo "Rolled back to $BACKUP"
