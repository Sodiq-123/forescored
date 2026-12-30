#!/bin/sh
# Daily database backup. Keeps 14 days on the server and, if REMOTE is set,
# copies each backup off the server with rclone (a backup on the same disk is
# lost with the disk) and keeps 14 days there too, as the privacy policy says. Add to the server's crontab, for example:
#   15 3 * * * cd /opt/forescored/deploy && ./backup.sh >> backups/backup.log 2>&1
set -eu
cd "$(dirname "$0")"
mkdir -p backups
file="backups/forescored-$(date +%Y-%m-%d).dump"
docker compose exec -T db pg_dump -U forescored -Fc forescored > "$file.part"
mv "$file.part" "$file"
find backups -name 'forescored-*.dump' -mtime +13 -delete # 14 days old or more
if [ -n "${REMOTE:-}" ]; then
  rclone copy "$file" "$REMOTE"
  rclone delete --min-age 14d --include 'forescored-*.dump' "$REMOTE"
fi
echo "$(date -u +%FT%TZ) backed up $(du -h "$file" | cut -f1) to $file"
