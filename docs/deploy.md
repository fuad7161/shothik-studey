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
4. Put it in `.env` on your laptop (`cp .env.example .env`, then paste it as `DATABASE_URL`). Every `make` command reads it.
5. Create the tables and your admin account **from your laptop** (Render's free plan has no shell):
   ```bash
   make migrate
   make admin EMAIL=fuadul202@gmail.com NAME="Fuad"
   make import FILE=content/your_file.csv      # optional: load questions
   ```
   There is no separate local database: `make run` also uses this Supabase database, so local changes are live.

---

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
   | `DATABASE_URL` | the same Supabase URI as `DATABASE_URL` in your `.env` |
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
make backup        # backs up the database in .env
# → backups/shothik-20261212-210000.dump   (compressed; everything: questions, users, results)
```
Do it **weekly**, and always **before** a big import. To automate it on Linux, run `crontab -e` and add a line like this one, which runs every Sunday at 10:00:
```
0 10 * * 0  cd /home/fuad71/Desktop/Projects/mcq_exam && BACKUP_DATABASE_URL='postgresql://...' B2_REMOTE='b2:shothik-backups' scripts/backup.sh >> backups/backup.log 2>&1
```
Only the newest **10** backups are kept, locally and in B2 (each `.dump` with its `-questions.csv`); older ones are deleted automatically, but only after the new backup was made, checked and uploaded. Change the number with `KEEP=20 make backup`.

A backup can't hang: a dropped connection is noticed within about a minute, each pg_dump attempt is stopped after 10 minutes (`DUMP_TIMEOUT=900` to change), and a failed dump is retried 3 times (`ATTEMPTS`). Ctrl+C stops it at once. Half-written files are always deleted, so `backups/` holds only complete, checked backups. `make import-questions` imports nothing if the backup fails.

**Off-site copy to Backblaze B2:**
1. backblaze.com → B2 Cloud Storage → **Create bucket** `shothik-backups`, **Private**. Optionally set Lifecycle to "keep only the last version".
2. **Application Keys → Add a new key**, limited to that bucket, Read and Write. Note the `keyID` and `applicationKey` (shown once).
3. Install rclone (`sudo dnf install rclone`) and connect it once:
   ```bash
   rclone config create b2 b2 account=<keyID> key=<applicationKey>
   ```
4. Back up with the upload switched on:
   ```bash
   B2_REMOTE='b2:shothik-backups' make backup
   ```
Each dump of 10k questions is only a few MB, so 10 GB holds hundreds of backups.

**Restore** (the script asks before replacing anything, and runs as one transaction: all or nothing):
```bash
# into Supabase: after a bad import, or into a NEW project if the old one is gone.
# The target is never taken from .env, so you always name it on purpose.
make restore FILE=backups/shothik-20261212-210000.dump RESTORE_DATABASE_URL='postgresql://...'
```
**Two files per backup.** Every `make backup` writes:
| File | Holds | Bring it back with |
|---|---|---|
| `shothik-<date>.dump` | **everything**: questions, users, results, exams | `make restore` (above): the whole database, exactly as it was |
| `shothik-<date>-questions.csv` | all questions (with explanations, topics, sources), in the import format | `make import FILE=...`, or just open it in a spreadsheet |

Both are uploaded to B2. The CSV is the easy copy: no Postgres tools needed, readable by a person, and importable into any shothik. database.

**Questions only, from an old `.dump`** (e.g. one made before the CSV existed):
```bash
make recover FILE=backups/shothik-20261214-232359.dump
# → backups/shothik-20261214-232359-recovered.csv   (a temporary database in Docker; the live one is never touched)
make import-check FILE=backups/shothik-20261214-232359-recovered.csv
```
**Export the live questions any time:** `make export` (or `make export FILE=all.csv`).
A question asked in several exams becomes one row per exam; importing links them again ("asked again"), so an export → import round trip gives the same bank.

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
make docker-run        # runs it against the database in .env → http://localhost:8080
```
