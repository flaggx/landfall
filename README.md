# Landfall

**Make landfall on your own VPS.** Open-source CLI for Git deploys with managed-platform convenience — secrets, Postgres, Redis, HTTPS, backups — without big-cloud lock-in.

MIT licensed. Contributions welcome — see [CONTRIBUTING.md](CONTRIBUTING.md).

```bash
cd /path/to/your-webapp
landfall deploy --env prod
```

Formerly known as `vpsdeploy`. Existing `vpsdeploy.toml` and `~/.config/vpsdeploy/` still work.

## Who Landfall is for

Landfall targets a narrow niche: **solo developers and small teams who want a single Ubuntu VPS (or a small set of them) to feel like a managed platform**, without Docker, Kubernetes, or a self-hosted PaaS control plane on the box.

You write an app (especially Next.js standalone), point DNS at a VPS, and use a local CLI — or an AI agent running that CLI — to harden the host, ship code over Git, wire Caddy/HTTPS, Postgres, Redis, secrets, and backups. The app runs as a normal **systemd** service. There is no dashboard daemon eating RAM on the server.

**Choose Landfall if you want:**

- Full control and predictable cost on Hetzner / DigitalOcean / similar
- Deploy from your laptop (or CI / an agent) via SSH — nothing permanent installed except the app stack
- Secrets kept locally under `~/.config/landfall/`, never in git
- Opinionated defaults for Node/Next + Caddy + Postgres + Redis on Ubuntu
- A workflow that is easy to script and safe to hand to an AI coding agent

**Choose something else if you want:**

- Git-push Heroku UX with a web UI → [Dokku](https://dokku.com/), [Coolify](https://coolify.io/), [CapRover](https://caprover.com/)
- Zero-downtime container deploys without a PaaS → [Kamal](https://kamal-deploy.org/)
- Elastic scale, multi-region, or “never SSH” → a managed platform (Vercel, Fly, Railway, etc.)
- Highly custom multi-service infra → Ansible / Terraform and your own playbooks

### Pros

- Thin local CLI; the VPS stays a normal Linux box you can still reason about
- No Docker/registry required for the default path
- Built-in path for secrets, DB/Redis bootstrap, HTTPS, hardening, health checks, backups
- Legacy `vpsdeploy.toml` / `~/.config/vpsdeploy` still work after the rename
- Agent-friendly command surface (see [Use with your AI agent](#use-with-your-ai-agent))

### Cons

- You own the server: updates, disk, incidents, and capacity planning are yours
- Best-fit is Ubuntu + Node/Next standalone; other stacks need more DIY
- Not a multi-tenant PaaS — one opinionated deploy model, not 200 one-click templates
- Zero-downtime and blue/green are not the primary design (systemd restart + health check)
- Smaller ecosystem than Kamal / Coolify / Dokku — expect to read the README and open issues

### Why someone would use it

PaaS bills and limits pushed you toward a VPS, but you do not want to reinvent deploy scripts every project — and you also do not want a heavyweight control plane or Docker as a prerequisite. Landfall is the middle path: **managed-platform habits on infrastructure you own**, optimized for a few serious apps rather than a fleet of experiments.

### Supported vs experimental

**Supported core path**

`init` → `security harden` → `bootstrap` → optional `db` / `redis` bootstrap → `secrets` → `deploy` → `check` / `status` / `logs`

Also supported: local `db backup`, `db backups`, `db restore`, `db schedule`.

**Experimental** (available, but expect manual follow-up — not marketed as ready)

- `db replica bootstrap` — changes primary Postgres listen/HBA/WAL; production-risky
- `db pooler` — installs PgBouncer with placeholder auth; finish `userlist.txt` yourself
- `db backup --upload` / `db schedule --upload` — off-site S3 path; verify your bucket/credentials before relying on it
- HA failover (Patroni) — roadmap only

## Table of contents

- [Who Landfall is for](#who-landfall-is-for)
- [Install](#install)
- [Use manually](#use-manually)
- [Use with your AI agent](#use-with-your-ai-agent)
- [Day-to-day commands](#day-to-day-commands)
- [Commands reference](#commands-reference)
- [Managing secrets](#managing-secrets)
- [PostgreSQL](#postgresql-on-the-vps)
- [Redis](#redis-on-the-vps)
- [Database backups & scale](#database-backups--scale)
- [Security hardening](#vps-security-hardening)
- [Setup validation](#setup-validation-landfall-check)
- [Configuration](#configuration)
- [How it works](#how-it-works)
- [Troubleshooting](#troubleshooting)
- [Contributing](#contributing)
- [Security & license](#security--license)

---

## Install

You need SSH access to an Ubuntu 22.04/24.04 VPS.

**Recommended:** download a Linux binary (amd64 or arm64) from the [latest release](https://github.com/flaggx/landfall/releases/latest), check it against `checksums.txt`, and put `landfall` on your `PATH`.

With Go installed (version per `go.mod`, currently 1.25+):

```bash
go install github.com/flaggx/landfall/cmd/landfall@latest
```

From source:

```bash
git clone https://github.com/flaggx/landfall.git
cd landfall
make install    # builds and copies to ~/bin/landfall
```

Or:

```bash
go build -ldflags "-X github.com/flaggx/landfall/internal/cli.Version=dev" -o ~/bin/landfall ./cmd/landfall/
```

Ensure `~/bin` (or your Go bin dir, usually `$(go env GOPATH)/bin`) is on your `PATH`, then:

```bash
landfall version
landfall --help
```

**Makefile:** `make build` · `make install` · `make test` · `make vet` · `make fmt` · `make check` · `make clean`

---

## Use manually

### Prerequisites

- Ubuntu VPS with root SSH (first-time user setup)
- App repo on GitHub (Next.js works best with `output: 'standalone'`)
- Health endpoint that returns JSON with `"ok": true` — see [templates/health-route.ts.example](templates/health-route.ts.example)
- Domain pointed at the VPS if you want HTTPS via Caddy

### One-time setup

Run these from your **webapp** repo (not this tooling repo). Real `landfall.toml` belongs with the app.

```bash
# 1. Install the CLI (once on your laptop)
cd /path/to/landfall && make install

# 2. Create config + secrets store
cd /path/to/your-webapp
landfall init
landfall secrets init
# Commit landfall.toml to the app repo. Never commit secrets.
```

On the VPS as **root**, create a deploy user:

```bash
adduser deploy
usermod -aG sudo deploy
echo "deploy ALL=(ALL) NOPASSWD:ALL" > /etc/sudoers.d/deploy
chmod 440 /etc/sudoers.d/deploy
```

From your laptop:

```bash
ssh-copy-id -i ~/.ssh/id_ed25519 deploy@YOUR_VPS_IP
ssh deploy@YOUR_VPS_IP "echo connected"
```

Then, from the webapp repo:

```bash
landfall security harden --env prod
landfall bootstrap --env prod          # add printed deploy key to GitHub → Deploy keys
# optional:
landfall db bootstrap --env prod --save-secret
landfall redis bootstrap --env prod --save-secret
landfall secrets check

landfall deploy --env prod
landfall check --env prod
```

For HTTPS, bootstrap with `--caddy` and point DNS at the VPS.

### Day-to-day

```bash
cd /path/to/your-webapp
git push origin main
landfall deploy --env prod
landfall status --env prod
landfall logs --env prod -f
```

Rollback:

```bash
landfall deploy --env prod --ref <commit-or-tag>
```

---

## Use with your AI agent

`landfall` is designed so a coding agent (Cursor, Claude Code, Codex, etc.) can operate it the same way you would — from your machine, against your VPS, using your local secrets.

### What the agent needs

| Item | Notes |
|------|--------|
| CLI on `PATH` | `make install` so `landfall` works in the agent terminal |
| Webapp as the working directory | Commands expect `landfall.toml` in the app repo |
| SSH key already trusted | `ssh deploy@YOUR_VPS` works without prompts |
| Secrets already set (or agent asks you to set them) | Values live in `~/.config/landfall/secrets.toml` — **never** paste secrets into chat if you can avoid it |

### Paste this into your agent (starter prompt)

```text
You are helping me operate Landfall (CLI: `landfall`) for my webapp.

Rules:
- Run all landfall commands from the webapp repo (where landfall.toml or legacy vpsdeploy.toml lives).
- Never commit ~/.config/landfall/secrets.toml, ~/.config/vpsdeploy/secrets.toml, .env*, or private keys.
- Never print secret values; use `landfall secrets get <name>` (masked) unless I explicitly ask to reveal.
- Prefer `landfall secrets set <name>` (interactive) over putting secrets in command lines or chat.
- Before first deploy: ensure harden → bootstrap → optional db/redis → secrets check → deploy → check.
- After code changes I push to GitHub: run `landfall deploy --env <env>` and confirm health.
- If a command fails, read `landfall logs --env <env>` and fix forward; don't force-push or wipe the VPS unless I ask.

Project path: /path/to/your-webapp
Environment: prod
```

### Suggested Cursor / project rule

Save something like this as a project rule so every chat inherits it:

```text
This app deploys with Landfall (`landfall` CLI). Deploy config is landfall.toml
(or legacy vpsdeploy.toml) in this repo.
Secrets are local only (~/.config/landfall or ~/.config/vpsdeploy).
To ship: commit/push, then `landfall deploy --env prod` from the repo root.
Never commit secrets or put production IPs into the public Landfall tooling repo.
```

### Safe agent workflows

**Deploy latest**

```text
Push isn't needed if I already pushed. From the webapp root, run
landfall deploy --env prod and summarize success or paste the failing step + logs.
```

**First-time bring-up**

```text
Walk me through landfall first-time setup for this repo. Run non-destructive
commands yourself; stop and ask before harden, bootstrap, db bootstrap, or deploy.
```

**Add a secret**

```text
I need RESEND_API_KEY in prod. Show me the landfall.toml env entry to add,
then tell me to run: landfall secrets set resend_api_key
Do not ask me to paste the key into chat.
```

**Debug a bad deploy**

```text
landfall deploy --env prod failed. Run status + logs, identify the failing
stage (sync/build/health), and propose a fix. Don't restart services in a loop.
```

### What not to let the agent do

- Commit or push secrets, `.pem` keys, or full connection strings into git
- Put the API key in the **secret name** (name is `resend_api_key`; value is the key)
- `git push --force` to `main` / rewrite history without an explicit ask
- Expose Postgres/Redis ports on the public internet
- Dump `--reveal` secrets into the conversation transcript

---

## Day-to-day commands

| Goal | Command |
|------|---------|
| Deploy | `landfall deploy --env prod` |
| Deploy a ref | `landfall deploy --env prod --ref v1.2.0` |
| Status | `landfall status --env prod` |
| Logs | `landfall logs --env prod -f` |
| Full audit | `landfall check --env prod` |
| DB backup | `landfall db backup --env prod` |
| Schedule backups | `landfall db schedule --env prod` |

Typical loop:

```bash
git add . && git commit -m "…" && git push origin main
landfall deploy --env dev    # optional
landfall deploy --env prod
```

---

## Commands reference

| Command | Description |
|---------|-------------|
| `landfall init` | Create `landfall.toml` unless this directory already contains it or a legacy `vpsdeploy.toml` |
| `landfall bootstrap --env prod` | One-time VPS app setup |
| `landfall bootstrap --env prod --caddy` | Bootstrap + Caddy HTTPS |
| `landfall deploy --env prod` | Pull, build, restart, health check |
| `landfall deploy --env prod --ref <ref>` | Deploy a specific git ref |
| `landfall status` / `logs` | Service status and systemd logs |
| `landfall secrets …` | Local secrets store (see below) |
| `landfall db bootstrap` | Install Postgres + create DB/user |
| `landfall db backup` / `backups` / `restore` / `schedule` | Local backups (S3 upload optional) |
| `landfall db replica bootstrap --replica-host <ip>` | Streaming read replica (**experimental**) |
| `landfall db pooler` | PgBouncer on the DB host (**experimental**) |
| `landfall redis bootstrap` | The environment's own Redis instance + ACL user |
| `landfall redis migrate` | Move an environment from the shared Redis to its own instance, with its data |
| `landfall security harden` / `status` | Ubuntu hardening |
| `landfall check` | Full setup validation |
| `landfall version` | Print CLI version |

**Global flag:** `--project-dir` (default `.`) — directory containing `landfall.toml`.

---

## Managing secrets

Secrets live in `~/.config/landfall/secrets.toml` (mode `0600`). Reference them from the app's `landfall.toml`:

```toml
[environments.prod.env]
DATABASE_URL = "{{secret:prod_db_url}}"
```

```bash
landfall secrets init
landfall secrets set prod_db_url          # hidden prompt (preferred)
landfall secrets list
landfall secrets get prod_db_url          # masked
landfall secrets check                    # from webapp repo
landfall secrets delete prod_db_url --yes
```

At deploy time, values are resolved **on your machine** and written to the VPS as `.env.production`. They are never committed by this tool.

---

## PostgreSQL on the VPS

```bash
landfall db bootstrap --env prod --save-secret
landfall db status --env prod
```

Defaults for project `my-webapp` / env `prod`: database + user `my_webapp_prod`, secret `prod_db_url`.

```toml
[environments.prod.env]
DATABASE_URL = "{{secret:prod_db_url}}"

# Optional overrides / dedicated DB host:
# [environments.prod.postgres]
# database = "my_webapp_prod"
# user = "my_webapp_prod"
# host = "203.0.113.20"       # dedicated DB VPS
# app_host = "203.0.113.10"   # app VPS allowed in pg_hba + UFW
```

Co-located default uses `localhost` only (not exposed publicly).

---

## Redis on the VPS

```bash
landfall redis bootstrap --env prod --save-secret
landfall redis status --env prod
```

```toml
[environments.prod.env]
REDIS_URL = "{{secret:prod_redis_url}}"
```

**Each environment gets its own Redis instance**, run by the
`redis-server` package's `redis-server@<name>` unit (`<name>` is
`<project>-<env>`, e.g. `redis-server@my-webapp-dev`), with its own port,
memory limit, data and users. Environments on one VPS (and other projects
on it) can't read, flush or crowd out each other's data. A single shared
Redis can't offer that: its users can switch to any DB index, `FLUSHALL`
wipes every environment, and they all share one memory limit.

What `redis bootstrap` sets up, and re-checks on every run:

- **The instance**: `/etc/redis/redis-<name>.conf` (managed by Landfall),
  data and `aclfile` in `/var/lib/redis/<name>/`, listening on `127.0.0.1`.
  Without `port`, bootstrap picks the first free port from 6380 and keeps it.
- **A memory limit**: 128 MB by default, no limit for `prod`/`production`.
  At the limit, writes fail with an `OOM` error (`noeviction`) instead of
  keys silently disappearing, which queues such as BullMQ require. For a
  pure cache, `allkeys-lru` evicts old keys instead.
- **A password on the instance's built-in `default` user**, generated on the
  server in `/etc/landfall/redis-admin-<name>` (root only). It never leaves
  the server.
- **The app's ACL user**, which can use every key and command in its own
  instance except the admin ones (`ACL`, `CONFIG`, `SHUTDOWN`, ...).

Running it again is safe: it only restarts the instance when its config
changed (Redis saves its data on a clean stop), and it keeps the password
unless you pass `--reset-password`.

```toml
# Optional, per environment
[environments.dev.redis]
maxmemory = "256mb"             # or "0" for no limit
maxmemory_policy = "allkeys-lru" # default noeviction
port = 6390                     # default: picked from 6380 up
```

### Moving an environment off the shared Redis

Landfall 0.4 and older kept every environment in one Redis on port 6379,
told apart only by DB index. `landfall check` warns about environments still
there, and `redis bootstrap` refuses to start them on an empty instance.
Move each one, prod included, with:

```bash
landfall redis migrate --env dev
```

It creates the environment's instance, **stops the app**, copies the
environment's keys (`MIGRATE ... COPY`: types, TTLs and odd key names are
kept, and the shared Redis keeps its copy), saves the new `REDIS_URL` secret,
rewrites `.env.production` on the server, starts the app and runs its health
check. The app is down for a few seconds; nothing else is restarted or
rebuilt. The DB index it copies is the one in the environment's current
`REDIS_URL` secret (or `--from-db`); if another environment on the host uses
the same index, migrate stops rather than copy that environment's keys too.

Before switching, migrate keeps the old URL in the secret
`<env>_redis_url_previous`, so a rollback is one command (migrate prints it):

```bash
landfall secrets set prod_redis_url --value "$(landfall secrets get prod_redis_url_previous --reveal)" && landfall deploy --env prod
```

Once you're happy, `landfall redis status --env <env>` shows how to remove
the old user from the shared Redis; then delete the kept URL with
`landfall secrets delete <env>_redis_url_previous`. When no environment uses
the shared Redis anymore, you can stop it:
`sudo systemctl disable --now redis-server`. To start an environment on an
empty instance instead, use `landfall redis bootstrap --fresh`.

---

## Database backups & scale

### Backups

```bash
landfall db backup --env prod
landfall db backup --env prod --upload   # needs S3-compatible config + secrets
landfall db backups --env prod
landfall db restore --env prod --file /var/backups/landfall/prod/NAME.dump --yes
landfall db schedule --env prod          # daily systemd timer (UTC)
landfall db schedule --env prod --upload --hour 3
```

For uploads, set in `landfall.toml`:

```toml
[environments.prod.postgres]
backup_s3_endpoint = "https://<account>.r2.cloudflarestorage.com"
backup_s3_bucket = "my-backups"
backup_s3_prefix = "landfall/my-webapp/prod"
backup_s3_region = "auto"
```

And secrets: `backup_s3_access_key`, `backup_s3_secret_key`. Verify a manual `--upload` before depending on scheduled off-site copies.

**Know when a backup didn't happen.** A timer that stops firing, or a dump
or upload that fails, is silent by default. Pass a dead man's switch URL
(for example a [Healthchecks.io](https://healthchecks.io) check with a one-day
period) and the backup script requests it after every successful run, or
`<url>/fail` when any step fails, so the service alerts you either way:

```bash
landfall db schedule --env prod --upload --ping-url https://hc-ping.com/<uuid>
```

Re-running `db schedule` rewrites the script, so pass `--ping-url` (and
`--upload`) every time.

### Scale ladder (self-hosted “managed” feel)

1. **Vertical** — resize the VPS  
2. **Backups** — `db backup` / `db schedule` (+ off-site after you verify uploads)  
3. **Dedicated DB host** — `postgres.host` + `app_host`, then `db bootstrap`  
4. **Pooler** — `landfall db pooler --env prod` (**experimental**; finish auth manually)  
5. **Read replica** — `landfall db replica bootstrap --env prod --replica-host <ip>` (**experimental**)  
6. **HA failover** — roadmap (Patroni), not automated yet  

---

## VPS security hardening

```bash
landfall security harden --env prod
landfall security status --env prod
```

Configures unattended-upgrades, UFW (22/80/443), fail2ban, SSH hardening drop-in, and secret file permissions. Run once per VPS after the deploy user can SSH with a key.

Optional: `--ssh-disable-password` (only after keys work), `--auto-reboot`.

---

## Setup validation (`landfall check`)

```bash
landfall check --env prod
```

Audits secrets, SSH, hardening, Node, systemd, the service's user and sandbox, Postgres/Redis (if configured), and the health endpoint (`"ok": true`).

---

## Configuration

| File | Location | In git? |
|------|----------|---------|
| `landfall.toml` (or legacy `vpsdeploy.toml`) | **Your webapp** repo root | Yes (no secrets) |
| `secrets.toml` | `~/.config/landfall/` or legacy `~/.config/vpsdeploy/` | **No** |
| `config.toml` | same config dir | **No** (e.g. custom SSH key path) |

Example config: [templates/landfall.toml.example](templates/landfall.toml.example).

**Required per environment:** `host`, `user`, `path`, `branch`, `port`.

**Optional per environment:** `build` (`"remote"` or `"local"`), `release_command`, `app_user` (the user the app runs as; default `<project>-<env>`).

Do **not** commit real project configs into *this* tooling repository — only into your **app** repo. New projects should use `landfall.toml`; existing `vpsdeploy.toml` keeps working.

---

## How it works

```mermaid
sequenceDiagram
    participant CLI as landfall_CLI
    participant VPS as VPS
    participant GH as GitHub

    CLI->>VPS: SSH connect
    CLI->>VPS: git fetch and checkout ref
    VPS->>GH: pull via deploy key
    CLI->>VPS: write .env.production
    CLI->>VPS: npm ci and build
    CLI->>VPS: systemctl restart plus health check
    VPS-->>CLI: deploy result
```

1. Preflight → 2. Sync git → 3. Write env → 4. Build on VPS → 5. Activate → 6. Release command (if set) → 7. Restart systemd → 8. Health check  

### Building on your own machine (`build = "local"`)

A small VPS can take many minutes to compile an app and may run out of memory
doing it. With a local build, Landfall compiles on the machine running the
CLI and uploads the result:

```toml
[environments.prod]
build = "local"                               # or pass --build local
release_command = "npx drizzle-kit migrate"   # optional; runs on the VPS
```

1. Preflight → 2. Local preflight → 3. Build locally → 4. Sync git on the VPS → 5. Write env → 6. Upload (rsync) → 7. Activate → 8. Release command → 9. Restart → 10. Health check

What to know:

- **Same platform required.** The build machine must have the same OS and CPU
  as the VPS (`uname -sm`), and the same Node.js major version. A Node
  mismatch stops the deploy unless you pass `--allow-node-mismatch`.
- **It builds the pushed ref, not your working tree.** Landfall keeps a
  private clone under your user cache directory (`landfall/builds/`), checks
  out the exact commit, and wipes untracked files before each build, so
  uncommitted changes and local `.env` files are never uploaded.
- **The server is untouched until the build succeeds.**
- **Your build must not need the database.** Environment values are passed to
  the build, but `127.0.0.1` in a `DATABASE_URL` now means your machine. Put
  migrations in `release_command`; Landfall sets `LANDFALL_RELEASE=1` during
  the build (local or remote) whenever a release command is configured, so a
  build script can skip its own migration step. `LANDFALL_BUILD` is `local`
  or `remote`.
- **The upload mirrors the build onto the deploy path** (including
  `node_modules`, so the release command has its tools). Files on the server
  that are not part of the build are deleted, except `.git`, `.env*`,
  `.deploy-meta`, `.next/cache` and the running app's cache
  (`.next/standalone/.next/cache`). The first upload is large; later ones only
  send what changed.
- `release_command` is run as shell on the VPS with the app's environment
  loaded. It comes from your own config, like a `package.json` script.

See [SECURITY.md](SECURITY.md#local-builds) for the trade-offs.

### VPS layout after bootstrap

```
/var/www/my-webapp-prod/                   # owned by the deploy user, group my-webapp-prod, 750
/etc/systemd/system/my-webapp-prod.service
/etc/caddy/landfall/my-webapp-prod.caddy   # if --caddy
```

### The app runs as its own user

The deploy user needs sudo, so Landfall doesn't run your app as it: a
compromised app would be root. `bootstrap` creates a system user named after
the service (`my-webapp-prod`, or `app_user`), with no shell, no home, no
password and no sudo, and the systemd unit runs the app as that user:

- **The app can read its code but not change it.** The deploy user owns the
  deploy path; the app user's group can read it, and nobody else can.
- **The only place it can write is Next.js's runtime cache**
  (`.next/standalone/.next/cache`, for the image optimizer and data cache;
  ISR pages need a cache handler, see [below](#isr-and-the-read-only-code)).
  The rest of the filesystem is read-only to it (`ProtectSystem=strict`), and
  it gets a private `/tmp`.
- **It can't gain privileges.** `NoNewPrivileges` stops sudo and setuid
  programs, along with the usual systemd sandboxing (kernel, devices, clock,
  namespaces).
- **`.env.production` stays readable by the deploy user only.** systemd reads
  it as root when it starts the app.

If your app writes files to disk, put them in object storage or a database
instead; a write anywhere else fails with "read-only file system".
`landfall check` fails while the service still runs as root or as the deploy
user.

### ISR and the read-only code

Next.js's built-in cache saves pages regenerated by ISR (`revalidate`,
`revalidatePath`, `revalidateTag`) into `.next/server`, next to the app's
compiled code. Under Landfall that code is read-only, so the writes fail
("Failed to update prerender cache") and regenerated pages only live in
memory: they are served, but lost on every restart and deploy, and Next.js
regenerates them again.

Landfall doesn't make the code writable to fix this: a compromised app could
then change its own server code. Instead, give Next.js a cache handler that
stores pages in the directory the app may write to:

1. Copy [templates/cache-handler.js.example](templates/cache-handler.js.example)
   to your app's root as `cache-handler.js`.
2. Point Next.js at it in `next.config.js`:

   ```js
   module.exports = {
     cacheHandler: require.resolve('./cache-handler.js'),
     cacheMaxMemorySize: 0, // the handler is the cache
   }
   ```

   In `next.config.mjs` or `.ts`, use
   `path.join(import.meta.dirname, 'cache-handler.js')` instead of
   `require.resolve`.
3. Deploy.

The handler keeps pages, route handler responses and `fetch()` data in
`.next/standalone/.next/cache/landfall-isr` (the unit sets
`LANDFALL_ISR_CACHE_DIR`), honours `revalidateTag`/`revalidatePath` across
restarts, and keeps at most 10,000 entries (`LANDFALL_ISR_MAX_ENTRIES`).
A failed cache write is logged once and never fails a request. It needs
Next.js 14.1 or newer, and suits Landfall's one app process per environment;
if you run several instances, use a shared store such as Next.js's
[Redis cache handler example](https://github.com/vercel/next.js/tree/canary/examples/cache-handler-redis)
so they see each other's revalidations. `'use cache'` is separate and is
configured with `cacheHandlers` (plural).

`landfall check` warns (`isr cache`) when the service's log from the last
7 days shows failed ISR cache writes. Apps that don't use ISR need nothing.

---

## Troubleshooting

| Problem | Fix |
|---------|-----|
| SSH fails | Check `ssh_key_path` in `~/.config/landfall/config.toml`; test `ssh deploy@host` |
| Git clone fails on VPS | Add bootstrap deploy key to GitHub → Deploy keys |
| Build fails | SSH in: `cd /var/www/… && npm ci --include=dev && npm run build` |
| Health check fails | Confirm `/api/health` returns `"ok": true`; `landfall logs --env prod` |
| systemd restart fails | Passwordless sudo for `deploy`; `sudo systemctl status …` |
| Cloudflare `502` with HTML body | Prefer app JSON errors on `4xx`; origin `502` may be replaced by CF |

---

## Contributing

This is a community-friendly FOSS project. Bug reports, docs fixes, and features are welcome.

1. Fork and branch from `main`
2. `make check` (fmt + vet + race tests — same as CI)
3. Open a PR with a short “why”

Details: [CONTRIBUTING.md](CONTRIBUTING.md) · Issues: please redact IPs, hostnames, and secrets.

AI-assisted PRs are fine — please still run tests and review the diff yourself.

---

## Security & license

- Report vulnerabilities privately — see [SECURITY.md](SECURITY.md)
- **MIT** — see [LICENSE](LICENSE)
