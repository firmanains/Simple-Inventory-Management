# Yubiteck — Mini Inventory Management System

Document-based inventory management (Inventory In/Out) with
`draft → posted → cancelled` lifecycle, multi-warehouse stock scoped
per `(item, warehouse)`, FIFO batch costing, and realtime stock updates
over WebSocket. See `PRD.md` for the full product/technical spec this
was built from.

## Running it

```bash
docker compose up --build
```

That's it — one command brings up Postgres, applies migrations, seeds
demo data (2 warehouses, 5 items, 5 posted Inventory In documents with
multiple dated batches per item so FIFO is visible immediately), and
starts the backend (`:8080`) and frontend (`:3000`).

- Frontend: http://localhost:3000
- Backend API: http://localhost:8080 (health check: `GET /healthz`)
- WebSocket: `ws://localhost:8080/api/stock/realtime`

Seeding only runs once — on a second `docker compose up`, it detects
existing data and skips. To start over: `docker compose down -v`.

### Testing

```bash
make test    # go test ./... (needs a reachable Postgres — see below)
make lint    # golangci-lint run
```

The Go test suite includes integration tests that hit a real Postgres.
They're gated by `TEST_DATABASE_DSN` — if it's unset, integration tests
skip themselves (unit tests still run). Example, against a throwaway
container:

```bash
docker run -d --name yubiteck-test-db -e POSTGRES_USER=postgres \
  -e POSTGRES_PASSWORD=postgres -e POSTGRES_DB=yubiteck -p 15432:5432 postgres:16-alpine

migrate -path backend/migrations \
  -database "postgres://postgres:postgres@localhost:15432/yubiteck?sslmode=disable" up

TEST_DATABASE_DSN="postgres://postgres:postgres@localhost:15432/yubiteck?sslmode=disable" \
  go test ./backend/...

docker rm -f yubiteck-test-db
```

Frontend:

```bash
cd frontend
npm install
npm run typecheck   # vue-tsc --noEmit
npm run build        # nuxt build
npm run test:e2e     # Playwright — needs the full stack up first (see below)
```

E2E (Playwright) runs against a real running stack, not a mocked one:

```bash
docker compose up --build -d
cd frontend && npm run test:e2e
```

Covers (mapped to the acceptance criteria in `PRD.md` §9):
- Create Inventory In → list → detail → post → status badge updates.
- Post an Out across two FIFO batches → allocation table shows the
  correct oldest-batch-first split.
- Two separate browser contexts: posting in one updates `/stock` in the
  other with no reload, with the changed row flash-highlighted.
- Stopping the backend flips the connection indicator to
  "Reconnecting"; restarting it auto-reconnects.

## Environment variables

| Variable | Where | Default | Purpose |
|---|---|---|---|
| `PORT` | backend | `8080` | HTTP listen port |
| `DATABASE_DSN` | backend | `postgres://postgres:postgres@localhost:5432/yubiteck?sslmode=disable` | Postgres connection string |
| `CORS_ORIGIN` | backend | `http://localhost:3000` | Allowed browser origin |
| `SEED` | backend | `true` | Run demo seed on boot if `items` table is empty |
| `NUXT_PUBLIC_API_BASE` | frontend | `http://localhost:8080` | Browser-facing API base URL |
| `NUXT_PUBLIC_WS_URL` | frontend | `ws://localhost:8080` | Browser-facing WebSocket base URL |
| `NUXT_API_BASE_SERVER` | frontend | `http://localhost:8080` | Server-side (SSR/Nitro) API base — set to `http://backend:8080` in `docker-compose.yml` since SSR runs inside the frontend container, where `localhost` would mean itself, not the backend container |

## Technical assumptions

`SPEC.md` (the original brief) doesn't specify implementation details for
several decisions. These were locked early and applied consistently
throughout — copied verbatim from `PRD.md` §3:

| # | Keputusan | Pilihan / Alasan |
|---|---|---|
| 1 | Cancel Inventory In yang batch-nya sudah terkonsumsi | **Tolak, 422 `BATCH_ALREADY_CONSUMED`.** Cek semua batch yang lahir dari dokumen itu — jika ada satu saja `remaining_qty < initial_qty`, tolak seluruh request. Perilaku ERP standar; mencegah stok negatif / merusak alokasi Out yang sudah posted. |
| 2 | Cancel Inventory Out | **Release semua alokasi ke batch asalnya** (`stock_batch_id` di allocation), bukan ke batch termuda/tertua. Batch yang dokumen In-nya sudah cancel tetap ada di DB tapi tidak ikut query FIFO. Allocation ditandai `released_at`, tidak dihapus. |
| 3 | Scope FIFO | **Tidak lintas warehouse.** Dokumen Out punya `warehouse_id` di header; semua line hanya boleh ambil batch dari warehouse itu. FIFO scope = `(item_id, warehouse_id)`. |
| 4 | Double-post / double-cancel | Post dokumen yang sudah posted → 422 `INVALID_STATUS_TRANSITION`. Cancel dokumen draft → 422. Cancel dokumen yang sudah cancelled → 422. Dicegah atomik: lock baris dokumen `FOR UPDATE` di dalam transaction, baru cek status — jangan cek status di luar transaction. |
| 5 | Edit/Delete | Hanya untuk status `draft` (SPEC.md TC-04). `PUT`/`DELETE` pada `posted`/`cancelled` → 422 `INVALID_STATUS_TRANSITION`. |
| 6 | Duplicate `reference_number` | 409 `DUPLICATE_REFERENCE`. **Wajib dideteksi via unique constraint violation** (SQLSTATE 23505, cek `*pq.Error` dari `github.com/lib/pq`), **bukan** check-then-insert (race TOCTOU). Constraint-nya adalah **partial unique index** `WHERE deleted_at IS NULL` (per tabel `inventory_ins`/`inventory_outs` masing-masing) — soft delete adalah detail penyimpanan/audit, bukan janji bahwa `reference_number` dokumen yang sudah di-soft-delete tetap dipesan selamanya; setelah draft dihapus, nomornya boleh dipakai ulang. Deteksi 23505 tetap sama persis meski constraint-nya partial — jangan beralih ke check-then-insert. |
| 7 | Realtime transport | **WebSocket** di `/api/stock/realtime` (dipilih atas SSE). Broadcast **global**, event dikirim **setelah DB commit sukses**, tidak pernah di dalam transaction. |
| 8 | Auth | Tidak ada — SPEC.md eksplisit. |
| 9 | `unit_cost` | Disimpan per batch (`numeric(12,2)`) untuk audit/COGS-ready. Tidak ada endpoint COGS report — di luar scope; contoh query COGS ada di bawah. |
| 10 | DB driver | **`lib/pq`** (sudah terpasang di go.mod, dipakai `item_repo.go` sebelumnya). `pgx` (jackc) lebih modern untuk proyek baru, tapi driver swap tidak dilakukan karena di luar scope test — dicatat sebagai known limitation di bawah. |

## Architecture

```mermaid
graph LR
  Browser["Browser"]
  Nuxt["Nuxt 3 Frontend :3000<br/>(Nitro SSR + dev server)"]
  Fiber["Fiber Backend :8080<br/>(Clean Architecture: delivery -&gt; usecase -&gt; domain)"]
  Hub["WS Broadcast Hub<br/>(in-process)"]
  PG[("Postgres :5432")]

  Browser -- "page requests" --> Nuxt
  Browser -- "REST API calls (localhost:8080)" --> Fiber
  Browser -- "WebSocket /api/stock/realtime" --> Fiber
  Nuxt -- "SSR fetch (backend:8080, Docker network)" --> Fiber
  Fiber -- "SQL (lib/pq)" --> PG
  Fiber -- "on commit" --> Hub
  Hub -- "stock.updated" --> Browser
```

The browser talks to the backend directly (not proxied through Nuxt) for
both REST and WebSocket — this is why the dual base URL matters: the
browser needs `localhost:8080` (its own host's published port) while
Nuxt's server-side rendering, running inside the frontend container,
needs the Docker service name `backend:8080`.

### Sequence: POST /api/inventory-outs/:id/post

```mermaid
sequenceDiagram
  participant C as Browser
  participant F as Fiber Handler
  participant DB as Postgres
  participant H as WS Hub

  C->>F: POST /api/inventory-outs/:id/post
  F->>DB: BEGIN
  F->>DB: SELECT inventory_outs WHERE id=$1 FOR UPDATE
  DB-->>F: status must be draft, else ROLLBACK + 422

  loop each line
    F->>DB: UPSERT stock_balances (item,warehouse), then SELECT ... FOR UPDATE
    F->>DB: SELECT stock_batches WHERE remaining_qty>0 AND is_active<br/>ORDER BY received_at ASC, id ASC FOR UPDATE
    loop each batch until line quantity satisfied
      F->>DB: UPDATE stock_batches SET remaining_qty = remaining_qty - taken
      F->>DB: INSERT stock_allocations (out_line, batch, taken)
      F->>DB: INSERT stock_movements (type=OUT, batch, taken)
    end
    Note over F,DB: total available &lt; requested -&gt; ROLLBACK, 422 INSUFFICIENT_STOCK
  end

  F->>DB: UPDATE stock_balances SET qty = qty - total (per item,warehouse)
  F->>DB: UPDATE inventory_outs SET status='posted', posted_at=now
  F->>DB: COMMIT
  F->>H: Broadcast(stock.updated) — one event per (item,warehouse) pair touched
  H-->>C: WS stock.updated (all connected clients, not just this one)
  F-->>C: 200 OK, posted document body
```

Cancel Out follows the mirror image: release each allocation back to its
originating batch (`stock_batch_id`, never "youngest/oldest available"),
one `REVERSAL_OUT` movement per batch touched, restore the balance.

## Locking & why the balance-row lock is required

Lock order is always the same across every code path, to avoid deadlocks:

```
dokumen → stock_balances → stock_batches
```

`FOR UPDATE` only locks rows that are actually **found**. If the FIFO
batch query returns **zero rows** — no In has ever posted for this
`(item, warehouse)`, or every batch is exhausted — nothing gets locked,
which opens a race window between a concurrent post-In and post-Out on
the same `(item, warehouse)` pair. The `stock_balances` row is always
present by the time it matters (it's upserted right before the lock
attempt), so it acts as a reliable gate — every post/cancel path
serializes through it regardless of whether any batch rows exist yet.
Different `(item, warehouse)` pairs still run fully in parallel; only
operations on the *same* pair queue behind each other.

This is why the balance-row lock can't be dropped as "redundant" with the
batch-row locks: it's the only lock guaranteed to exist even when the
batch query comes back empty.

## Example: COGS query

`unit_cost` is stored per batch specifically so COGS (cost of goods
sold) can be reconstructed later, even though there's no dedicated
report endpoint in this system (out of scope — see PRD.md §2). COGS for
a period is the sum of `OUT` movement quantities times the batch's
`unit_cost` they were drawn from, minus anything reversed by a cancel:

```sql
-- Net COGS per item, accounting for cancelled Out documents
-- (REVERSAL_OUT rows subtract back out what a cancelled Out consumed).
SELECT
  i.sku,
  i.name,
  SUM(
    CASE sm.type
      WHEN 'OUT'          THEN  sm.quantity * sb.unit_cost
      WHEN 'REVERSAL_OUT'  THEN -sm.quantity * sb.unit_cost
      ELSE 0
    END
  ) AS cogs
FROM stock_movements sm
JOIN stock_batches sb ON sb.id = sm.stock_batch_id
JOIN items i ON i.id = sm.item_id
WHERE sm.type IN ('OUT', 'REVERSAL_OUT')
  AND sm.created_at >= '2026-01-01'
  AND sm.created_at <  '2027-01-01'
GROUP BY i.sku, i.name
ORDER BY i.sku;
```

Since `stock_movements` is strictly append-only (enforced by both a DB
trigger and the repository never exposing an `Update`/`Delete` method),
this query is always safe to run against live data — nothing it reads
was ever mutated in place.

## Known limitations

- **No authentication/authorization.** `SPEC.md` explicitly excludes it.
  In production, every mutating endpoint here would need auth.
- **No idempotency key** on mutating requests. A retried `POST` (e.g. a
  client retry after a timed-out response that actually succeeded)
  could create a duplicate document if the caller doesn't first check
  whether their previous attempt landed. `reference_number` uniqueness
  limits the blast radius but doesn't fully solve this.
- **FIFO does not cross warehouses**, by design (Decisions table #3).
  An Out document can only consume batches from the warehouse in its own
  header, even if the same item has surplus stock sitting in another
  warehouse. This mirrors how physical warehouses actually work (you
  can't ship from a warehouse the document doesn't reference) but means
  a caller must post transfers explicitly if they want to move stock
  between warehouses — there's no dedicated transfer document type here.
- **Realtime broadcast is single-process, in-memory** (`internal/delivery/ws`
  hub holds live connections in a Go map). This works correctly for the
  one backend replica this system runs as. If the backend were scaled to
  multiple instances behind a load balancer, a client connected to
  instance A would never see a broadcast triggered by a post handled on
  instance B — that would require a shared pub/sub layer (e.g. Redis
  Pub/Sub, NATS) that every instance publishes to and subscribes from,
  instead of broadcasting directly to its own in-memory client set.
- **`lib/pq` instead of `pgx`.** `pgx` is the more actively maintained,
  faster driver for new Go/Postgres projects, but this repo already had
  `lib/pq` wired into an existing repository before this project's scope
  began, and swapping drivers mid-project was judged out of scope for
  the time available (Decisions table #10).
- **No partial fulfillment on Inventory Out.** If requested quantity
  exceeds what's available, the entire document is rejected
  (`INSUFFICIENT_STOCK`) rather than fulfilling what it can and leaving
  the rest unfulfilled — a deliberate scope decision (`PRD.md` §2), not
  a bug.
