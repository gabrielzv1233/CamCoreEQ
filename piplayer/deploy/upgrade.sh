#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
# Build as the normal SSH user before requesting elevation.
mkdir -p bin
git -C "$HOME/CamCoreEQ" show 3b0bd39a1806d7db56c3062733734ae02fc609d3:index.html > upstream-index.html
python3 prepare.py upstream-index.html
go test ./...
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -o bin/camcoreeq-linux-arm64 .
sudo -v
sudo test -f /opt/camcoreeq/camcoreeq
sudo test -d /opt/camcoreeq/web
backup="/opt/camcoreeq/backup-$(date +%Y%m%d-%H%M%S)"
sudo install -d -m 0755 "$backup"
sudo cp -a /opt/camcoreeq/camcoreeq /opt/camcoreeq/web "$backup/"
sudo install -m 0755 bin/camcoreeq-linux-arm64 /opt/camcoreeq/camcoreeq.new
sudo mv /opt/camcoreeq/camcoreeq.new /opt/camcoreeq/camcoreeq
sudo install -m 0644 web/index.html web/integration.css /opt/camcoreeq/web/
sudo systemctl restart camcoreeq-integration.service
sudo systemctl status camcoreeq-integration.service --no-pager
echo "Previous installation backed up to $backup"
