#!/bin/bash
# 清理超过 24 小时的临时文件

DATA_DIR="${DATA_DIR:-/opt/ipa}"

find "$DATA_DIR/uploads" -type f -mtime +1 -delete 2>/dev/null
find "$DATA_DIR/signed" -type f -mtime +1 -delete 2>/dev/null
find "$DATA_DIR/plists" -type f -mtime +1 -delete 2>/dev/null

echo "Cleanup completed at $(date)"
