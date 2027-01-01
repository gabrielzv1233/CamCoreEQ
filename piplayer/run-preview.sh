#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"
if [ $# -gt 0 ]; then
    python3 prepare.py "$1"
else
    if [ ! -d upstream/.git ]; then git clone https://github.com/gabrielzv1233/CamCoreEQ.git upstream; fi
    git -C upstream show 3b0bd39a1806d7db56c3062733734ae02fc609d3:index.html > upstream-index.html
    python3 prepare.py upstream-index.html
fi
go run . -preview
