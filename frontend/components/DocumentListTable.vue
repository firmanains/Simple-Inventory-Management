<script setup lang="ts">
import type { InventoryIn, InventoryOut, Warehouse } from '~/types/inventory'

const props = defineProps<{
  type: 'in' | 'out'
  documents: Array<InventoryIn | InventoryOut>
  warehouses: Warehouse[]
}>()

const warehouseByID = computed(() => new Map(props.warehouses.map((w) => [w.id, w])))

function warehouseLabel(id: string): string {
  const w = warehouseByID.value.get(id)
  return w ? `${w.code} — ${w.name}` : id
}
</script>

<template>
  <table class="w-full min-w-max border-collapse text-left text-sm">
    <thead>
      <tr class="border-b border-gray-200 text-gray-500">
        <th class="py-2 pr-4 font-medium">Reference</th>
        <th class="py-2 pr-4 font-medium">Warehouse</th>
        <th class="py-2 pr-4 font-medium">Doc Date</th>
        <th class="py-2 pr-4 font-medium">Status</th>
        <th class="py-2 pr-4 font-medium"></th>
      </tr>
    </thead>
    <tbody>
      <tr v-for="doc in documents" :key="doc.id" class="border-b border-gray-100">
        <td class="py-2 pr-4 font-medium text-gray-900">{{ doc.reference_number }}</td>
        <td class="py-2 pr-4 text-gray-600">{{ warehouseLabel(doc.warehouse_id) }}</td>
        <td class="py-2 pr-4 text-gray-600">{{ doc.doc_date }}</td>
        <td class="py-2 pr-4"><StatusBadge :status="doc.status" /></td>
        <td class="py-2 pr-4">
          <NuxtLink :to="`/inventory/${type}/${doc.id}`" class="text-blue-600 hover:underline">
            View
          </NuxtLink>
        </td>
      </tr>
      <tr v-if="documents.length === 0">
        <td colspan="5" class="py-6 text-center text-gray-400">No documents found.</td>
      </tr>
    </tbody>
  </table>
</template>
