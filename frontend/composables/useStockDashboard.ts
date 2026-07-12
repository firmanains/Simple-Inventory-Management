import type { Item, StockEvent, Warehouse } from '~/types/inventory'
import { warehouseService } from '~/services/warehouse.service'
import { stockService } from '~/services/stock.service'

export interface StockRow {
  item: Item
  warehouse: Warehouse
  qty: number
}

// Large enough to cover the whole demo catalog in one page — PLAN.md's
// "boleh seadanya" pagination rule applies to /stock too, this dashboard
// isn't meant to paginate.
const PER_PAGE = 200

export function rowKey(itemId: string, warehouseId: string): string {
  return `${itemId}:${warehouseId}`
}

export function useStockDashboard() {
  const warehouseFilter = ref('')
  const warehouses = ref<Warehouse[]>([])
  const rows = ref<StockRow[]>([])
  const loading = ref(false)
  const error = ref<string | null>(null)
  // Plain reactive object, not a ref<Set>: Vue 3's reactive proxy tracks
  // property add/delete on objects, so `delete highlighted[key]` after the
  // flash timeout is picked up without manually reassigning a new Set.
  const highlighted = reactive<Record<string, boolean>>({})

  async function ensureWarehouses() {
    if (warehouses.value.length === 0) {
      warehouses.value = await warehouseService.list()
    }
  }

  async function fetchWarehouseRows(warehouse: Warehouse): Promise<StockRow[]> {
    const result = await stockService.getWarehouseStock(warehouse.id, 1, PER_PAGE)
    return result.data.map((r) => ({ item: r.item, warehouse, qty: r.qty }))
  }

  async function refresh() {
    loading.value = true
    error.value = null
    try {
      await ensureWarehouses()
      const targets = warehouseFilter.value ? warehouses.value.filter((w) => w.id === warehouseFilter.value) : warehouses.value
      const nested = await Promise.all(targets.map(fetchWarehouseRows))
      rows.value = nested.flat()
    } catch (err) {
      error.value = err instanceof Error ? err.message : 'Failed to load stock'
    } finally {
      loading.value = false
    }
  }

  function flash(key: string) {
    highlighted[key] = true
    setTimeout(() => {
      delete highlighted[key]
    }, 1500)
  }

  // Matches PRD.md §8: a row is identified by (item_id, warehouse_id)
  // together, not item_id alone — otherwise an event for one warehouse
  // would light up another warehouse's row for the same item.
  function handleMessage(event: StockEvent) {
    const key = rowKey(event.item_id, event.warehouse_id)
    const row = rows.value.find((r) => rowKey(r.item.id, r.warehouse.id) === key)
    if (row) {
      row.qty = event.qty
      flash(key)
    } else if (!warehouseFilter.value || warehouseFilter.value === event.warehouse_id) {
      // First-ever stock for this (item, warehouse) pair — no existing row
      // to patch in place, so refetch to pick it up.
      refresh()
    }
  }

  const { status } = useStockSocket({
    onMessage: handleMessage,
    // Events lost while disconnected are never replayed (PRD.md §8) —
    // refetch REST state before trusting further realtime events.
    onReconnected: refresh,
  })

  watch(warehouseFilter, refresh, { immediate: true })

  return { warehouseFilter, warehouses, rows, loading, error, highlighted, status, refresh }
}
