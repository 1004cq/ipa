#!/usr/bin/env bash
set -Eeuo pipefail
DATA_DIR="${DATA_DIR:-/opt/ipa}"
RETENTION="${RETENTION:-24h}"
if ! command -v find >/dev/null; then echo 'find is required' >&2; exit 1; fi
# Use minutes so RETENTION=24h means approximately 24 hours.
seconds=$(python3 - "$RETENTION" <<'PY'
import sys
s=sys.argv[1]
units={'s':1,'m':60,'h':3600,'d':86400}
try:
    n=float(s[:-1]); unit=s[-1]
    if unit not in units or n <= 0: raise ValueError
    print(max(1, int(n*units[unit])))
except Exception:
    print(86400)
PY
)
minutes=$(( seconds / 60 )); [ "$minutes" -lt 1 ] && minutes=1
for dir in uploads logs signed plists icons; do
  [ -d "$DATA_DIR/$dir" ] && find "$DATA_DIR/$dir" -type f -mmin "+$minutes" -delete
 done
echo "Cleanup completed at $(date -Is); retention=${RETENTION}"
