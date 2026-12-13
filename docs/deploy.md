# Going live for free: Supabase + Render + Backblaze

```
 students ──HTTPS──▶  Render (free web service, Docker)  ──TLS──▶  Supabase (free Postgres)
                          shothik. Go binary                             all data
 your laptop ── make backup ──▶ backups/*.dump ── rclone ──▶ Backblaze B2 (free 10 GB)
```

| Service | What it does here | Free limit that matters |
|---|---|---|
| **Supabase** | The Postgres database | 500 MB of data per organization. The project pauses after 7 days without database activity. No automatic backups on the free plan |
| **Render** | Runs the Docker image | 512 MB RAM, 750 hours/month. Sleeps after 15 min without visitors; the first request after that waits ~1 min |
| **Backblaze B2** | Off-site copy of your backups (and later, question images) | 10 GB free |

Everything below costs ৳0. The only optional cost is the shothik.study domain.

---

## 1. Supabase (database)

1. Sign up at supabase.com → **New project**.
   - Name: `shothik`, **Region: Southeast Asia (Singapore)**, the closest to Bangladesh.
   - Database password: generate a long one and save it in a password manager.
   - Keep **only this project** in the organization. The 500 MB free quota is shared across all projects in an org.
2. When it's ready: **Connect** (top bar) → **Session pooler**. Copy the URI. It looks like:
   ```
   postgresql://postgres.abcdefghijklmnop:[YOUR-PASSWORD]@aws-0-ap-southeast-1.pooler.supabase.com:5432/postgres
   ```
   Put your password in, and add `?sslmode=require` at the end. This is your **`DATABASE_URL`**.
   - Use the **Session pooler (port 5432)**. The "Direct connection" is IPv6-only, and Render can't reach it. Don't use the Transaction pooler (port 6543) either: the app uses prepared statements, which it doesn't support.
3. Optional but recommended: **Project Settings → Data API → turn off "Enable Data API"**. shothik. doesn't use it. (Migration `00003` already locks every table with Row Level Security, so the public "anon" key can't read or change anything even if the Data API stays on.)
4. Create the tables and your admin account **from your laptop** (Render's free plan has no shell):
   ```bash
   export DATABASE_URL='postgresql://postgres.xxxx:PASSWORD@aws-0-ap-southeast-1.pooler.supabase.com:5432/postgres?sslmode=require'
   go run ./cmd/web migrate
   go run ./cmd/web create-admin -email fuadul202@gmail.com -name "Fuad"
   go run ./cmd/web import content/your_file.csv      # optional: load questions straight into Supabase
   unset DATABASE_URL                                   # so local commands go back to your local DB
   ```

## 2. GitHub (Render deploys from it)

```bash
# create an EMPTY private repo on github.com first (no README), then:
git remote add origin git@github.com:<you>/shothik.git
git push -u origin main
```
Before pushing, check `git status` for anything secret. `.env` and `backups/` are already in `.gitignore`.

## 3. Render (the web app)

1. Sign up at render.com with GitHub.
2. **New → Blueprint** → pick the repo. Render reads `render.yaml` (free plan, Docker, Singapore, health check `/healthz`).
   - Or **New → Web Service** → the repo → Runtime **Docker**, Instance type **Free**, Region **Singapore**, Health check path `/healthz`.
3. Environment variables (dashboard → your service → **Environment**):
   | Key | Value |
   |---|---|
   | `DATABASE_URL` | the Supabase session pooler URI from step 1.2 |
   | `APP_ENV` | `prod` (set already by render.yaml and the Dockerfile) |
   | `DB_MAX_CONNS` | `5`. The free pooler allows only a few connections |
4. Deploy. In a few minutes you get `https://shothik.onrender.com` (or similar). Open `/healthz`, which should say `ok`, then `/admin`.
5. Every `git push` to `main` redeploys automatically. Migrations run on start.

**Custom domain (optional):** buy `shothik.study`, then in Render go to **Settings → Custom Domains** and add it. Render shows the DNS records to set at your registrar. HTTPS is free and automatic.

## 4. Keep it awake (free)

Two free-plan habits hurt a real site:
- **Render** sleeps after 15 minutes with no visitors. The next student waits about a minute.
- **Supabase** pauses the project after 7 days with no database activity.

Fix both with a free pinger: on **cron-job.org** (free), create a job that opens
`https://<your-app>.onrender.com/readyz` **every 10 minutes**. `/readyz` also queries the database, so Supabase sees activity too.
One service running all month is about 730 hours, which fits in Render's 750 free hours. Don't run a second free service from the same account with the pinger on.

## 5. Backups (local + Backblaze)

Supabase's free plan keeps **no** backups for you. These scripts make your own.

**Back up** (from your laptop; needs Docker):
```bash
make backup BACKUP_DATABASE_URL='postgresql://postgres.xxxx:PASSWORD@...pooler.supabase.com:5432/postgres?sslmode=require'
# → backups/shothik-20261212-210000.dump   (compressed; everything: questions, users, results)
```
Do it **weekly**, and always **before** a big import. To automate it on Linux, run `crontab -e` and add a line like this one, which runs every Sunday at 10:00:
```
0 10 * * 0  cd /home/fuad71/Desktop/Projects/mcq_exam && BACKUP_DATABASE_URL='postgresql://...' B2_REMOTE='b2:shothik-backups' scripts/backup.sh >> backups/backup.log 2>&1
```
The script never deletes anything. When you have more than 30 backups it lists the old ones so you can remove them yourself.

**Off-site copy to Backblaze B2:**
1. backblaze.com → B2 Cloud Storage → **Create bucket** `shothik-backups`, **Private**. Optionally set Lifecycle to "keep only the last version".
2. **Application Keys → Add a new key**, limited to that bucket, Read and Write. Note the `keyID` and `applicationKey` (shown once).
3. Install rclone (`sudo dnf install rclone`) and connect it once:
   ```bash
   rclone config create b2 b2 account=<keyID> key=<applicationKey>
   ```
4. Back up with the upload switched on:
   ```bash
   B2_REMOTE='b2:shothik-backups' make backup BACKUP_DATABASE_URL='postgresql://...'
   ```
Each dump of 10k questions is only a few MB, so 10 GB holds hundreds of backups.

**Restore** (the script asks before replacing anything, and runs as one transaction: all or nothing):
```bash
# into your local Docker Postgres (to inspect, or to run the site locally from a backup)
make restore FILE=backups/shothik-20261212-210000.dump

# into Supabase: after a bad import, or into a NEW project if the old one is gone
make restore FILE=backups/shothik-20261212-210000.dump RESTORE_DATABASE_URL='postgresql://...new project...'
```
To get a file back from B2 first: `rclone copy b2:shothik-backups/shothik-20261212-210000.dump backups/`.

**Disaster recovery:** if Supabase ever deletes or loses the project, create a new project (step 1). Then restore the latest dump into it, paste the new `DATABASE_URL` into Render, and the site is back.

Your question CSV files in `content/` are a second backup of the questions themselves. Keep them in git.

## 6. Watch the size

Run this in Supabase → **SQL editor**:
```sql
SELECT pg_size_pretty(pg_database_size(current_database())) AS total,
       pg_size_pretty(pg_total_relation_size('attempt_items')) AS answers,
       (SELECT count(*) FROM questions) AS questions;
```
Supabase also shows the size under **Reports → Database**, and emails the owner when the org nears its quota.
Measured on this schema: **10,000 questions ≈ 42 MB**, and **every 1,000 finished 50-question exams ≈ 12 MB**.

## Local check of the production image

```bash
make docker-build      # builds the same image Render builds (~27 MB)
make docker-run        # runs it against your local Postgres → http://localhost:8080
```
