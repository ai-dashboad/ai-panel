# Database: support matrix, migrations, SQLite → PostgreSQL

AI Panel stores everything (users, keys, balances, holds, request logs, orders) in one relational database.
This page states what is supported, how the schema is versioned, and how to move a single-node SQLite
install to PostgreSQL. Nothing here changes the default: **no configuration = SQLite, one node, exactly as before.**

## Support matrix

| Database | Status | Use it for | Evidence |
|---|---|---|---|
| **SQLite** (default) | Supported, single node | One gateway process on one disk/volume | Whole test suite; production default |
| **PostgreSQL** (tested on 17) | **Supported for multi-node** | Several gateway nodes sharing one database | Every test in `internal/data`, billing, admin, payment runs against a real PostgreSQL 17 as well as SQLite; migrator, concurrent start-up, hold/settle concurrency and the SQLite→PG copy are tested there |
| **MySQL 8** | **Untested, best effort** | Existing installs that already use it | Compiles and the migrator has MySQL branches (`GET_LOCK`), but **no test in this repository has ever run against MySQL**. Do not choose it for new installs; do not assume the concurrency guarantees below hold |

Honest limits:

- SQLite is **not** safe to share between two *processes* (two containers on one volume). Multi-node needs PostgreSQL.
- "Supported on PostgreSQL" means: tested on 17 in the CI-style harness described below, not load-tested at high scale.
  The money path is serialised per account with row locks (see *Concurrency model*), so a single very hot account is a
  throughput bottleneck by design.
- Only PostgreSQL 17 has been exercised. 14–16 should work (nothing 17-specific is used) but are unverified.

## Configuration

| Variable | Default | Meaning |
|---|---|---|
| `DATABASE_DRIVER` | `sqlite` in the image; inferred as `postgres` from a `postgres://` DSN | `sqlite`, `postgres` (`postgresql`, `pg`, `pgx`), `mysql` |
| `DATABASE_DSN` | `file:ai_panel.db?cache=shared&_fk=1` (image: `file:/data/ai_panel.db?...`) | SQLite `file:` DSN, PostgreSQL `postgres://user:pass@host:5432/db?sslmode=disable` **or** `host=… port=… user=… password=… dbname=… sslmode=…`, MySQL DSN |
| `AI_PANEL_DB_MAX_OPEN` | SQLite/MySQL `50`, PostgreSQL `25` | Max open connections **per gateway process** |
| `AI_PANEL_DB_MAX_IDLE` | `10` | Idle connections kept |
| `AI_PANEL_DB_CONN_MAX_LIFETIME` | `1h` | Go duration (`30m`) or bare seconds; `0` = unlimited |
| `AI_PANEL_AUTO_MIGRATE` | on | `0` / `false` / `off`: do **not** change the schema at start-up (see below) |
| `AI_PANEL_MIGRATE_LOCK_TIMEOUT` | `5m` | How long a node waits for another node that is migrating or seeding |

Sizing PostgreSQL: total connections ≈ `nodes × AI_PANEL_DB_MAX_OPEN` and must stay below the server's `max_connections`
(default 100). With 3 nodes the default 25 each is 75. Behind PgBouncer use **session** pooling: the migrator and
seed take session-level advisory locks, which transaction pooling does not support. Ordinary traffic would be fine,
so point the one-off `migrate up` at the database directly if you must use transaction pooling for the app.

An unknown `DATABASE_DRIVER` or an unparsable pool value stops start-up with a clear message instead of silently
falling back.

## Schema versioning (migrator)

The schema is versioned in table `t_schema_migration` (`version`, `name`, `applied_at`, `applied_by`).

- **v1 = baseline.** It creates all application tables (`AutoMigrate` over `data.AllModels()`), which is exactly what
  older releases did on every boot.
- Each migration runs in **one transaction together with its version row** (PostgreSQL and SQLite have transactional
  DDL), so a failed migration leaves nothing half applied and is simply retried on the next start.
- A cross-node **lock** serialises migrators: `pg_try_advisory_lock` on PostgreSQL, `GET_LOCK` on MySQL, an in-process
  mutex on SQLite. Nodes that lose the race wait, re-read the state inside the lock and find nothing left to do.
  Up-to-date databases take a lock-free fast path.
- **Seeding is idempotent and runs under its own lock** (`seed`), so three nodes booting at once on an empty database
  create the admin, model catalog and default data exactly once.
- If a migration fails, the process **logs `db_schema_failed` and exits non-zero**. It never starts serving with a
  broken schema.
- After migrating, start-up verifies every model's table and columns exist (`VerifySchema`) and fails on drift.
- A database that is *newer* than the binary (you rolled the binary back) only logs a WARN; see *Rollback*.

### Adopting an existing (pre-migrator) database

Nothing to do. On first start the migrator sees tables but no `t_schema_migration`, runs the idempotent baseline
(adds only what is missing — the same thing every previous boot did) and records v1. **No row is read, rewritten or
deleted.** Back up first anyway (below).

### Commands

```bash
# Same binary as the server. In the container run as the app user so SQLite files keep their owner:
docker compose exec -u app gateway /app/gateway migrate status    # read-only; exit 3 if migrations are pending
docker compose exec -u app gateway /app/gateway migrate up

# From source (needs DATABASE_DRIVER / DATABASE_DSN in the environment):
cd backend && go run ./cmd/migrate status
cd backend && go run ./cmd/migrate up
```

`status` prints the driver, current/latest version, pending migrations and whether the legacy (pre-migrator) schema was
detected.

**Controlled rollouts.** Set `AI_PANEL_AUTO_MIGRATE=0` on the application nodes and run `migrate up` as an explicit step
before rolling the new image. With auto-migrate off, a node that finds pending migrations refuses to start
(`database schema is out of date … run `migrate up` …`) rather than running on an old schema.

### Writing the next migration (developers)

Edit `backend/internal/data/migrations.go`: **append** `{Version: N+1, Name: "…", Up: func(tx *gorm.DB) error {…}}` to
`builtinMigrations()`. Rules: never edit or reorder a released migration; make it idempotent; keep all DDL/DML inside
`tx`; do not call `AutoMigrate` for new changes (v1 already does and must keep matching old databases). Adding a field
to a model also needs a migration that adds the column. The unit tests fail if the list is not strictly increasing.

## Moving SQLite → PostgreSQL

Plan a short maintenance window: writes made to SQLite after the copy starts are not carried over.

1. **Back up** the SQLite volume (`ai-panel backup` stops the gateway briefly; or copy `ai_panel.db*` while stopped).
2. Start an empty PostgreSQL and create the database. With the bundled compose profile:
   ```bash
   # .env: POSTGRES_PASSWORD=…  (do not change DATABASE_* yet)
   docker compose -f docker-compose.prod.yml --profile cluster up -d postgres redis
   ```
3. **Stop the gateway** so SQLite is quiescent.
4. Dry run (counts only, writes nothing):
   ```bash
   DATABASE_DRIVER=postgres gateway migrate sqlite-to-postgres \
     --from /data/ai_panel.db \
     --to 'postgres://aipanel:PASSWORD@postgres:5432/ai_panel?sslmode=disable' --dry-run
   ```
5. Real copy (the SQLite file is opened read-only):
   ```bash
   gateway migrate sqlite-to-postgres --from /data/ai_panel.db --to 'postgres://…'
   ```
   What it does: migrates the PostgreSQL schema first, then copies every table in batches (`--batch`, default 500)
   **inside a single PostgreSQL transaction** (any failure leaves the destination empty), **keeps primary keys**, resets
   every `id` sequence afterwards, and verifies each table by **row count and a content hash**. Encrypted columns
   (API keys, payment secrets) are copied **byte for byte as ciphertext** — never decrypted — so
   `AI_PANEL_SECRET_KEY` / `JWT_SECRET` must stay the same on the new deployment. It refuses to write into non-empty
   tables unless you pass `--replace`.
6. Point the gateway at PostgreSQL and start it:
   ```
   DATABASE_DRIVER=postgres
   DATABASE_DSN=postgres://aipanel:PASSWORD@postgres:5432/ai_panel?sslmode=disable
   ```
   Check `/healthz`, log in, and compare balances/user count with the copy report.
7. Keep the SQLite backup until you are satisfied. Keep the old gateway volume; do not run both databases in parallel.

Multi-node additionally needs `AI_PANEL_REDIS_URL` (shared rate limits and key-pool state, see
[CLUSTER_STATE.md](CLUSTER_STATE.md)); the database alone does not make rate limiting cluster-wide.

### Rollback

- **Before the switch:** nothing changed; keep running on SQLite.
- **After the switch:** the data written to PostgreSQL is not copied back. Rolling back to SQLite means restoring the
  backup from step 1 and losing everything since. Take a `pg_dump` before any later upgrade as well.
- There are **no automated down-migrations**. Rolling the binary back after a release that added a migration only logs a
  WARN (the newer schema is left as is); restore the pre-upgrade backup if the older binary cannot work with it.

## Concurrency model (why PostgreSQL results are trustworthy)

- Balance changes lock the account row (`SELECT … FOR UPDATE`), then touch the shared pool with atomic
  `col = col + ?` updates. The order is always **account → pool**, everywhere (hold, settle, charge, allocate,
  top-up, payment credit). Read-modify-write on the pool lost updates under PostgreSQL's READ COMMITTED; that was a real bug and is fixed.
- Money transactions run through `data.RetryTx`, which retries the whole transaction on serialization failure
  (`40001`), deadlock (`40P01`), `SQLITE_BUSY` / `SQLITE_LOCKED`, with jittered back-off, up to 8 attempts.
- On SQLite writes are additionally serialised by an in-process mutex (shared-cache "table is locked" is not covered
  by `busy_timeout`).

## Portability notes

Differences found and handled when adding PostgreSQL; useful when writing new queries:

- Compare booleans with bound `true/false`, not `= 1`.
- Use `data.WhereContains` for keyword search (`LOWER(col) LIKE … ESCAPE '!'`, wildcards escaped): PostgreSQL `LIKE` is case-sensitive.
- PostgreSQL rejects NUL bytes and invalid UTF-8 and enforces `varchar(n)`; SQLite does neither. Clip user-controlled
  text with `data.ClipString` before storing it into a sized column.
- Inserting explicit ids does not advance PostgreSQL sequences; call `data.ResetSequences` afterwards (seed and the copy tool do).
- Give every list query an `ORDER BY`: PostgreSQL returns rows in physical order, which changes after updates
  (several endpoints returned a different order and are fixed).
- GORM creates `float64` columns as `numeric` on PostgreSQL; compare money with a tolerance.
- JSON timestamps from PostgreSQL carry the server's zone offset (same instant); SQLite writes and compares times as
  text, which is only exact when everything is UTC — keep the host/container in UTC (the Alpine-based image is UTC unless you set `TZ`).

## Testing against a real PostgreSQL

`internal/testpg` starts a throw-away PostgreSQL in a temp directory (`initdb`, unix socket only, no port, `fsync=off`),
creates a database per test and removes everything afterwards. It looks for `initdb`/`postgres` on `PATH`, in
Homebrew and in `/usr/lib/postgresql/*/bin`. If none are found the PostgreSQL variants are **skipped**, not failed.

| Variable | Meaning |
|---|---|
| `AI_PANEL_TEST_PG_BIN` | Directory with `initdb` and `postgres` |
| `AI_PANEL_TEST_PG_DSN` | Use this server instead of starting one (a database is created per test; use a disposable server) |
| `AI_PANEL_TEST_PG=0` | Skip PostgreSQL tests |

```bash
make -C backend test
cd backend && go test -race ./app/billing/... ./internal/data/...
```

Covered: migrator (fresh, legacy adoption, idempotent, failure rollback, newer-than-binary), three concurrent instances
migrating and seeding exactly once, hold/settle/release/charge concurrency (never exceeds balance, money conserved, no
deadlock), allocate/top-up/charge races, payment settlement, keypool persisted counters, every `GET` route returning
identical status and data on SQLite and PostgreSQL, and the SQLite→PostgreSQL copy round trip (including ciphertext
and zero values).

Not covered: MySQL; load/soak; PostgreSQL < 17; failover/replication; network partitions; POST/PUT endpoints in bulk
(only those with dedicated tests); the data plane's upstream proxying (not database-bound).
