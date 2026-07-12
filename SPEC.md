Fullstack Developer Technical Test — Inventory Management

Overview

Build a mini Inventory Management system that tracks inbound and outbound stock movements. The system must enforce FIFO (First-In First-Out) on outbound allocation and push realtime stock updates to connected clients.

Estimated time: 2 Days

***
Tech Stack

Layer	Options (pick one)
Backend	Go (Gin/Echo/Fiber) or Laravel (PHP 8.x)
Frontend	Vue 3 + Nuxt 3
Database	PostgreSQL or MySQL
Deployment	Docker + Docker Compose
	> The entire app must run with a single docker compose up --build command.

***
Domain Overview

Your system manages two types of inventory documents:

Inventory In — records of goods received into a warehouse
Inventory Out — records of goods issued from a warehouse

Each document goes through a lifecycle: draft → posted → cancelled

Only draft documents can be edited or deleted.
Posting an Inventory In increases stock; posting an Inventory Out decreases stock.
Cancelling a posted document reverses its stock effect.
When posting an Inventory Out, the system must allocate stock using FIFO — oldest batches consumed first.
Stock changes must be broadcast in realtime to all connected frontend clients.

***
API Endpoints to Implement

Inventory In

POST   /api/inventory-ins
GET    /api/inventory-ins              (pagination + filter: status, warehouse_id, date_from, date_to)
GET    /api/inventory-ins/:id
PUT    /api/inventory-ins/:id
DELETE /api/inventory-ins/:id
POST   /api/inventory-ins/:id/post
POST   /api/inventory-ins/:id/cancel

Inventory Out

POST   /api/inventory-outs
GET    /api/inventory-outs             (pagination + filter)
GET    /api/inventory-outs/:id
PUT    /api/inventory-outs/:id
DELETE /api/inventory-outs/:id
POST   /api/inventory-outs/:id/post
POST   /api/inventory-outs/:id/cancel

Stock

GET    /api/items/:item_id/stock
GET    /api/items/:item_id/stock/movements
GET    /api/warehouses/:warehouse_id/stock
WS/SSE /api/stock/realtime

***
Frontend Pages (Nuxt 3 + Vue 3)

Path	Description
/inventory/in	List, filter, paginate
/inventory/in/create	Create form
/inventory/in/[id]	Detail view (read-only)
/inventory/out	List, filter, paginate
/inventory/out/create	Create form
/inventory/out/[id]	Detail view with FIFO allocation per line
/stock	Realtime stock dashboard
	UX requirements:

Status badge: draft (grey), posted (green), cancelled (red)
Post and Cancel buttons with confirmation dialog
Stock dashboard row highlights briefly when qty changes via realtime
Reconnect automatically if WS/SSE connection drops

***
Test Cases

TC-01 — Create Inventory In

Create an Inventory In document via POST /api/inventory-ins.

Expected:

Returns 201 with full document, status = draft
No stock movement created yet
Duplicate reference_number is rejected

***
TC-02 — Get Detail

Fetch a single document via GET /api/inventory-ins/:id.

Expected:

Returns 200 with header + line items
Returns 404 for unknown id

***
TC-03 — List with Pagination and Filter

Query documents with various combinations of page, per_page, status, warehouse_id, date_from, date_to.

Expected:

Response includes data, total, page, per_page, last_page
Filters work individually and in combination
Default sort: newest first

***
TC-04 — Delete

Delete a draft document. Attempt to delete a posted document.

Expected:

Draft deleted successfully (soft delete — still in DB, not visible in list)
Posted document deletion returns 422
Unknown id returns 404

***
TC-05 — FIFO: Basic Allocation on Post

Two batches of Item X have been posted:

Batch A: 50 units, received 2026-06-01
Batch B: 30 units, received 2026-06-10

Create and post an Inventory Out for 60 units of Item X.

Expected:

System takes 50 from Batch A (older), then 10 from Batch B
Allocations correctly recorded
Stock balance decreases by 60

***
TC-06 — FIFO: Insufficient Stock

Post an Inventory Out requesting more units than available.

Expected:

Returns 422 with a clear error message including available quantity
No stock movement is created

***
TC-07 — FIFO: Cancel Restores Allocations

Cancel a posted Inventory Out.

Expected:

Allocations are released
Stock balance restored to pre-out value
Reversal movement added to ledger

***
TC-08 — FIFO: Partial Batch Ordering

After one Out partially consumes a batch, the next Out must consume the remainder of that batch before touching newer batches.

***
TC-09 — Realtime: WebSocket/SSE Push

After posting an Inventory In, all connected clients receive a stock update event within 2 seconds.

***
TC-10 — Realtime: Frontend Dashboard

Stock qty in the /stock page updates live without page refresh. Connection drop triggers visible reconnect indicator and auto-reconnects.

***
Deliverables

Git repository (GitHub/GitLab) with backend/ and frontend/ folders
README.md at root with:
How to run (docker compose up)
How to run tests
Technical assumptions made
Database migration files

***
Notes

No authentication required — focus on domain logic
Use soft delete (deleted_at) for all main entities
Stock movement table is append-only — never update or delete rows, always add a reversal entry
You may use any ORM or WebSocket library
