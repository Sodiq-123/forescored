# Hosting Forescored on your own server

One small server runs three containers: **Postgres**, **the app** (which also serves the UI) and **Caddy**, which gets
and renews the HTTPS certificate by itself. Everything the app knows lives in Postgres, so a database backup is a full
backup.

> **Before you open it to the public, check the data licences.** Forescored fetches most prices from Yahoo Finance's
> unofficial feed, which is fine for running it for yourself but not licensed for showing to the public. See
> [DECISIONS.md](../DECISIONS.md) §8.23. An invite-only beta for a few people is a different matter from an open
> website.

## What you need

- **A server with 4 GB of memory** (model training needs it), Ubuntu 24.04, and about 20 GB of disk. For example
  Hetzner CX22 (about €5 a month) or a DigitalOcean 4 GB droplet (about $24 a month).
  **Free:** an Oracle Cloud "Always Free" Arm server (2 CPUs, 12 GB; checked 2 Jan 2027) is big enough, and every image here
  has an Arm version. Sign-up needs a card that isn't prepaid or virtual, and can be refused. Oracle may take back a server
  whose CPU, network and memory use all stay under 20% for a week. This setup hasn't been tried there yet.
  **Not Render's free plan:** it has 512 MB of memory, sleeps after 15 minutes without visitors, deletes its free database
  after 30 days and blocks the ports that email needs.
- **A domain name**, with an A record pointing at the server's IP address (and AAAA for IPv6, if it has one).
- **Somewhere off the server for backups**: an S3-compatible bucket (Backblaze B2, Cloudflare R2) or a Hetzner
  Storage Box, reached with [rclone](https://rclone.org).
- Optional: an email account that can send mail by SMTP (for password resets), and API keys (Anthropic, Twelve Data,
  CoinGecko) as in `.env.example`.

## 1. Prepare the server

```bash
ssh root@YOUR_SERVER
apt update && apt upgrade -y
curl -fsSL https://get.docker.com | sh
ufw allow OpenSSH && ufw allow 80 && ufw allow 443 && ufw --force enable
git clone https://github.com/Sodiq-123/forescored.git /opt/forescored
cd /opt/forescored/deploy
```

## 2. Settings

```bash
cp env.example .env          # DOMAIN and POSTGRES_PASSWORD (openssl rand -hex 24)
cp ../.env.example app.env   # the app's own settings
nano .env app.env
```

In `app.env` set at least:

| Setting | Value |
| --- | --- |
| `APP_URL` | `https://your-domain` (this marks the sign-in cookie Secure) |
| `TIMEZONE` | for example `Africa/Lagos` (the scheduled runs use it) |
| `SIGNUP` | `invite` while you run a beta |
| `SCHEDULED_AI_LIMIT` | how many symbols each scheduled run sends to Claude (default 40) |
| `RESEARCH_BUDGET_USD`, `MEMBER_*` | the spending caps |
| `SMTP_*` | for password-reset emails |

**Leave `ALPHAVANTAGE_API_KEY` empty** on a server other people use, invited or not: its free key is licensed for one
person's private use only.

Leave `DATABASE_URL`, `ADDR` and `TRUSTED_PROXIES` out: `compose.yml` sets them. Both `.env` and `app.env` hold
secrets and are kept out of git.

## 3. Start it

```bash
docker compose up -d --build
docker compose logs -f app     # wait for "listening"; Ctrl-C to stop following
```

On first start the app creates its tables, then downloads price and earnings history and trains its models in the
background (an hour or more). With no accounts yet, it prints a one-time sign-up link:

```bash
docker compose logs app | grep "no accounts yet"
```

Open that link (with your domain in place of `localhost:8080`) to create the admin account. Then check
`https://your-domain/healthz` answers `{"ok":true}`.

### Moving your existing data across instead

To keep your history, models, track record and account, restore your local database into the new one before the
first start of the app:

```bash
# On your computer:
pg_dump -Fc market_oracle > forescored.dump
scp forescored.dump root@YOUR_SERVER:/opt/forescored/deploy/

# On the server:
docker compose up -d db
docker compose exec -T db pg_restore -U forescored -d forescored --no-owner < forescored.dump
docker compose up -d --build
```

## 4. Backups

```bash
rclone config                                  # add a remote, e.g. "b2"
crontab -e
# add:  15 3 * * * cd /opt/forescored/deploy && REMOTE=b2:your-bucket/forescored ./backup.sh >> backups/backup.log 2>&1
./backup.sh                                    # run one now to check it works
```

Backups are kept 14 days, on the server and on the remote. If the remote keeps old versions of deleted files, turn that
off or limit it to a day, or deleted accounts will outlive what the privacy policy says. **Test a restore** once, into a scratch database,
before you rely on them.

## 5. Monitoring

Add `https://your-domain/healthz` to a free uptime checker (UptimeRobot, Better Stack) so you're emailed if the site
goes down. The admin page shows the last scheduled run and any error.

## Updating

```bash
cd /opt/forescored && git pull && cd deploy && docker compose up -d --build
```

The schema updates itself on start. Take a backup first (`./backup.sh`).

## Notes

- **Logs** go to the server's journal, because failed sign-ins are logged with an IP address and the privacy policy
  promises to delete those after 30 days. Set that limit once, before the first start (`docker compose logs` still
  works):

  ```bash
  sudo mkdir -p /etc/systemd/journald.conf.d
  printf '[Journal]\nStorage=persistent\nMaxRetentionSec=29day\nMaxFileSec=1day\n' | sudo tee /etc/systemd/journald.conf.d/retention.conf
  sudo systemctl restart systemd-journald
  ```
- **Before going public**, put the terms of use and privacy policy (drafts in `docs/legal/`) on the site, after a
  lawyer has reviewed them.
