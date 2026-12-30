#!/usr/bin/env bash
# Joins this server without internet. Run it with sudo.
set -euo pipefail
cd "$(dirname "$0")"
exec ./rozaneh join --invitation invitation.json "$@"
