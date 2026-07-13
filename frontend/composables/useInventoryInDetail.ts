import type { InventoryIn } from '~/types/inventory'
import { inventoryInService } from '~/services/inventory-in.service'

export function useInventoryInDetail(id: string) {
  const document = ref<InventoryIn | null>(null)
  const loading = ref(false)
  const error = ref<string | null>(null)
  const actionPending = ref(false)
  const actionError = ref<string | null>(null)

  async function refresh() {
    loading.value = true
    error.value = null
    try {
      document.value = await inventoryInService.get(id)
    } catch (err) {
      error.value = err instanceof Error ? err.message : 'Failed to load document'
    } finally {
      loading.value = false
    }
  }

  async function post() {
    actionPending.value = true
    actionError.value = null
    try {
      document.value = await inventoryInService.post(id)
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
      document.value = await inventoryInService.cancel(id)
    } catch (err) {
      actionError.value = err instanceof Error ? err.message : 'Failed to cancel document'
    } finally {
      actionPending.value = false
    }
  }

  refresh()

  return { document, loading, error, actionPending, actionError, refresh, post, cancel }
}
