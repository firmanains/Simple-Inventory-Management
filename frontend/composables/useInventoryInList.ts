import type { DocumentFilter, InventoryIn } from '~/types/inventory'
import { inventoryInService } from '~/services/inventory-in.service'

export function useInventoryInList() {
  const filter = ref<DocumentFilter>({ page: 1, per_page: 20 })
  const documents = ref<InventoryIn[]>([])
  const total = ref(0)
  const lastPage = ref(1)
  const loading = ref(false)
  const error = ref<string | null>(null)

  async function refresh() {
    loading.value = true
    error.value = null
    try {
      const result = await inventoryInService.list(filter.value)
      documents.value = result.data
      total.value = result.total
      lastPage.value = result.last_page
    } catch (err) {
      error.value = err instanceof Error ? err.message : 'Failed to load documents'
    } finally {
      loading.value = false
    }
  }

  watch(filter, refresh, { deep: true, immediate: true })

  return { filter, documents, total, lastPage, loading, error, refresh }
}
