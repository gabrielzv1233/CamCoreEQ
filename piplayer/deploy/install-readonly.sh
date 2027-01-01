#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")/.."

DEST="${CAMCOREEQ_DEST:-/opt/camcoreeq}"
SERVICE_NAME="${CAMCOREEQ_SERVICE:-camcoreeq-integration.service}"
SERVICE_USER="${CAMCOREEQ_USER:-dsp}"
CONFIGS_DIR="${CAMCOREEQ_CONFIGS:-/home/dsp/camilladsp/configs}"
LISTEN_ADDR="${CAMCOREEQ_LISTEN:-127.0.0.1:8080}"

if [ "$DEST" != "/opt/camcoreeq" ] || [ "$SERVICE_USER" != "dsp" ] || [ "$CONFIGS_DIR" != "/home/dsp/camilladsp/configs" ] || [ "$LISTEN_ADDR" != "127.0.0.1:8080" ]; then
    echo "Refusing install: deploy/camcoreeq-integration.service hardcodes /opt/camcoreeq, User=dsp, /home/dsp/camilladsp/configs, and 127.0.0.1:8080." >&2
    echo "Update deploy/camcoreeq-integration.service to match your overridden CAMCOREEQ_* settings first." >&2
    exit 1
fi

if [ "$(id -u)" != 0 ]; then echo 'Run with sudo after preparing web/index.html.'; exit 1; fi
if [ "$(uname -m)" != aarch64 ]; then echo 'Expected ARM64 Pi. Build a matching binary if needed.'; exit 1; fi
if [ ! -f web/index.html ] || [ ! -f web/integration.css ]; then echo 'Run python3 prepare.py against the pinned upstream index.html first (and ensure web/integration.css exists).'; exit 1; fi
if [ -e "$DEST" ] || [ -e "/etc/systemd/system/$SERVICE_NAME" ]; then echo 'Existing integration found; refusing overwrite. Back it up and use deploy/upgrade.sh.'; exit 1; fi
if ss -H -ltn "sport = :${LISTEN_ADDR##*:}" | grep -q .; then echo "Port ${LISTEN_ADDR##*:} is in use. Inspect the existing EQ service; do not stop it blindly."; exit 1; fi
[ -x bin/camcoreeq-linux-arm64 ] || { echo "Build bin/camcoreeq-linux-arm64 as your normal user first."; exit 1; }
id "$SERVICE_USER" >/dev/null
[ -d "$CONFIGS_DIR" ]

install -d -m 0755 "$DEST/web"
install -m 0644 web/index.html web/integration.css "$DEST/web/"
install -m 0755 bin/camcoreeq-linux-arm64 "$DEST/camcoreeq"
install -m 0644 deploy/camcoreeq-integration.service "/etc/systemd/system/$SERVICE_NAME"
systemctl daemon-reload
systemctl start "$SERVICE_NAME"

health_ok=0
for _ in $(seq 1 10); do
    if systemctl is-active --quiet "$SERVICE_NAME" && curl -fsS --max-time 15 "http://$LISTEN_ADDR/api/config" >/dev/null 2>&1; then
        health_ok=1
        break
    fi
    sleep 1
done
if [ "$health_ok" -ne 1 ]; then
    echo "Health check failed after starting $SERVICE_NAME." >&2
    systemctl status "$SERVICE_NAME" --no-pager || true
    exit 1
fi

systemctl status "$SERVICE_NAME" --no-pager
printf '\nRead-only config probe:\n'
curl -fsS --max-time 30 "http://$LISTEN_ADDR/api/config"
printf '\nService is not enabled at boot yet. Configure Nginx separately after inspecting this response.\n'
