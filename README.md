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
  Fiber["Fiber Backend :8080<br/>(Clean Architecture: delivery to usecase to domain)"]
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
    F->>DB: SELECT stock_batches WHERE remaining_qty is positive AND is_active,<br/>ORDER BY received_at ASC, id ASC FOR UPDATE
    loop each batch until line quantity satisfied
      F->>DB: UPDATE stock_batches SET remaining_qty = remaining_qty - taken
      F->>DB: INSERT stock_allocations (out_line, batch, taken)
      F->>DB: INSERT stock_movements (type=OUT, batch, taken)
    end
    Note over F,DB: if total available is less than requested, ROLLBACK with 422 INSUFFICIENT_STOCK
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

## Application flows — under the hood

Everything below traces real function/file names from this repo, not a
paraphrase — if you want to follow along in the source, the file paths
are exact.

### 0. Booting the stack

`docker compose up --build`, in the order things actually happen:

1. `db` starts; its healthcheck (`pg_isready`) gates everything else.
2. `backend` starts (`cmd/server/main.go`): loads env vars
   (`config.Load()`), opens the Postgres pool (`database.Connect`), runs
   every `.up.sql` migration embedded via `go:embed`
   (`database.Migrate`), then `seed.Run(ctx, conn, cfg.Seed)` — which
   checks `SELECT count(*) FROM items`; if non-zero it logs "seed
   skipped" and returns immediately, otherwise it creates 2 warehouses, 5
   items, and posts 5 Inventory In documents **through the real
   `InventoryInUsecase.Create` + `InventoryInPostUsecase.Post` usecases**
   (not raw `INSERT`s) — so the demo batches are born through the exact
   same code path a real API call would use. A `ws.Hub` with zero
   registered clients is passed in as the seed's `Broadcaster`; broadcast
   is a no-op when nobody's listening, so this is safe.
3. Once migrations+seed succeed, a Fiber app is created, CORS middleware
   attached, `/healthz` registered, then `httpdelivery.RegisterRoutes`
   wires the entire dependency graph — every repository, usecase, and
   handler is constructed here and injected by hand (no DI framework) —
   and returns the WS `Hub` so `main.go` can close it on shutdown.
   `app.Listen` runs in its own goroutine; the main goroutine blocks on
   `signal.NotifyContext` waiting for `SIGINT`/`SIGTERM`. On shutdown:
   `hub.Close()` closes every connected client's send channel first
   (each client's `writePump` sends a WS close frame and exits), *then*
   `app.ShutdownWithContext` drains in-flight HTTP requests.
4. `frontend` waits on `backend`'s healthcheck (`GET /healthz` via
   `wget`, using `127.0.0.1` — see the git history for why `localhost`
   doesn't work in that minimal image), then starts `npm run dev`.

### 1. Opening the app in the browser

`GET http://localhost:3000/` hits Nuxt's Nitro server (running *inside*
the frontend container). Since `pages/index.vue` needs no data, Nitro
server-renders the static HTML immediately and streams it down. The
browser paints that HTML, then downloads the client JS bundle and
**hydrates**: Vue attaches event listeners and reactivity onto the
already-rendered DOM nodes rather than re-rendering from scratch (this
matters later — see the hydration-race gotcha below). No WebSocket opens
yet; that only happens once a page actually mounts
`useStockSocket` (currently just `/stock`).

### 2. Listing documents — `/inventory/in` (and `/inventory/out`, identical shape)

`pages/inventory/in/index.vue`'s `<script setup>` runs two independent
data flows on mount:

- `useAsyncData('warehouses', () => warehouseService.list())` →
  `services/warehouse.service.ts` → `services/http.ts`'s `request()` →
  `resolveBaseURL()` checks `import.meta.server`; in the browser this is
  `false`, so it picks `config.public.apiBase` =
  `http://localhost:8080` → `$fetch('GET', 'http://localhost:8080/api/warehouses')`.
- `useInventoryInList()` composable: `watch(filter, refresh, { immediate: true })`
  fires `refresh()` immediately, which calls
  `inventoryInService.list(filter)` →
  `GET /api/inventory-ins?page=1&per_page=20`.

On the backend, every request first passes through the CORS middleware
registered in `main.go` (checks the `Origin` header against
`CORS_ORIGIN`, answers `OPTIONS` preflights) before reaching the router.
`inventoryInHandler.List` → `parseDocumentFilter` turns query params into
a typed filter → `InventoryInUsecase.List` → the repository builds a
dynamic `WHERE` clause per filter (`status`, `warehouse_id`, `date_from`,
`date_to` — each optional, combinable), runs one `COUNT(*)` and one
paginated `SELECT ... ORDER BY created_at DESC`, and the handler wraps
the result in the `{ data, total, page, per_page, last_page }` shape.
Once both promises resolve, Vue's reactivity re-renders
`DocumentFilterBar`, `DocumentListTable`, and `PaginationControls` — no
manual DOM manipulation anywhere in this codebase, everything is a
reactive `ref`/`computed` binding.

### 3. Creating a document (draft) — `/inventory/in/create`

`DocumentForm.vue` holds `lines` as a local `ref<LineDraft[]>`; "+ Add
line" just pushes another blank row into that array, Vue's `v-for`
handles the rest. On submit, `handleSubmit()` builds a typed
`InventoryInInput` and `emit('submit', payload)` — the component itself
never calls `$fetch`, only the page does (a hard rule in this codebase:
`services/` is the *only* place a URL or `$fetch` is allowed to appear).

`create.vue`'s handler calls `inventoryInService.create(payload)` →
`POST /api/inventory-ins` with the JSON body.

Backend: `inventoryInHandler.Create` → `c.BodyParser` → 
`buildInventoryInFromRequest` validates *before* touching the database
(non-empty `reference_number`, valid `warehouse_id`, `doc_date` parses as
`YYYY-MM-DD`, at least one line, every line's `quantity > 0`) — anything
wrong returns `400 VALIDATION_ERROR` immediately, no usecase call at
all. If valid, `InventoryInUsecase.Create` inserts the header + line rows
in one transaction. If `reference_number` collides with an existing
non-deleted document, Postgres itself rejects the `INSERT` with SQLSTATE
`23505` against the partial unique index
(`WHERE deleted_at IS NULL`) — the repository catches that specific
`*pq.Error`, translates it to `domain.ErrDuplicateReference`, and
`error_mapper.go` turns that into `409 DUPLICATE_REFERENCE`. This is
deliberately **not** a check-then-insert — a check-then-insert has a race
window between the `SELECT` and the `INSERT` that two concurrent requests
with the same reference number could both slip through; letting the
database's own constraint be the single source of truth closes that
race entirely.

A freshly created document has **no stock effect whatsoever** — and this
isn't just "nothing calls the movement code yet," it's structurally
impossible: `InventoryInUsecase` (the type behind Create/Get/List/
Update/Delete) only holds a `domain.InventoryInRepository` and a
`domain.TxManager` in its struct — it has no field for
`StockMovementRepository`, `StockBatchRepository`, or
`StockBalanceRepository` at all. Only `InventoryInPostUsecase` (a
different Go type, injected separately) holds those. A draft literally
cannot touch stock movements because the code that creates it doesn't
have a handle to the repository that would.

On success, the frontend gets back `201` with the full document body
(`status: "draft"`) and `router.push` navigates client-side to
`/inventory/in/{id}` — no page reload, Vue Router swaps the route
component.

### 4. Posting Inventory In — where a batch is actually born

On the detail page, clicking "Post" sets `showPostConfirm = true`;
`ConfirmDialog` is a plain `v-if`-gated overlay, no portal/teleport
trickery. Confirming calls the composable's `post()` →
`POST /api/inventory-ins/{id}/post` with an empty body.

Backend (`InventoryInPostUsecase.Post`, `internal/usecase/inventoryin_post_usecase.go`):

1. `tx.WithTx(ctx, fn)` opens a real `BeginTxx` transaction and stashes
   the `*sqlx.Tx` on `ctx` via `context.WithValue` — every repository
   call made with that `ctx` inside `fn` automatically participates in
   this same transaction (`dbFromCtx` picks it off the context; nothing
   about this is visible to the usecase layer, which never sees a
   `*sqlx.Tx` directly — that's the Clean Architecture boundary
   `depguard` enforces in CI).
2. `inRepo.LockForUpdate(ctx, id)` → `SELECT ... FROM inventory_ins WHERE id=$1 FOR UPDATE`.
   If `status != draft`, return `ErrInvalidStatusTransition` — the
   closure returning a non-nil error makes `WithTx` call `tx.Rollback()`
   before propagating, so nothing below ever executes.
3. For each line: `balanceRepo.EnsureExists` runs
   `INSERT INTO stock_balances (...) VALUES (...) ON CONFLICT DO NOTHING`
   — this guarantees a row exists to lock even the very first time this
   `(item, warehouse)` pair is ever touched — then
   `balanceRepo.LockForUpdate` runs `SELECT ... FOR UPDATE` on it. This
   is the serialization gate described in the Locking section above: any
   other transaction trying to post/cancel against this same pair blocks
   here until this one commits or rolls back.
4. `batchRepo.Create` inserts the actual `stock_batches` row —
   `remaining_qty = initial_qty = line.quantity`,
   `received_at = doc_date`. **This is the literal moment a FIFO unit is
   born** — nothing before this point created one, and a draft document
   never will.
5. `movementRepo.Create` inserts one `stock_movements` row,
   `type = IN`. The repository for this table exposes `Create` and
   nothing else — no `Update`, no `Delete` method exists on the Go type,
   so append-only isn't just a convention, the compiler won't let you
   call a method that was never written. (A DB trigger enforces the same
   thing at the SQL level too, in case anything ever bypasses the Go
   repository.)
6. `balanceRepo.AdjustQty` runs
   `UPDATE stock_balances SET qty = qty + $delta`.
7. After every line: `inRepo.MarkPosted` sets
   `status='posted', posted_at=now()`.
8. The closure returns `nil` → `tx.Commit()` actually commits to
   Postgres. `WithTx` returns.
9. **Only now, outside the transaction**, does the usecase loop over
   every `(item, warehouse)` pair it touched and call
   `broadcaster.Broadcast(ctx, event)` — this is `Hub.Broadcast`
   (`internal/delivery/ws/hub.go`): it resolves the item's SKU and the
   warehouse's code (two more `SELECT`s, since the domain event only
   carries IDs), marshals the exact wire shape from PRD.md §6.6, takes a
   read lock on the hub's client map, and for every currently-registered
   client does a **non-blocking** send:
   `select { case c.send <- msg: default: <drop + log a warning> }` — a
   slow or stuck client's buffered channel (capacity 16) filling up
   never blocks the broadcast to everyone else.
10. Each WS connection has its own `writePump` goroutine (spawned once
    at connection-upgrade time) that's the *only* goroutine allowed to
    write to that socket — WebSocket connections aren't safe for
    concurrent writers. It blocks on reading from `c.send` and writes
    whatever it gets straight to the wire. This is the goroutine that
    actually pushes the `stock.updated` bytes down to a browser tab —
    completely independent of, and not blocking, the HTTP response going
    back to whichever tab made the original `POST /post` call.
11. The handler responds `200` with the posted document body. Whether
    that HTTP response or the WS broadcast to other tabs "arrives first"
    in the browser is a race and doesn't matter — they're headed to
    different places (one HTTP response to the caller, N WS frames to
    everyone currently connected, including the caller's own `/stock`
    tab if they have one open).

Frontend: the composable's `post()` awaits that `200`, sets
`document.value` to it, and Vue's reactivity flips `StatusBadge` from
grey "draft" to green "posted" — no manual re-render code anywhere, the
`:class` binding just reacts to the prop changing.

### 5. Posting Inventory Out — FIFO consumption, step by step

Same transaction skeleton as above, but the core loop
(`InventoryOutPostUsecase.Post`,
`internal/usecase/inventoryout_post_usecase.go`) is the part the whole
system is graded on:

1. Lock the document `FOR UPDATE`, must be `draft`.
2. For each line: `EnsureExists` + `LockForUpdate` on `stock_balances`
   (same gate as above).
3. `batchRepo.LockFIFOBatches(itemID, warehouseID)` — **one query does
   both the fetch and the lock**:
   ```sql
   SELECT * FROM stock_batches
   WHERE item_id = $1 AND warehouse_id = $2
     AND remaining_qty > 0 AND is_active
   ORDER BY received_at ASC, id ASC
   FOR UPDATE
   ```
   This is exactly what the partial index from the migration
   (`(item_id, warehouse_id, received_at, id) WHERE remaining_qty > 0 AND is_active`)
   exists to serve. `ORDER BY received_at ASC, id ASC` is the FIFO
   ordering — oldest batch first, `id` as a deterministic tie-breaker
   for same-timestamp batches. Every row this query returns is now
   locked; no other transaction can touch any of these specific batches
   until this one finishes.
4. Sum `remaining_qty` across the locked batches. If that sum is less
   than the line's requested quantity, return
   `&domain.ErrInsufficientStock{Available: ..., Requested: ...}` — the
   closure returns non-nil, `WithTx` rolls back **everything**, including
   the `stock_balances` row that `EnsureExists` may have just inserted
   for a brand-new pair. Nothing observable changes. The handler maps
   this via `errors.As` (not `errors.Is` — it's a typed error carrying
   data, not a sentinel) to `422 INSUFFICIENT_STOCK` with a message that
   names both numbers: `"insufficient stock: available 20, requested 999999"`.
5. Otherwise, walk the locked batches oldest-first, consuming
   `min(batch.remaining_qty, still_needed)` from each:
   - `UPDATE stock_batches SET remaining_qty = remaining_qty - taken`
   - `INSERT INTO stock_allocations` — one row per batch touched,
     recording exactly which batch and how much
   - `INSERT INTO stock_movements` type=`OUT` — again, one row *per
     batch touched*, not one merged row for the whole line. An Out that
     spans 3 batches produces 3 allocation rows and 3 movement rows.
6. `balanceRepo.AdjustQty(-line.quantity)`.
7. `MarkPosted`, commit, then broadcast — identical mechanism to
   Inventory In above.

**Right after posting**, the frontend detail page needs to show the FIFO
split, but `GET /api/inventory-outs/{id}` is where allocations actually
get attached — `InventoryOutHandler.Get` only calls
`uc.GetLineAllocations(lineIDs)` (which joins
`StockAllocationRepository.ListByInventoryOutLineIDs` against
`StockBatchRepository.GetByIDs` for each batch's `received_at`/
`unit_cost`, then `attachAllocations` in `dto.go` sorts by
`batch_received_at` ascending — **this sort is what proves oldest-batch-
first directly in the JSON**, without the client having to
cross-reference anything) when `status != draft`. The `POST /post`
response itself always carries `allocations: []` on every line (that's
`toInventoryOutResponse`'s unconditional default — enrichment only ever
happens in `Get`). This was a real bug caught by this project's own E2E
test during development: `useInventoryOutDetail`'s `post()` doesn't just
use the `POST` response — it calls the post endpoint, then immediately
issues a second request, a plain `GET`, before returning. Skipping that
second call would leave the allocation table looking empty right after
posting, even though the allocations exist in the database from the
moment the transaction committed.

### 6. Cancelling — reversing without ever rewriting history

**Cancel Inventory In** (`InventoryInCancelUsecase.Cancel`): locks the
document (must be `posted`), locks the `stock_balances` row, then locks
*every batch this specific document gave birth to*
(`LockBySourceInLineIDs`). If **any** of those batches has
`remaining_qty < initial_qty` — meaning some Out has already consumed
from it — the whole cancel is rejected with `422 BATCH_ALREADY_CONSUMED`
and nothing changes; this is checked *inside* the transaction, after the
lock, so a concurrent Out can't sneak in and consume from a batch that's
simultaneously being cancelled. If every batch is untouched, each one is
marked `is_active = false` (never deleted — it stays in the table for
audit, just excluded from future FIFO queries by the `is_active` filter
in `LockFIFOBatches`), one `REVERSAL_IN` movement is inserted per batch,
and the balance is decremented by each batch's `initial_qty`.

**Cancel Inventory Out** (`InventoryOutCancelUsecase.Cancel`): locks the
document (must be `posted`), locks the relevant `stock_balances` rows,
then fetches every *unreleased* allocation this document made
(`ListUnreleasedByInventoryOutLineIDs`) and locks the **specific origin
batches those allocations point to** (`LockByIDs` — not a fresh FIFO
query). This is the concrete mechanics behind "release to origin batch,
never youngest/oldest available" (Decisions table #2): for each
allocation, its exact `stock_batch_id` gets its quantity added back
(`remaining_qty += allocation.quantity`), the allocation itself is
marked `released_at = now()` (never deleted — same audit-trail
philosophy as everything else), one `REVERSAL_OUT` movement is inserted
per batch touched, and the balance is incremented back. Both cancel
flows broadcast afterward through the exact same `Hub.Broadcast`
mechanism as posting.

### 7. The `/stock` dashboard and the realtime pipeline end to end

Navigating to `/stock` mounts `useStockDashboard()`
(`composables/useStockDashboard.ts`), which does two independent things
on mount:

**REST side:** `watch(warehouseFilter, refresh, { immediate: true })`
fires once immediately. There's no single "all balances" endpoint in
this API, so `refresh()` fetches the warehouse list once (cached after
first call), then calls `GET /api/warehouses/{id}/stock` for every
target warehouse in parallel (`Promise.all`) and flattens the results
into one `rows: StockRow[]` array of `{ item, warehouse, qty }`.

**WebSocket side:** `useStockSocket({ onMessage, onReconnected })` runs
inside `onMounted` (browser-only — this never executes during SSR) and
opens `new WebSocket(wsURL())`, where `wsURL()` reads
`config.public.wsUrl` → `ws://localhost:8080/api/stock/realtime`.

On the backend, `ws.RegisterRoute`'s middleware checks
`websocket.IsWebSocketUpgrade(c)`; if the request doesn't carry an
`Upgrade` header it falls through as a normal (rejected) HTTP request,
otherwise it's handed to Fiber's websocket handler, which upgrades the
TCP connection. `newClient` wraps the raw `*websocket.Conn` with a
buffered `send chan []byte` (capacity 16), `hub.register(client)` adds
it to the hub's mutex-protected client map, and two goroutines are
spawned: `writePump` (drains `send` to the socket, and also pings every
`pingPeriod` to keep the connection alive through proxies/NATs that kill
idle TCP connections) and `readPump` (blocks on `ReadMessage` purely to
detect the browser closing the tab or a missed pong — the server never
expects the browser to send anything on this connection; it's one-way by
design).

When the WS `open` event fires client-side, `status.value = 'connected'`
(the indicator turns green). If `reconnectAttempts > 0` at that point —
meaning this was a reconnect, not the first connect — `onReconnected()`
fires, which is wired to the dashboard's `refresh()`: **it re-fetches
everything over REST before trusting any further WS message**, because
anything broadcast while disconnected is gone forever — there's no
server-side replay buffer, `Hub.Broadcast` only ever reaches whoever is
in its live client map *at that exact moment*.

When some other tab (or the same tab, in another window) posts or
cancels a document, the sequence from steps 4–6 above ends with
`Hub.Broadcast` pushing a `stock.updated` frame to this tab's socket.
The `message` listener fires, `JSON.parse`s it, and
`useStockDashboard.handleMessage(event)` runs:

- Computes `key = "${item_id}:${warehouse_id}"` — **both IDs together**,
  deliberately, so an event for warehouse A never lights up a row for
  the same item sitting in warehouse B.
- Finds the matching row in the local `rows` array and mutates
  `row.qty = event.qty` directly — Vue's reactivity system detects the
  property write on that one object and re-renders just that cell, not
  the whole table.
- Calls `flash(key)`, which sets `highlighted[key] = true` on a
  `reactive({})` object (Vue 3's Proxy-based `reactive` tracks property
  *addition*, not just mutation of existing keys — this is why a plain
  object works here instead of needing a `Set` wrapped in extra
  reactivity boilerplate). The row's `:class` binding picks up
  `bg-yellow-100`; a `setTimeout` deletes that key 1500ms later (tracked
  the same way), and the `transition-colors duration-1000` Tailwind class
  makes it fade back out smoothly instead of snapping off.
- If no row matches (a brand-new `(item, warehouse)` pair with no prior
  balance), it calls `refresh()` instead of trying to synthesize a new
  row from the event payload alone.

If the connection drops — a real network blip, or (as exercised by this
project's own E2E reconnect test) the backend process itself shutting
down, which calls `hub.Close()`, closing every client's `send` channel
and making each `writePump` send a close frame — the frontend's `close`
listener sets `status = 'reconnecting'` (indicator turns amber) and
schedules a reconnect with exponential backoff (`1s, 2s, 4s, ...` capped
at `30s`). When the timer fires, `connect()` opens a **brand-new**
`WebSocket` object (a closed one can't be reused) and the entire
handshake above repeats from scratch.

### 8. What happens on any error, end to end

Every domain-layer error is a Go sentinel (`domain.ErrNotFound`,
`ErrDuplicateReference`, `ErrInvalidStatusTransition`,
`ErrBatchAlreadyConsumed`) or a typed struct that carries data
(`*domain.ErrInsufficientStock{Available, Requested}`).
`error_mapper.go`'s single `mapError` function is the *only* place in
the whole backend that turns one of these into an HTTP status + machine
code, via `errors.Is`/`errors.As` — never by string-matching
`err.Error()`, so error messages can be worded however's clearest for a
human without silently breaking error classification.

On the frontend, `services/http.ts`'s `request()` wraps every `$fetch`
call. Nuxt's `$fetch` throws a `FetchError` on any non-2xx response,
whose `.data` is the parsed JSON body; if `.data.error` is present, it's
re-thrown as a typed `ApiRequestError(status, { code, message })`
instead of the generic fetch error, so any composable can branch on
`err.code` if it ever needs finer-grained handling than "show the
message." Right now every composable just does
`err instanceof Error ? err.message : '...'` and renders it in a red
`<p>` — simple, but the typed `code` is there and plumbed through end to
end for when a page needs to react differently to, say,
`INSUFFICIENT_STOCK` versus `DUPLICATE_REFERENCE`.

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
