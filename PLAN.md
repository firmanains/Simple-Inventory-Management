# PLAN.md — Execution Plan

Plan ini bersifat **mengikat** untuk fase eksekusi. Eksekutor (Claude
Code) TIDAK membuat plan baru — ikuti fase di bawah secara berurutan.
CLAUDE.md mengatur *cara kerja* (review gate, konvensi commit),
`PRD.md` mengatur *apa yang dibangun* (requirement, edge case,
acceptance criteria), file ini mengatur *urutan dan pemecahan kerja*.
Jika plan ini bertentangan dengan `PRD.md`, `PRD.md` menang —
flag dulu sebelum lanjut (CLAUDE.md §2).

Setiap fase diakhiri **review gate** (CLAUDE.md §6): test hijau →
tunjukkan daftar commit + diff di terminal → tunggu konfirmasi → commit.

---

## Arsitektur — Clean Architecture (WAJIB, tidak berubah dari PLAN lama)

Struktur repo mengikuti Clean Architecture. Ini **bukan sekadar nama
folder** — yang mengikat adalah **Dependency Rule**:

> Dependensi hanya boleh mengarah ke DALAM.
> `delivery` → `usecase` → `domain`. Tidak pernah sebaliknya.

Konkretnya untuk backend Go:

| Layer | Isi | Boleh import |
|---|---|---|
| **domain** (paling dalam) | Entity (`Warehouse`, `Item`, `InventoryIn`, `InventoryOut`, `StockBatch`, `StockAllocation`, `StockMovement`), domain error (`ErrInsufficientStock`, `ErrInvalidStatusTransition`, `ErrBatchAlreadyConsumed`, dst), **interface** repository & broadcaster | Hanya stdlib. **Dilarang** import sqlx, fiber, gorilla, atau package internal lain |
| **usecase** | Business logic: create/post/cancel document, algoritma FIFO, orkestrasi transaction, validasi rule | `domain` + stdlib. **Dilarang** import fiber/sqlx/gorilla |
| **repository** (adapter out) | Implementasi interface `domain` pakai sqlx/Postgres, SQL, `FOR UPDATE`, deteksi SQLSTATE 23505 | `domain`, sqlx |
| **delivery** (adapter in) | HTTP handler Fiber, WS hub gorilla, middleware, DTO request/response, `error_mapper.go` | `domain`, `usecase` |
| **cmd + infrastructure** | main.go (wiring/DI manual), config, db connect, migrate runner | Semua |

Aturan turunan yang harus dipatuhi (tidak berubah):
- **Interface didefinisikan di konsumer (`domain`), bukan di
  implementor.** `domain.InventoryInRepository` didefinisikan di
  `domain/`, diimplementasi oleh `repository/postgres`. Ini yang membuat
  usecase bisa di-unit-test dengan fake repo tanpa Postgres.
- **Entity domain tidak boleh punya tag `db:` atau `json:`.** Mapping DB
  lewat struct terpisah di layer repository; mapping HTTP lewat DTO di
  layer delivery.
- **Usecase tidak tahu HTTP.** Usecase mengembalikan domain error;
  delivery yang menerjemahkan ke status code via `error_mapper.go`
  (`ErrInsufficientStock` → 422 + code `INSUFFICIENT_STOCK`, dst — lihat
  `PRD.md` Section 5).
- **Broadcaster adalah interface di `domain`** (`Broadcast(ctx, event)`),
  diimplementasi oleh WS hub di delivery. Usecase memanggil interface,
  bukan hub konkret.
- **Transaction boundary**: usecase yang menentukan batas transaksi.
  Pakai pola `TxManager`/`WithTx(ctx, fn)` di `domain`, implementasinya
  di repository — jangan bocorkan `*sqlx.Tx` ke usecase. Ini KRUSIAL di
  plan baru karena hampir semua usecase (post In, post Out, cancel In,
  cancel Out) adalah multi-step lock+write dalam satu transaction (lihat
  `PRD.md` Section 6).
- **Wiring manual di `main.go`.** Jangan pakai DI framework — CLAUDE.md
  §3 melarang abstraksi spekulatif.

## Struktur Repo (target, domain baru)

```
.
├── CLAUDE.md
├── PRD.md
├── PLAN.md
├── SPEC.md
├── README.md
├── Makefile
├── docker-compose.yml
├── api.http                              # bonus, lihat Phase 15
├── .github/workflows/ci.yml              # bonus, lihat Phase 15
├── backend/
│   ├── Dockerfile
│   ├── go.mod
│   ├── cmd/server/main.go
│   ├── migrations/                       # golang-migrate .up.sql / .down.sql — DITULIS ULANG TOTAL (Phase 1)
│   └── internal/
│       ├── domain/                       # LAYER 1
│       │   ├── warehouse.go              # entity Warehouse
│       │   ├── item.go                   # entity Item (TANPA current_stock)
│       │   ├── inventory_in.go           # entity InventoryIn + InventoryInLine + status enum
│       │   ├── inventory_out.go          # entity InventoryOut + InventoryOutLine
│       │   ├── stock_batch.go            # entity StockBatch
│       │   ├── stock_allocation.go       # entity StockAllocation
│       │   ├── stock_movement.go         # entity StockMovement + type enum (IN/OUT/REVERSAL_IN/REVERSAL_OUT)
│       │   ├── stock_balance.go          # entity StockBalance
│       │   ├── errors.go                 # ErrNotFound, ErrDuplicateReference, ErrInsufficientStock,
│       │   │                             #   ErrInvalidStatusTransition, ErrBatchAlreadyConsumed
│       │   ├── event.go                  # StockUpdatedEvent (shape realtime)
│       │   └── ports.go                  # interface: WarehouseRepository, ItemRepository,
│       │                                 #   InventoryInRepository, InventoryOutRepository,
│       │                                 #   StockBatchRepository, StockAllocationRepository,
│       │                                 #   StockMovementRepository, StockBalanceRepository,
│       │                                 #   TxManager, Broadcaster
│       ├── usecase/                      # LAYER 2
│       │   ├── warehouse_usecase.go
│       │   ├── item_usecase.go
│       │   ├── inventoryin_usecase.go    # create/get/list/update/delete (draft-only)
│       │   ├── inventoryin_post_usecase.go   # POST → batch lahir (PRD §6.1) — INTI
│       │   ├── inventoryin_cancel_usecase.go # CANCEL → BATCH_ALREADY_CONSUMED check (PRD §6.4)
│       │   ├── inventoryout_usecase.go   # create/get/list/update/delete (draft-only)
│       │   ├── inventoryout_post_usecase.go  # POST → FIFO + allocation (PRD §6.2) — INTI PENILAIAN
│       │   ├── inventoryout_cancel_usecase.go # CANCEL → release ke batch asal (PRD §6.5)
│       │   ├── stock_query_usecase.go    # /stock, /movements per item/warehouse
│       │   └── *_test.go                 # unit test pakai fake repo (tanpa DB)
│       ├── repository/postgres/
│       │   ├── warehouse_repo.go
│       │   ├── item_repo.go
│       │   ├── inventory_in_repo.go      # + deteksi 23505 → ErrDuplicateReference
│       │   ├── inventory_out_repo.go     # + deteksi 23505
│       │   ├── stock_batch_repo.go       # query FIFO scoped (item_id, warehouse_id) + FOR UPDATE
│       │   ├── stock_allocation_repo.go
│       │   ├── stock_movement_repo.go    # INSERT-only, tidak ada Update/Delete method sama sekali
│       │   ├── stock_balance_repo.go     # upsert + SELECT FOR UPDATE (gerbang lock)
│       │   ├── tx_manager.go
│       │   ├── model.go                  # struct dengan tag db:
│       │   └── *_integration_test.go
│       ├── delivery/
│       │   ├── http/
│       │   │   ├── router.go
│       │   │   ├── warehouse_handler.go
│       │   │   ├── item_handler.go
│       │   │   ├── inventory_in_handler.go
│       │   │   ├── inventory_out_handler.go
│       │   │   ├── stock_handler.go
│       │   │   ├── dto.go                # request/response, termasuk shape list PRD §7
│       │   │   ├── error_mapper.go       # SATU tempat pemetaan domain error → HTTP+code
│       │   │   └── middleware/
│       │   └── ws/
│       │       ├── hub.go                # implementasi domain.Broadcaster
│       │       ├── client.go
│       │       ├── heartbeat.go
│       │       └── handler.go            # GET /api/stock/realtime upgrade
│       ├── infrastructure/
│       │   ├── config/config.go
│       │   ├── database/postgres.go
│       │   └── database/migrate.go
│       └── seed/seed.go                  # via usecase post, 2 warehouse, 4-5 item (Phase 12)
├── frontend/
│   ├── Dockerfile
│   ├── nuxt.config.ts
│   ├── types/
│   │   └── inventory.ts                  # Warehouse, Item, InventoryIn/Out, StockAllocation, StockEvent
│   ├── services/
│   │   ├── http.ts
│   │   ├── warehouse.service.ts
│   │   ├── item.service.ts
│   │   ├── inventory-in.service.ts
│   │   ├── inventory-out.service.ts
│   │   └── stock.service.ts
│   ├── composables/
│   │   ├── useInventoryInList.ts / useInventoryInDetail.ts
│   │   ├── useInventoryOutList.ts / useInventoryOutDetail.ts
│   │   ├── useStockDashboard.ts
│   │   └── useStockSocket.ts             # koneksi WS, reconnect+refetch, backoff, connection indicator state
│   ├── components/
│   │   ├── StatusBadge.vue
│   │   ├── ConfirmDialog.vue
│   │   ├── DocumentFilterBar.vue
│   │   ├── PaginationControls.vue
│   │   ├── InventoryInForm.vue / InventoryOutForm.vue   # header + dynamic line items
│   │   ├── FifoAllocationTable.vue       # dipakai di /inventory/out/[id]
│   │   └── ConnectionIndicator.vue
│   ├── pages/
│   │   ├── inventory/in/index.vue, create.vue, [id].vue
│   │   ├── inventory/out/index.vue, create.vue, [id].vue
│   │   └── stock.vue
│   └── tests/e2e/                        # Playwright, bonus Phase 15
└── ...
```

**Aturan frontend (tidak berubah dari PLAN lama):**
- Komponen **tidak boleh** memanggil `$fetch`/`useFetch` langsung —
  semua lewat `services/`.
- `pages/` hanya merangkai composable + komponen; tidak ada `fetch`,
  tidak ada URL literal, tidak ada logic bisnis.
- URL/base path **hanya** ada di `services/http.ts` (dibaca dari
  `runtimeConfig`).

---

## Status Fase Saat Ini

**Phase 0 — SELESAI** (env bootstrap, VM sudah ada Go/Docker/Node).

**Phase 1 — SELESAI SEBAGIAN**: config, db connect, auto-migrate,
`/healthz`, docker-compose sudah ada dan jalan dan dipertahankan
apa adanya — domain-agnostic, tidak menyentuh schema. Migration lama
(`000001_init_schema` — schema `items`/`stock_batches`/
`stock_transactions` single-warehouse) DIBUANG dan ditulis ulang sesuai
`PRD.md` Section 4 — lihat "Phase 1 (rewrite)" di bawah, ini yang
dikerjakan berikutnya.

**Kode item CRUD lama sudah dibuang** (bukan ditunda): file
`backend/internal/domain/{errors,item,ports}.go` dan
`backend/internal/repository/postgres/{item_repo,item_repo_test,model}.go`
adalah WIP uncommitted dari model lama (single-warehouse, `current_stock`
di `items`, hanya method `Create`) — dihapus karena tidak pernah lewat
review gate dan modelnya sudah gugur total (Bagian A). Tidak ada
dependensi lain yang patah: `main.go` dan `seed.go` cuma bergantung ke
`infrastructure/config` dan `infrastructure/database`, tidak
mengimpor `domain`/`repository` sama sekali. `Item` (versi baru, tanpa
`CurrentStock`) dan `ItemRepository` (dengan method create+list) akan
dibangun ulang dari nol lewat siklus normal di Phase 3/4.
`repository/postgres/testdb_test.go` **dipertahankan** — isinya cuma
helper koneksi Postgres untuk test, domain-agnostic, tidak terikat
schema apa pun.

Phase 2 (Makefile + seed stub) — **sudah dikerjakan**, path & isi seed
disesuaikan ke domain baru saat Phase 12.

---

## Phase 1 (rewrite) — Schema Migration Baru

**Goal:** migration `golang-migrate` baru yang merepresentasikan
`PRD.md` Section 4 secara utuh: `warehouses`, `items`,
`inventory_ins`, `inventory_in_lines`, `inventory_outs`,
`inventory_out_lines`, `stock_batches`, `stock_allocations`,
`stock_movements`, `stock_balances`, semua CHECK constraint, partial
index FIFO, dan enum status/type.

```
feat(db): rewrite schema for document-based inventory
```

Mekanis (migration file kosongan tanpa business logic) — boleh commit
langsung diumumkan per CLAUDE.md §6 exception, TAPI karena migration ini
berisi keputusan skema (constraint, index) yang mempengaruhi runtime
behavior, tetap lewat **review gate** seperti biasa (bukan exception).

Verify: `make migrate-new` sudah ada; jalankan migration bersih di DB
kosong → semua tabel + constraint + index terbentuk tanpa error;
`\d+ stock_batches` dsb menunjukkan constraint sesuai spec.

## Phase 2 (rewrite) — Makefile + Seed Stub

Sudah ada dari sebelumnya secara mekanis. Sesuaikan path/isi placeholder
seed ke domain baru (nama fungsi, komentar) tanpa mengisi logic —
logic seed penuh baru di Phase 12.

## Phase 3 — Domain Layer

Entity, domain errors, ports (repository interfaces, `TxManager`,
`Broadcaster`) sesuai daftar file di "Struktur Repo" di atas. Tidak ada
logic — hanya struct dan interface. Karena zero-logic tapi krusial untuk
compile seluruh layer di atasnya, boleh satu commit gabungan:

```
feat(domain): add entities, domain errors, and repository/tx/broadcaster ports
```

Review gate tetap jalan (bukan exception murni — ada keputusan nama
error/interface yang perlu direview), tapi cepat karena tidak ada
business logic untuk ditest.

## Phase 4 — Master Data: Warehouses + Items

CRUD minimal (create + list; get/update jika dibutuhkan sebagai FK
resolver di form frontend) — dibutuhkan sebagai FK oleh dokumen. Kecil,
cepat. Cycle interface → implement → test per method (CLAUDE.md §7),
tapi karena scope kecil, satu review gate untuk kedua entity boleh
digabung jika keduanya identik strukturnya.

```
feat(domain): add WarehouseRepository interface
feat(repository): implement WarehouseRepository
test(repository): add integration test for WarehouseRepository
feat(usecase): implement Warehouse create/list usecase
test(usecase): add unit tests for Warehouse usecase
feat(http): add warehouse handlers
test(http): add handler tests for warehouse endpoints

... (ulangi pola untuk Item)
```

## Phase 5 — Inventory In: CRUD (draft lifecycle) → TC-01..TC-04

Create (draft), Get (header+lines), List (filter+paginate per
`PRD.md` §7), Update (draft-only), Delete (soft, draft-only).

Poin implementasi kritis:
- Create: unique violation `reference_number` → deteksi via
  `*pq.Error` (github.com/lib/pq) SQLSTATE 23505 → `ErrDuplicateReference`
  → 409 `DUPLICATE_REFERENCE`. **Tidak boleh** check-then-insert.
- Update/Delete: cek status di dalam transaction dengan `FOR UPDATE`
  sebelum mengizinkan — bukan cek lalu commit terpisah (race
  double-edit).
- List: shape `data/total/page/per_page/last_page`, filter
  `status/warehouse_id/date_from/date_to` individual & kombinasi, sort
  `created_at DESC`, exclude soft-deleted.

Cycle interface → implement → test per method, review gate per fitur
(create, get, list, update, delete masing-masing atau digabung wajar
sesuai granularitas — ikuti CLAUDE.md §7 tapi jangan batch semua 5
method jadi satu commit besar).

Test coverage wajib: TC-01 (create + duplicate), TC-02 (get + 404),
TC-03 (list shape + filter), TC-04 (delete draft ok / posted 422 /
unknown 404 — status posted diuji setelah Phase 6 tersedia, atau pakai
seed data langsung berstatus posted via DB setup di test jika Phase 6
belum selesai; catat di komentar test mana yang menunggu Phase 6).

## Phase 6 — POST Inventory In → bagian TC-09

Implementasi `PRD.md` §6.1: lock dokumen, upsert+lock
`stock_balances`, insert batch, insert movement IN, update balance,
update status. Semua dalam satu `TxManager.WithTx`.

Pembagian layer (jangan ditukar):
- `usecase/inventoryin_post_usecase.go`: orkestrasi langkah 1-6, bebas
  dari SQL, return `ErrInvalidStatusTransition` jika status bukan
  draft.
- `repository/postgres/stock_batch_repo.go` +
  `stock_balance_repo.go`: SQL murni, `FOR UPDATE`, upsert
  `ON CONFLICT DO NOTHING`.

Test: unit (fake repo) untuk alur post sukses + double-post ditolak;
integration untuk locking behavior + broadcast dipanggil setelah commit
(assert lewat fake/mock Broadcaster dulu, WS asli baru Phase 11).

## Phase 7 — Inventory Out: CRUD (mirror Phase 5)

Sama seperti Phase 5 tapi untuk `inventory_outs`/`inventory_out_lines`.
Tidak perlu detail berulang — pola identik, ulangi cycle per method.

## Phase 8 — POST Inventory Out + FIFO + Allocations + Locking → TC-05, TC-06, TC-08

**INTI PENILAIAN — alokasikan waktu terbesar di sini.**

Implementasi `PRD.md` §6.2 persis: lock dokumen → lock
`stock_balances` (gerbang, §6.3) → `SELECT ... FOR UPDATE ORDER BY
received_at ASC, id ASC` scoped `(item_id, warehouse_id)` → iterasi
konsumsi `min(remaining, sisa)` → insert allocation + movement per batch
tersentuh → jika kurang, rollback total dengan 422
`INSUFFICIENT_STOCK` (message available vs requested) → update balance
→ update status.

Pembagian layer:
- `usecase/inventoryout_post_usecase.go`: loop konsumsi, keputusan
  tolak/terima, bebas dari SQL.
- `repository/postgres/stock_batch_repo.go`:
  `LockBatchesForUpdate(ctx, itemID, warehouseID)` — **wajib filter
  `warehouse_id`** (beda dari PRD lama yang single-warehouse), plus
  `UpdateRemainingQty`.

Test wajib (unit fake-repo + integration Postgres nyata):
- TC-05: 2 batch beda warehouse pun tidak boleh ketuker (uji eksplisit
  bahwa batch dari warehouse lain tidak ikut terambil meski
  `received_at` lebih tua).
- TC-06: insufficient → rollback total, no movement, no allocation.
- TC-08: dua dokumen Out berurutan, dokumen kedua menghabiskan sisa
  batch pertama sebelum menyentuh batch kedua.
- Concurrency: dua post Out bersamaan `(item, warehouse)` sama →
  goroutine + `sync.WaitGroup`, no oversell.
- Concurrency: post In + post Out bersamaan `(item, warehouse)` sama →
  balance akhir == `SUM(remaining_qty)`.
- Konsistensi: `stock_balances.qty == SUM(stock_batches.remaining_qty
  WHERE is_active)` setelah campuran operasi.

## Phase 9 — CANCEL In + CANCEL Out → TC-07

**Cancel Inventory In** (`PRD.md` §6.4): lock dokumen (status harus
`posted`), lock balance, lock semua batch turunan dokumen, cek
`remaining_qty < initial_qty` di SALAH SATU batch → jika ya, 422
`BATCH_ALREADY_CONSUMED` (rollback total, tidak ada batch yang
diubah sebagian). Jika lolos: `is_active=false` semua batch,
`REVERSAL_IN` movement, kurangi balance, status `cancelled`.

**Cancel Inventory Out** (`PRD.md` §6.5): lock dokumen (status
`posted`), lock balance, ambil semua allocation `released_at IS NULL`
milik dokumen, lock batch terkait, kembalikan qty ke batch asal
(`stock_batch_id` di allocation — bukan FIFO ulang), set
`released_at`, `REVERSAL_OUT` movement per batch, tambah balance, status
`cancelled`.

Test wajib:
- TC-07: cancel Out → allocation released, balance restored, reversal
  movement bertambah, baris movement lama tidak berubah (append-only
  check).
- Cancel In dengan batch terkonsumsi sebagian → 422
  `BATCH_ALREADY_CONSUMED`, tidak ada perubahan apa pun (rollback
  verified).
- Double-cancel (cancel dokumen yang sudah cancelled) → 422.
- Cancel dokumen draft (belum posted) → 422.
- Append-only: verifikasi `stock_movements` tidak pernah ter-UPDATE/
  DELETE — hanya row baru bertambah.

## Phase 10 — Stock Query Endpoints

`GET /api/items/:item_id/stock`, `GET
/api/items/:item_id/stock/movements`, `GET
/api/warehouses/:warehouse_id/stock`. Baca dari `stock_balances` +
`stock_movements`, tanpa mutasi. Pagination sederhana untuk movements
(mengikuti pola list di §7 jika relevan, atau limit/offset — putuskan
saat implementasi berdasarkan kebutuhan UI `/stock`).

## Phase 11 — Realtime WS → TC-09

Hub gorilla/websocket di `/api/stock/realtime`, heartbeat ping/pong,
broadcast setelah commit (dipanggil dari usecase post/cancel In/Out
lewat interface `Broadcaster`, bukan hub konkret).

Verifikasi scripted: test Go dengan 2 WS client — post In → kedua client
terima payload < 2 detik sesuai shape event; client yang connect setelah
mutasi tidak menerima replay.

Gotcha (tidak berubah dari PLAN lama): broadcast dipanggil SETELAH DB
commit sukses, bukan di dalam transaction.

## Phase 12 — Seed Data Lengkap

Isi seed via usecase **post** (bukan INSERT mentah): 2 warehouse, 4-5
item, beberapa dokumen In yang di-post dengan `received_at`/`doc_date`
berbeda per item (supaya ada ≥2 batch per item untuk demo FIFO), lewat
warehouse berbeda supaya multi-warehouse langsung terlihat saat demo.
Idempotent — skip jika tabel `items` (atau `inventory_ins`) sudah berisi
data.

```
feat(seed): implement demo seed via inventory-in post usecase
test(seed): verify seed idempotency
```

## Phase 13 — Frontend: 7 Halaman → TC-10

Ikuti `PRD.md` §8 persis. Layering: types → services → composables →
components → pages. `/inventory/out/[id]` dengan FIFO allocation table
adalah yang **paling penting** untuk dikerjakan dengan teliti (bukti
visual FIFO).

Commit pattern (tanpa interface step, CLAUDE.md §7):
```
feat(web): add domain types and http service with runtimeConfig base url
feat(web): add warehouse/item/inventory-in/inventory-out/stock services
feat(web): add useStockSocket with connection indicator, backoff reconnect, and refetch-on-reconnect
feat(web): add status badge, confirm dialog, filter bar, pagination components
feat(web): add inventory-in list/create/detail pages
feat(web): add inventory-out list/create/detail pages with fifo allocation table
feat(web): add stock dashboard page with realtime row highlight
```

Tiap commit body mencatat verifikasi manual (misal "verified: two tabs,
post Out in tab A updates /stock in tab B without refresh, FIFO
allocation matches expected batches").

Gotcha (tidak berubah): dual base URL, CORS origin, refetch-then-resume
pada reconnect.

## Phase 14 — README (WAJIB, deliverable SPEC.md)

Isi:
- Cara run (`docker compose up --build`) + cara test (`make test`).
- **Technical assumptions** — salin semua baris tabel `PRD.md`
  Section 3 (semua keputusan Bagian B asli).
- Diagram Mermaid: komponen (Nuxt ↔ Fiber ↔ Postgres, WS hub) + sequence
  post-Out (request → tx begin → lock dokumen → lock balance → SELECT
  FOR UPDATE batches → konsumsi → commit → broadcast).
- Locking strategy + kenapa balance-row lock diperlukan (`PRD.md`
  §6.3 verbatim).
- Contoh query COGS (agregasi `stock_movements` type=OUT × batch
  `unit_cost`).
- Known limitations: auth, idempotency key, FIFO tidak lintas
  warehouse (keputusan sadar), Redis pub/sub jika backend
  multi-instance.

```
docs(repo): add complete README
```

## Phase 15 — BONUS (jika waktu sisa, urut prioritas)

1. `api.http` — contoh call semua endpoint termasuk skenario FIFO demo
   (2x post In beda tanggal → 1x post Out lintas batch) dan skenario
   cancel.
2. E2E Playwright — 2 skenario dari `PRD.md` §9 (cross-client
   realtime, FIFO allocation di UI).
3. GitHub Actions CI (vet, lint, test dengan Postgres service) +
   depguard (sudah aktif sejak Phase 3 lewat `.golangci.yml` yang sudah
   ada).

**Aturan prioritas: TC-01..TC-10 adalah rubrik penilaian. Apa pun yang
tidak melayani 10 TC itu adalah bonus dan dikorbankan duluan kalau waktu
mepet.** Jika suatu fase molor, laporkan dan usulkan apa yang dipotong —
jangan diam-diam skip test.

## Final Check

Jalankan seluruh checklist Acceptance Criteria `PRD.md` Section 10
satu per satu dari kondisi bersih (`docker compose down -v` → `up
--build`), laporkan hasil per checkbox. Yang gagal = belum selesai.

---

## Aturan untuk Eksekutor (tidak berubah dari PLAN lama)

- Jangan membuat ulang plan, jangan reorder fase tanpa konfirmasi.
- Jika sebuah fase terasa perlu dipecah/diubah, usulkan dulu (CLAUDE.md
  §2) — jangan diam-diam menyimpang.
- Jika menemukan hal yang tidak tercover `PRD.md` maupun
  `PLAN.md`: berhenti, tanya, dan usulkan penambahan ke dokumen
  yang tepat.
- Di awal SETIAP sesi baru: baca CLAUDE.md → `PRD.md` (atau
  `PRD.md` jika sudah di-approve dan menggantikan) → `PLAN.md` (atau
  `PLAN.md`) → `git log --oneline -20` → laporkan posisi saat ini
  terhadap fase di file ini, lalu lanjutkan.
