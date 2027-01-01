#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"
if [ $# -gt 0 ]; then
    python3 prepare.py "$1"
else
    python3 prepare.py
fi
go run . -preview
