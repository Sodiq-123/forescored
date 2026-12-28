#!/bin/sh
# Daily database backup. Keeps 14 days on the server and, if REMOTE is set,
# copies each backup off the server with rclone (a backup on the same disk is
# lost with the disk). Add to the server's crontab, for example:
#   15 3 * * * cd /opt/hindcast/deploy && ./backup.sh >> backups/backup.log 2>&1
set -eu
cd "$(dirname "$0")"
mkdir -p backups
file="backups/hindcast-$(date +%Y-%m-%d).dump"
docker compose exec -T db pg_dump -U hindcast -Fc hindcast > "$file.part"
mv "$file.part" "$file"
find backups -name 'hindcast-*.dump' -mtime +14 -delete
if [ -n "${REMOTE:-}" ]; then
  rclone copy "$file" "$REMOTE"
fi
echo "$(date -u +%FT%TZ) backed up $(du -h "$file" | cut -f1) to $file"
