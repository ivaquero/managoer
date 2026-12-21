#!/usr/bin/env bash
# PostgreSQL 每日备份示例：保留 14 天。生产环境请接入计划任务/定时器并定期做恢复演练。
set -euo pipefail
DSN="${FARM_DATABASE_URL:-postgres://postgres@127.0.0.1:5432/farm_platform?sslmode=disable}"
BACKUP_DIR="${1:-./backups}"
mkdir -p "$BACKUP_DIR"
STAMP="$(date +%Y%m%d-%H%M%S)"
pg_dump "$DSN" -Fc -f "$BACKUP_DIR/farm_platform-$STAMP.dump"
find "$BACKUP_DIR" -name 'farm_platform-*.dump' -mtime +14 -delete
echo "backup written: $BACKUP_DIR/farm_platform-$STAMP.dump"
