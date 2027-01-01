#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."
if [ "$(id -u)" != 0 ]; then echo 'Run with sudo after preparing web/index.html.'; exit 1; fi
if [ "$(uname -m)" != aarch64 ]; then echo 'Expected ARM64 Pi. Build a matching binary if needed.'; exit 1; fi
if [ ! -f web/index.html ]; then echo 'Run prepare.py against the pinned upstream index.html first.'; exit 1; fi
if [ -e /opt/camcoreeq ] || [ -e /etc/systemd/system/camcoreeq-integration.service ]; then echo 'Existing integration found; refusing overwrite. Back it up and update explicitly.'; exit 1; fi
if ss -H -ltn 'sport = :8080' | grep -q .; then echo 'Port 8080 is in use. Inspect the existing EQ service; do not stop it blindly.'; exit 1; fi
[ -x bin/camcoreeq-linux-arm64 ] || { echo "Build the ARM64 Go binary as your normal user first."; exit 1; }
id dsp >/dev/null
[ -d /home/dsp/camilladsp/configs ]
install -d -m 0755 /opt/camcoreeq/web
install -m 0755 bin/camcoreeq-linux-arm64 /opt/camcoreeq/camcoreeq
install -m 0644 web/index.html web/integration.css /opt/camcoreeq/web/
install -m 0644 deploy/camcoreeq-integration.service /etc/systemd/system/
systemctl daemon-reload
systemctl start camcoreeq-integration.service
systemctl status camcoreeq-integration.service --no-pager
printf '\nRead-only config probe:\n'
curl -fsS --max-time 30 http://127.0.0.1:8080/api/config
printf '\nService is not enabled at boot yet. Configure Nginx separately after inspecting this response.\n'
