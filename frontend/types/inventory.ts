export type DocumentStatus = 'draft' | 'posted' | 'cancelled'

export interface Warehouse {
  id: string
  code: string
  name: string
  created_at: string
  updated_at: string
}

export interface Item {
  id: string
  sku: string
  name: string
  unit: string
  created_at: string
  updated_at: string
}

export interface Paginated<T> {
  data: T[]
  total: number
  page: number
  per_page: number
  last_page: number
}

export interface DocumentFilter {
  status?: DocumentStatus
  warehouse_id?: string
  date_from?: string
  date_to?: string
  page?: number
  per_page?: number
}

export interface InventoryInLine {
  id: string
  item_id: string
  quantity: number
  unit_cost: number
}

export interface InventoryInLineInput {
  item_id: string
  quantity: number
  unit_cost: number
}

export interface InventoryIn {
  id: string
  reference_number: string
  warehouse_id: string
  doc_date: string
  status: DocumentStatus
  note: string | null
  posted_at?: string
  cancelled_at?: string
  created_at: string
  updated_at: string
  lines: InventoryInLine[]
}

export interface InventoryInInput {
  reference_number: string
  warehouse_id: string
  doc_date: string
  note?: string | null
  lines: InventoryInLineInput[]
}

// Allocation is one FIFO allocation an Out line consumed — batch_received_at
// is the field that proves oldest-batch-first ordering (PRD.md §7 decision,
// 2026-07-13).
export interface Allocation {
  batch_id: string
  batch_received_at: string
  batch_unit_cost: number
  quantity: number
  released_at?: string
}

export interface InventoryOutLine {
  id: string
  item_id: string
  quantity: number
  allocations: Allocation[]
}

export interface InventoryOutLineInput {
  item_id: string
  quantity: number
}

export interface InventoryOut {
  id: string
  reference_number: string
  warehouse_id: string
  doc_date: string
  status: DocumentStatus
  note: string | null
  posted_at?: string
  cancelled_at?: string
  created_at: string
  updated_at: string
  lines: InventoryOutLine[]
}

export interface InventoryOutInput {
  reference_number: string
  warehouse_id: string
  doc_date: string
  note?: string | null
  lines: InventoryOutLineInput[]
}

export interface ItemStockBalance {
  warehouse: Warehouse
  qty: number
}

export interface ItemStock {
  item: Item
  total_qty: number
  balances: ItemStockBalance[]
}

export interface WarehouseStockRow {
  item: Item
  qty: number
}

export interface StockMovement {
  id: string
  type: 'IN' | 'OUT' | 'REVERSAL_IN' | 'REVERSAL_OUT'
  quantity: number
  reference_type: 'inventory_in' | 'inventory_out'
  reference_id: string
  stock_batch_id: string | null
  created_at: string
}

// StockEvent is the /api/stock/realtime wire payload (PRD.md §6.6).
export interface StockEvent {
  event: 'stock.updated'
  item_id: string
  sku: string
  warehouse_id: string
  warehouse_code: string
  qty: number
  change: {
    type: string
    quantity: number
  }
  reference: {
    type: string
    id: string
    reference_number: string
  }
  timestamp: string
}

export interface ApiError {
  code: string
  message: string
}
