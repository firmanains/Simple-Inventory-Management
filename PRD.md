# PRD — Mini Inventory Management System

> Dibangun langsung dari `SPEC.md` (spesifikasi asli): dokumen
> (Inventory In/Out) dengan lifecycle draft→posted→cancelled,
> multi-warehouse, dan FIFO yang di-scope per (item, warehouse).

## 1. Ringkasan

Sistem manajemen inventory yang mencatat **dokumen** Inventory In dan
Inventory Out (bukan mutasi stok langsung). Setiap dokumen punya header +
line items dan lifecycle `draft → posted → cancelled`. Stok baru berubah
saat dokumen **di-posting**; cancel membalik efek stok via reversal
ledger. Sistem multi-warehouse; FIFO discope per `(item_id,
warehouse_id)`. Perubahan stok disiarkan realtime ke semua client yang
terhubung via WebSocket.

Test ini menilai:
1. Kebenaran lifecycle dokumen (draft/posted/cancelled) dan locking-nya.
2. Kebenaran algoritma FIFO per warehouse, termasuk edge case cancel.
3. Konsistensi ledger append-only dan saldo terdenormalisasi.
4. Update realtime lintas client.

## 2. Tujuan (Goals)

- Item dan warehouse adalah master data (CRUD minimal, dibutuhkan
  sebagai FK oleh dokumen).
- Inventory In/Out adalah dokumen dengan lifecycle penuh: create (draft)
  → edit/delete (hanya saat draft) → post (efek stok permanen, hanya
  sekali) → cancel (membalik efek, hanya dari posted).
- Posting Inventory In melahirkan satu batch baru per line, dengan
  `received_at` sebagai kunci urutan FIFO.
- Posting Inventory Out mengonsumsi batch tertua dulu, hanya dari batch
  di warehouse yang sama dengan dokumen (`(item_id, warehouse_id)`
  scope).
- Cancel Inventory Out mengembalikan quantity ke batch asalnya (yang
  tercatat di allocation), bukan ke batch termuda/tertua.
- Cancel Inventory In ditolak jika ada batch turunannya yang sudah
  terkonsumsi sebagian/seluruhnya (mencegah stok negatif/rusaknya
  alokasi Out yang sudah posted).
- `stock_movements` adalah ledger append-only — tidak pernah di-UPDATE
  atau di-DELETE; pembatalan selalu berupa baris reversal baru.
- Semua entitas utama pakai soft delete (`deleted_at`).
- Semua client yang terhubung melihat perubahan stok tanpa refresh
  manual.
- Seluruh sistem jalan dengan satu `docker compose up --build`.

### Non-Goals (di luar scope test ini)

- Autentikasi/otorisasi — SPEC.md eksplisit "No authentication
  required". Dicatat di README sebagai known limitation untuk produksi.
- Strategi costing selain FIFO (LIFO, weighted average, dsb).
- Endpoint/laporan COGS — `unit_cost` tetap disimpan per batch untuk
  audit/COGS-ready, tapi tidak ada endpoint/halaman laporan. README
  menyertakan contoh query COGS manual.
- Import/export file (CSV/Excel).
- Idempotency key untuk retry HTTP — dicatat sebagai known limitation.
- Partial fulfillment pada Inventory Out — insufficient stock menolak
  seluruh dokumen, tidak ada penerimaan sebagian.
- FIFO lintas warehouse — sebuah dokumen Out hanya boleh mengambil dari
  warehouse yang tercantum di headernya.

## 3. Decisions (LOCKED — jangan ditanyakan ulang)

SPEC.md tidak menjelaskan detail implementasi berikut. Keputusan sudah
diambil; ikuti persis. **Semua baris di tabel ini WAJIB juga dicatat di
README bagian "Technical assumptions"** (deliverable SPEC.md).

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
| 9 | `unit_cost` | Disimpan per batch (`numeric(12,2)`) untuk audit/COGS-ready. Tidak ada endpoint COGS report — di luar scope; README menyertakan contoh query COGS. |
| 10 | DB driver | **`lib/pq`** (sudah terpasang di go.mod, dipakai `item_repo.go` sebelumnya). `pgx` (jackc) lebih modern untuk proyek baru, tapi driver swap tidak dilakukan karena di luar scope test — dicatat sebagai known limitation di README. |

### Production practices yang tetap wajib (dipertahankan dari PRD lama)

- Config via environment variables (DB DSN, port, CORS origin, WS URL),
  tanpa nilai hardcoded.
- Structured logging `log/slog`, JSON handler, request logging
  middleware.
- Graceful shutdown — SIGTERM/SIGINT menutup WS connections dan DB pool.
- Error response konsisten: `{ "error": { "code": "...", "message":
  "..." } }` (lihat Section 5).
- Request validation di boundary sebelum masuk usecase.
- Context propagation — semua query DB menerima `context.Context`.
- Request ID middleware (`X-Request-ID`).
- Multi-stage Docker build untuk backend.
- Layering Clean Architecture: delivery → usecase → domain (detail di
  `PLAN.md`).

## 4. Data Model

Semua tabel utama (`warehouses`, `items`, `inventory_ins`,
`inventory_in_lines`, `inventory_outs`, `inventory_out_lines`,
`stock_batches`, `stock_allocations`) punya `created_at`, `updated_at`,
`deleted_at` (soft delete) kecuali `stock_movements` (append-only, lihat
di bawah). Semua PK `UUID` (`gen_random_uuid()`).

### 4.1 `warehouses`
| Kolom | Tipe | Keterangan |
|---|---|---|
| id | UUID | PK |
| code | string, unique | Kode gudang |
| name | string | Nama gudang |

### 4.2 `items`
| Kolom | Tipe | Keterangan |
|---|---|---|
| id | UUID | PK |
| sku | string, unique | Kode barang |
| name | string | Nama barang |
| unit | string | Satuan (pcs, box, kg, dst) |

> **Catatan penting:** TIDAK ada `current_stock` di `items` — stok
> sekarang per warehouse, lihat `stock_balances` (4.9). Ini beda paling
> mendasar dari PRD lama.

### 4.3 `inventory_ins` (header)
| Kolom | Tipe | Keterangan |
|---|---|---|
| id | UUID | PK |
| reference_number | string, **UNIQUE** (partial: `WHERE deleted_at IS NULL`, lihat Section 3 keputusan #6) | Nomor dokumen dari user |
| warehouse_id | FK → warehouses.id | |
| doc_date | date | Tanggal dokumen |
| status | enum(`draft`,`posted`,`cancelled`) | default `draft` |
| note | string, nullable | |
| posted_at | timestamptz, nullable | |
| cancelled_at | timestamptz, nullable | |

### 4.4 `inventory_in_lines`
| Kolom | Tipe | Keterangan |
|---|---|---|
| id | UUID | PK |
| inventory_in_id | FK → inventory_ins.id | |
| item_id | FK → items.id | |
| quantity | int, `CHECK (quantity > 0)` | |
| unit_cost | numeric(12,2) | |

### 4.5 `inventory_outs` (header)
Sama seperti 4.3, ganti nama tabel/FK ke `inventory_outs`.

### 4.6 `inventory_out_lines`
| Kolom | Tipe | Keterangan |
|---|---|---|
| id | UUID | PK |
| inventory_out_id | FK → inventory_outs.id | |
| item_id | FK → items.id | |
| quantity | int, `CHECK (quantity > 0)` | |

### 4.7 `stock_batches`
Unit FIFO. **Lahir saat Inventory In di-POST**, bukan saat draft dibuat.

| Kolom | Tipe | Keterangan |
|---|---|---|
| id | UUID | PK |
| item_id | FK → items.id | |
| warehouse_id | FK → warehouses.id | |
| source_in_line_id | FK → inventory_in_lines.id | Asal batch, dipakai saat cancel In |
| initial_qty | int, `CHECK (initial_qty > 0)` | Tidak berubah, untuk audit |
| remaining_qty | int, `CHECK (remaining_qty >= 0)` | Defense-in-depth — oversell yang lolos aplikasi tetap gagal di DB |
| unit_cost | numeric(12,2) | |
| received_at | timestamptz | Kunci urutan FIFO |
| is_active | bool, default `true` | `false` jika dokumen In-nya di-cancel |

Index FIFO (partial): `(item_id, warehouse_id, received_at, id) WHERE
remaining_qty > 0 AND is_active` — tepat melayani query FIFO scoped per
warehouse.

### 4.8 `stock_allocations`
Satu baris per `(out_line, batch)` yang tersentuh FIFO. Ditampilkan di
`/inventory/out/[id]` sebagai bukti alokasi FIFO per line.

| Kolom | Tipe | Keterangan |
|---|---|---|
| id | UUID | PK |
| inventory_out_line_id | FK → inventory_out_lines.id | |
| stock_batch_id | FK → stock_batches.id | Batch asal — dipakai saat cancel Out untuk release ke tempat yang benar |
| quantity | int, `CHECK (quantity > 0)` | |
| released_at | timestamptz, nullable | Diisi saat dokumen Out di-cancel |

### 4.9 `stock_balances`
Saldo terdenormalisasi per `(item, warehouse)` — untuk query cepat DAN
sebagai **titik lock** (lihat Section 6).

| Kolom | Tipe | Keterangan |
|---|---|---|
| id | UUID | PK |
| item_id | FK → items.id | |
| warehouse_id | FK → warehouses.id | |
| qty | int, `CHECK (qty >= 0)` | |

`UNIQUE (item_id, warehouse_id)`. Invariant: harus selalu ==
`SUM(stock_batches.remaining_qty)` untuk `(item, warehouse)` tsb, di
antara batch yang `is_active`.

### 4.10 `stock_movements` (ledger, APPEND-ONLY)
**Dilarang UPDATE/DELETE selamanya** — tidak punya `updated_at`/
`deleted_at`. Pembatalan selalu menambah baris reversal baru, tidak
pernah mengubah baris lama.

| Kolom | Tipe | Keterangan |
|---|---|---|
| id | UUID | PK |
| item_id | FK → items.id | |
| warehouse_id | FK → warehouses.id | |
| type | enum(`IN`,`OUT`,`REVERSAL_IN`,`REVERSAL_OUT`) | |
| quantity | int, `CHECK (quantity > 0)` | Selalu positif; arah ditentukan oleh `type` |
| reference_type | enum(`inventory_in`,`inventory_out`) | |
| reference_id | UUID | id dokumen |
| stock_batch_id | FK → stock_batches.id, nullable | |
| created_at | timestamptz | |

> Desain: posting Out yang menyentuh 3 batch menghasilkan **3 baris**
> `stock_movements` type=OUT (satu per batch), bukan satu baris gabungan
> — audit per batch tetap akurat. Sama untuk cancel Out (satu
> `REVERSAL_OUT` per batch yang di-release).

**Penegakan level DB (defense-in-depth):** selain disiplin aplikasi
(repository `stock_movements` cuma punya method `Create` — tidak ada
`Update`/`Delete` sama sekali, lihat `PLAN.md` Struktur Repo), migration
memasang trigger `BEFORE UPDATE OR DELETE ON stock_movements` yang
`RAISE EXCEPTION`. Konsisten dengan CHECK constraint di `stock_batches`
(Section 4.7) yang juga defense-in-depth di level DB, bukan hanya
disiplin aplikasi. Test wajib ada di Section 9.

## 5. Error Codes

Satu tempat pemetaan: `error_mapper.go` di layer delivery. **Dilarang**
memetakan berdasarkan string matching `err.Error()` — selalu lewat
sentinel/typed domain error atau `*pq.Error` (untuk 23505, lihat Section
3 keputusan #10).

| Code | HTTP | Kapan |
|---|---|---|
| `VALIDATION_ERROR` | 400 | Payload salah bentuk, quantity ≤ 0, field wajib kosong |
| `NOT_FOUND` | 404 | Dokumen/item/warehouse id tidak ada |
| `DUPLICATE_REFERENCE` | 409 | `reference_number` sudah dipakai (via SQLSTATE 23505) |
| `INSUFFICIENT_STOCK` | 422 | Post Out melebihi tersedia (message menyebut available vs requested) |
| `INVALID_STATUS_TRANSITION` | 422 | Edit/delete/post/cancel pada status yang tidak mengizinkan |
| `BATCH_ALREADY_CONSUMED` | 422 | Cancel In yang batch-nya sudah terpakai |
| `INTERNAL_ERROR` | 500 | Selain di atas — jangan bocorkan detail DB |

Format response: `{ "error": { "code": "...", "message": "..." } }`.

## 6. Locking & Transaction Strategy

Urutan lock **selalu sama** di semua jalur (anti-deadlock):

```
dokumen → stock_balances → stock_batches
```

### 6.1 POST Inventory In (satu transaction)
1. `SELECT ... FROM inventory_ins WHERE id=$1 FOR UPDATE` → status harus
   `draft`, else 422 `INVALID_STATUS_TRANSITION`.
2. Untuk tiap line: pastikan baris `stock_balances (item, warehouse)`
   ada (`INSERT ... ON CONFLICT DO NOTHING`), lalu `SELECT ... FOR
   UPDATE` ← **gerbang serialisasi**.
3. `INSERT stock_batches` (`remaining_qty = initial_qty = line.quantity`,
   `received_at = doc_date` atau `now`).
4. `INSERT stock_movements` type=`IN`.
5. `UPDATE stock_balances SET qty = qty + quantity`.
6. `UPDATE inventory_ins SET status='posted', posted_at=now`.
7. COMMIT → broadcast.

### 6.2 POST Inventory Out (satu transaction)
1. Lock dokumen `FOR UPDATE` → status harus `draft`, else 422.
2. Untuk tiap line: upsert + lock `stock_balances FOR UPDATE` ← gerbang.
3. `SELECT * FROM stock_batches WHERE item_id=$1 AND warehouse_id=$2 AND
   remaining_qty > 0 AND is_active ORDER BY received_at ASC, id ASC FOR
   UPDATE` — tie-break deterministik via `id`.
4. Iterasi batch: konsumsi `min(remaining_qty, sisa_permintaan)` →
   `UPDATE` remaining_qty, `INSERT stock_allocations`, `INSERT
   stock_movements` type=`OUT` **satu baris per batch tersentuh**.
5. Jika total tersedia < diminta → **ROLLBACK seluruhnya**, 422
   `INSUFFICIENT_STOCK` dengan message menyebut available vs requested.
   Tidak ada partial fulfillment.
6. `UPDATE stock_balances SET qty = qty - total`.
7. `UPDATE inventory_outs SET status='posted', posted_at=now`.
8. COMMIT → broadcast.

### 6.3 Kenapa lock `stock_balances` wajib (jangan dihapus sebagai "redundan")

`FOR UPDATE` hanya mengunci baris yang **benar-benar ditemukan**. Jika
query batch mengembalikan **nol baris** (belum pernah ada In, atau semua
batch habis), maka tidak ada yang terkunci — celah race antara post-In
dan post-Out bersamaan pada `(item, warehouse)` yang sama. Baris
`stock_balances` selalu ada (di-upsert dulu di langkah 2), jadi ia
gerbang antrean yang andal. Item/warehouse berbeda tetap paralel; hanya
`(item, warehouse)` yang sama diserialisasi.

### 6.4 CANCEL Inventory In (satu transaction)
1. Lock dokumen `FOR UPDATE` → status harus `posted`, else 422.
2. Lock `stock_balances` terkait `FOR UPDATE`.
3. Lock semua `stock_batches` milik dokumen ini `FOR UPDATE`.
4. Jika ADA batch dengan `remaining_qty < initial_qty` → ROLLBACK, 422
   `BATCH_ALREADY_CONSUMED`.
5. Set `is_active=false` pada semua batch tsb (jangan hapus — audit).
6. `INSERT stock_movements` type=`REVERSAL_IN`.
7. `UPDATE stock_balances SET qty = qty - initial_qty`.
8. Status → `cancelled`, `cancelled_at=now`.
9. COMMIT → broadcast.

### 6.5 CANCEL Inventory Out (satu transaction)
1. Lock dokumen `FOR UPDATE` → status harus `posted`, else 422.
2. Lock `stock_balances FOR UPDATE`.
3. Ambil semua `stock_allocations` milik dokumen ini `WHERE released_at
   IS NULL`, lock batch terkait `FOR UPDATE`.
4. Untuk tiap allocation: `batch.remaining_qty += allocation.quantity`
   (kembali ke batch asal), set `allocation.released_at = now`.
5. `INSERT stock_movements` type=`REVERSAL_OUT` (satu baris per batch).
6. `UPDATE stock_balances SET qty = qty + total`.
7. Status → `cancelled`, `cancelled_at=now`.
8. COMMIT → broadcast.

### 6.6 Realtime Event Payload

Setiap "→ broadcast" di 6.1-6.5 mengirim event dengan shape:

```json
{
  "event": "stock.updated",
  "item_id": "...", "sku": "...",
  "warehouse_id": "...", "warehouse_code": "...",
  "qty": 123,
  "change": { "type": "IN|OUT|REVERSAL_IN|REVERSAL_OUT", "quantity": 10 },
  "reference": { "type": "inventory_in|inventory_out", "id": "...", "reference_number": "..." },
  "timestamp": "RFC3339"
}
```

- `qty` adalah saldo **terkini** `(item, warehouse)` setelah operasi
  (bukan delta) — nilai ini yang langsung dipakai frontend untuk
  menimpa baris `/stock` tanpa refetch.
- Satu dokumen yang menyentuh **N pasangan** `(item, warehouse)`
  menghasilkan **N event terpisah**, satu per pasangan — bukan satu
  event gabungan. Sejalan dengan `stock_movements` yang juga satu baris
  per batch tersentuh (Section 4.10).
- Broadcast **global** — semua client terhubung menerima semua event,
  tidak ada per-room/per-warehouse subscription.
- Dikirim **setelah COMMIT sukses** (Section 3 keputusan #7), tidak
  pernah di dalam transaction.

## 7. API & Pagination

Endpoint persis seperti `SPEC.md` (prefix `/api`). Tambahkan `GET
/healthz`.

### Inventory In
```
POST   /api/inventory-ins
GET    /api/inventory-ins              (pagination + filter: status, warehouse_id, date_from, date_to)
GET    /api/inventory-ins/:id
PUT    /api/inventory-ins/:id
DELETE /api/inventory-ins/:id
POST   /api/inventory-ins/:id/post
POST   /api/inventory-ins/:id/cancel
```

### Inventory Out
```
POST   /api/inventory-outs
GET    /api/inventory-outs             (pagination + filter)
GET    /api/inventory-outs/:id
PUT    /api/inventory-outs/:id
DELETE /api/inventory-outs/:id
POST   /api/inventory-outs/:id/post
POST   /api/inventory-outs/:id/cancel
```

### Semantik `PUT` (edit draft)

`PUT /api/inventory-ins/:id` dan `PUT /api/inventory-outs/:id` **replace
seluruh line items** dalam satu transaction: hapus semua line lama,
insert line baru dari payload — bukan patch per line. Aman karena
`draft` belum punya efek stok (belum melahirkan batch/movement apa pun).
Field header (`reference_number`, `warehouse_id`, `doc_date`, `note`)
ikut diperbarui dari payload yang sama.

Status selain `draft` → 422 `INVALID_STATUS_TRANSITION` (Section 3
keputusan #5).

### `GET /api/inventory-outs/:id` — FIFO allocation detail (keputusan 2026-07-13)

Section 8 mensyaratkan halaman `/inventory/out/[id]` menampilkan alokasi
FIFO per line (batch mana, qty berapa). Endpoint detail yang sudah ada
di-EMBED langsung dengan data ini — bukan endpoint terpisah, karena satu
halaman detail = satu request. Tiap line di response bertambah field
`allocations`:

```json
{
  "id": "...",
  "item_id": "...",
  "quantity": 60,
  "allocations": [
    {
      "batch_id": "...",
      "batch_received_at": "2026-06-01T00:00:00Z",
      "batch_unit_cost": 10,
      "quantity": 50,
      "released_at": null
    },
    {
      "batch_id": "...",
      "batch_received_at": "2026-06-10T00:00:00Z",
      "batch_unit_cost": 11,
      "quantity": 10,
      "released_at": null
    }
  ]
}
```

- `batch_received_at` wajib ada di tiap allocation — ini yang membuktikan
  ke reviewer bahwa batch tertua diambil duluan, langsung dari JSON tanpa
  cross-reference endpoint lain.
- Allocations diurutkan `batch_received_at` ASC (oldest-batch-first).
- Dokumen `draft`: `allocations` = array kosong `[]` (bukan `null`, bukan
  field yang hilang) — belum ada alokasi sebelum post.
- Dokumen `cancelled`: allocations tetap tampil dengan `released_at`
  terisi — bagian dari audit trail, tidak disembunyikan.
- `released_at` hanya muncul di JSON kalau terisi (`omitempty`); untuk
  dokumen `posted` yang belum di-cancel, field ini absen.

### Stock
```
GET    /api/items/:item_id/stock
GET    /api/items/:item_id/stock/movements
GET    /api/warehouses/:warehouse_id/stock
WS     /api/stock/realtime
```

Response shapes:
- `GET /api/items/:item_id/stock` →
  ```json
  { "item": {...}, "total_qty": 123, "balances": [{ "warehouse": {...}, "qty": 50 }] }
  ```
  `total_qty` = jumlah `qty` lintas semua warehouse untuk item ini;
  `balances` = breakdown per warehouse.
- `GET /api/warehouses/:warehouse_id/stock` → list `{ "item": {...}, "qty": ... }`
  untuk gudang itu, dibungkus pagination shape yang sama dengan
  "Response list" di bawah (`data/total/page/per_page/last_page`).
- `GET /api/items/:item_id/stock/movements` → ledger `stock_movements`
  untuk item itu, newest first, dibungkus pagination shape yang sama;
  tiap baris menyertakan `type`, `quantity`, `reference` (`type` + `id`),
  `stock_batch_id`.

### Master data (dibutuhkan sebagai FK, minimal)
```
POST   /api/warehouses
GET    /api/warehouses
POST   /api/items
GET    /api/items
```

### Response list (TC-03)
Wajib berbentuk:
```json
{ "data": [...], "total": 120, "page": 1, "per_page": 20, "last_page": 6 }
```
- Filter `status`, `warehouse_id`, `date_from`, `date_to` — harus
  bekerja sendiri-sendiri DAN kombinasi.
- Default sort: newest first (`created_at DESC`).
- Soft-deleted tidak muncul di list.

## 8. Frontend Spec (Nuxt 3) — 7 halaman

| Path | Deskripsi |
|---|---|
| `/inventory/in` | List + filter + pagination |
| `/inventory/in/create` | Form (header + dynamic line items) |
| `/inventory/in/[id]` | Detail read-only + tombol Post/Cancel + confirm dialog |
| `/inventory/out` | List + filter + pagination |
| `/inventory/out/create` | Form |
| `/inventory/out/[id]` | Detail + **FIFO allocation per line** (batch mana, qty berapa) — bukti FIFO di UI |
| `/stock` | Dashboard realtime |

### Halaman `/stock`

Tabel baris per **`(item × warehouse)`** — bukan per item — dengan
kolom: SKU, nama item, warehouse code, qty. Filter warehouse (dropdown,
diisi dari `GET /api/warehouses`). Baris **flash-highlight** saat qty
berubah via event realtime; matching baris pakai `(item_id,
warehouse_id)` gabungan dari event (Section 6.6), bukan `item_id` saja
— supaya perubahan di satu warehouse tidak menyalakan highlight di
baris warehouse lain untuk item yang sama.

### UX wajib (TC-10)
- Status badge: `draft`=grey, `posted`=green, `cancelled`=red.
- Post/Cancel selalu pakai confirmation dialog.
- Baris di `/stock` **flash highlight** saat qty berubah via realtime.
- Indikator koneksi terlihat (connected/reconnecting) + auto-reconnect
  dengan backoff.
- Saat reconnect berhasil: **refetch state via REST dulu**, baru resume
  listen (event selama disconnect hilang selamanya, tidak ada replay).

### Layering (dipertahankan dari PLAN lama)
```
types/ → services/ (satu-satunya tempat $fetch & URL) → composables/ → components/ → pages/
```
Komponen dilarang panggil `$fetch` langsung. Base URL hanya di
`services/http.ts` via `runtimeConfig`.

### Dual base URL (wajib — penyebab #1 realtime mati di Docker)
- Browser: `http://localhost:8080` + `ws://localhost:8080`.
- SSR/nitro: `http://backend:8080`.
- Via `NUXT_PUBLIC_API_BASE` dan `NUXT_PUBLIC_WS_URL`.
- Backend CORS untuk origin frontend (configurable via env).

### Sumber dropdown item/warehouse di form create

SPEC.md tidak meminta halaman CRUD item/warehouse, jadi form
`/inventory/in/create` dan `/inventory/out/create` memilih item &
warehouse lewat **dropdown**, diisi dari `GET /api/items` dan `GET
/api/warehouses`. **Dilarang** ada input UUID manual di form.

**Konsekuensi:** seed data (PLAN.md Phase 12) adalah **prasyarat
demo**, bukan bonus — tanpa seed, dropdown kosong dan reviewer tidak
bisa membuat dokumen apa pun lewat UI. PLAN.md Phase 12 dikerjakan
sebelum Phase 13 (frontend) dan tidak boleh dipotong meski waktu mepet.

## 9. Test Coverage — dipetakan langsung ke TC-01..TC-10

Ini rubrik penilaian mereka — setiap baris di bawah wajib punya test
otomatis (kecuali disebut lain), dan `test` commit (CLAUDE.md §7 & §8)
harus menyebut TC yang dipenuhi.

- **TC-01** create In → 201, status `draft`, TIDAK ADA stock movement;
  duplicate `reference_number` → 409 `DUPLICATE_REFERENCE`.
- **TC-02** detail → 200 header+lines; unknown id → 404 `NOT_FOUND`.
- **TC-03** list → shape `data/total/page/per_page/last_page`; filter
  individual & kombinasi; sort newest first.
- **TC-04** delete draft → sukses (soft delete, hilang dari list, masih
  di DB); delete posted → 422 `INVALID_STATUS_TRANSITION`; unknown →
  404.
- **TC-05** FIFO basic: batch A 50 (2026-06-01), batch B 30 (2026-06-10),
  Out 60 → ambil 50 dari A lalu 10 dari B; allocations tercatat benar;
  balance -60.
- **TC-06** insufficient → 422 `INSUFFICIENT_STOCK` + message menyebut
  available; TIDAK ADA movement tercipta (verifikasi count movement
  tidak berubah).
- **TC-07** cancel Out → allocations released, balance kembali ke nilai
  pre-out, reversal movement bertambah di ledger.
- **TC-08** partial batch ordering: Out#1 konsumsi sebagian batch A,
  Out#2 harus habiskan sisa batch A dulu sebelum menyentuh batch B.
- **TC-09** realtime: setelah post In, client yang sudah terhubung
  menerima event < 2 detik.
- **TC-10** (E2E) frontend dashboard: qty di `/stock` update live tanpa
  reload; drop koneksi memicu indikator reconnect + auto-reconnect.

### Tambahan wajib (bukan dari SPEC, tapi bukti kualitas — automated)
- Concurrency: dua post Out bersamaan pada item+warehouse sama → tidak
  oversell.
- Concurrency: post In + post Out bersamaan pada `(item, warehouse)`
  sama → balance akhir tetap == `SUM(remaining_qty)`, no lost update.
- Concurrency: dua `POST /api/inventory-ins` dengan `reference_number`
  sama → tepat satu 201, satu 409, nol 500.
- Double-post: dua request post pada dokumen yang sama bersamaan → tepat
  satu sukses, satu 422.
- Konsistensi: setelah rangkaian post/cancel campuran,
  `stock_balances.qty == SUM(stock_batches.remaining_qty WHERE
  is_active)` per `(item, warehouse)`.
- Append-only: cancel tidak pernah menghapus/mengubah baris
  `stock_movements` — hanya menambah reversal (verifikasi baris lama
  utuh).
- Append-only di level DB: percobaan `UPDATE`/`DELETE` langsung ke
  `stock_movements` (bypass aplikasi, raw SQL di test) harus gagal
  karena trigger `RAISE EXCEPTION` (Section 4.10).

### E2E Playwright — hanya 2 skenario (hemat waktu, deadline 2 hari)
- TC-10: dua browser context terpisah — post di context A, qty di
  `/stock` context B berubah tanpa reload + row highlight muncul.
- TC-05 di UI: FIFO allocation tampil benar di `/inventory/out/[id]`.

Wait strategy: auto-retry assertion (`expect(locator).toHaveText(...)`),
jangan `waitForTimeout` tetap.

## 10. Acceptance Criteria (Definition of Done)

- [ ] `docker compose up --build` menjalankan seluruh stack tanpa error
      dan tanpa langkah manual tambahan (termasuk migration otomatis).
- [ ] Bisa membuat warehouse dan item baru via API.
- [ ] TC-01: create In → 201 draft, no movement, duplicate reference →
      409.
- [ ] TC-02: detail 200 header+lines, unknown → 404.
- [ ] TC-03: list shape + filter individual & kombinasi + sort newest
      first.
- [ ] TC-04: delete draft sukses (soft delete), delete posted → 422,
      unknown → 404.
- [ ] TC-05: FIFO basic allocation lintas 2 batch terbukti via test.
- [ ] TC-06: insufficient stock → 422 dengan available vs requested, no
      movement tercipta.
- [ ] TC-07: cancel Out → allocation released ke batch asal, balance
      restored, reversal movement bertambah.
- [ ] TC-08: partial batch ordering — batch lama habis dulu sebelum
      batch baru tersentuh, lintas 2 dokumen Out.
- [ ] TC-09: broadcast realtime < 2 detik setelah post In, terverifikasi
      scripted.
- [ ] TC-10: dua browser context — perubahan stok context A muncul di
      context B tanpa refresh + row highlight; drop koneksi memicu
      indikator reconnect.
- [ ] Cancel In dengan batch terkonsumsi → 422 `BATCH_ALREADY_CONSUMED`.
- [ ] Double-post / double-cancel dokumen yang sama → tepat satu sukses,
      lainnya 422, dibuktikan test concurrency.
- [ ] `stock_balances.qty` konsisten dengan
      `SUM(stock_batches.remaining_qty WHERE is_active)` setelah
      rangkaian operasi campuran (in/out/cancel berulang).
- [ ] `stock_movements` terbukti append-only — cancel tidak pernah
      mengubah baris lama.
- [ ] Seed data aktif saat first boot: reviewer langsung bisa demo FIFO
      multi-warehouse tanpa input manual (dan seed tidak dobel saat
      restart).
- [ ] `make up`, `make test`, `make lint` semua jalan.
- [ ] `api.http` (jika waktu tersisa — bonus, lihat `PLAN.md` Phase
      15) mencakup semua endpoint termasuk skenario FIFO demo.
- [ ] E2E Playwright: 2 skenario (TC-10 cross-client, TC-05 FIFO
      allocation di UI) lulus.
- [ ] README lengkap: run, diagram Mermaid, keputusan desain (Section
      3), locking strategy + kenapa balance-row lock diperlukan
      (Section 6.3), contoh query COGS, known limitations.
