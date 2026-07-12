import type { InventoryOut } from '~/types/inventory'
import { inventoryOutService } from '~/services/inventory-out.service'

export function useInventoryOutDetail(id: string) {
  const document = ref<InventoryOut | null>(null)
  const loading = ref(false)
  const error = ref<string | null>(null)
  const actionPending = ref(false)
  const actionError = ref<string | null>(null)

  async function refresh() {
    loading.value = true
    error.value = null
    try {
      document.value = await inventoryOutService.get(id)
    } catch (err) {
      error.value = err instanceof Error ? err.message : 'Failed to load document'
    } finally {
      loading.value = false
    }
  }

  // post/cancel refetch via GET afterwards rather than using the action
  // response directly: only GET /api/inventory-outs/:id attaches FIFO
  // allocations (PRD.md §7 decision) — the post/cancel action responses
  // carry an empty `allocations: []` on every line, so using them as-is
  // would show "no allocations" right after posting.
  async function post() {
    actionPending.value = true
    actionError.value = null
    try {
      await inventoryOutService.post(id)
      await refresh()
    } catch (err) {
      actionError.value = err instanceof Error ? err.message : 'Failed to post document'
    } finally {
      actionPending.value = false
    }
  }

  async function cancel() {
    actionPending.value = true
    actionError.value = null
    try {
      await inventoryOutService.cancel(id)
      await refresh()
    } catch (err) {
      actionError.value = err instanceof Error ? err.message : 'Failed to cancel document'
    } finally {
      actionPending.value = false
    }
  }

  refresh()

  return { document, loading, error, actionPending, actionError, refresh, post, cancel }
}
