<script setup lang="ts">
import { warehouseService } from '~/services/warehouse.service'
import { itemService } from '~/services/item.service'
import { inventoryOutService } from '~/services/inventory-out.service'
import type { InventoryInInput, InventoryOutInput } from '~/types/inventory'

const { data: warehousesData } = await useAsyncData('warehouses', () => warehouseService.list())
const { data: itemsData } = await useAsyncData('items', () => itemService.list())
const warehouses = computed(() => warehousesData.value ?? [])
const items = computed(() => itemsData.value ?? [])

const error = ref<string | null>(null)
const router = useRouter()

async function handleSubmit(payload: InventoryInInput | InventoryOutInput) {
  error.value = null
  try {
    const created = await inventoryOutService.create(payload as InventoryOutInput)
    await router.push(`/inventory/out/${created.id}`)
  } catch (err) {
    error.value = err instanceof Error ? err.message : 'Failed to create document'
  }
}
</script>

<template>
  <div class="mx-auto max-w-3xl p-6">
    <h1 class="text-xl font-semibold text-gray-900">Create Inventory Out</h1>
    <p v-if="error" class="mt-4 text-sm text-red-600">{{ error }}</p>
    <div class="mt-4">
      <DocumentForm type="out" :items="items" :warehouses="warehouses" @submit="handleSubmit" />
    </div>
  </div>
</template>
