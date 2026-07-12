<script setup lang="ts">
import type { DocumentFilter, Warehouse } from '~/types/inventory'

defineProps<{ warehouses: Warehouse[] }>()

const filter = defineModel<DocumentFilter>({ required: true })

function onStatusChange(e: Event) {
  const value = (e.target as HTMLSelectElement).value
  filter.value = { ...filter.value, status: value ? (value as DocumentFilter['status']) : undefined, page: 1 }
}

function onWarehouseChange(e: Event) {
  const value = (e.target as HTMLSelectElement).value
  filter.value = { ...filter.value, warehouse_id: value || undefined, page: 1 }
}

function onDateFromChange(e: Event) {
  const value = (e.target as HTMLInputElement).value
  filter.value = { ...filter.value, date_from: value || undefined, page: 1 }
}

function onDateToChange(e: Event) {
  const value = (e.target as HTMLInputElement).value
  filter.value = { ...filter.value, date_to: value || undefined, page: 1 }
}
</script>

<template>
  <div class="flex flex-wrap items-end gap-3">
    <label class="flex flex-col text-sm text-gray-600">
      Status
      <select
        class="mt-1 rounded-md border border-gray-300 px-2 py-1.5 text-sm"
        :value="filter.status ?? ''"
        @change="onStatusChange"
      >
        <option value="">All</option>
        <option value="draft">Draft</option>
        <option value="posted">Posted</option>
        <option value="cancelled">Cancelled</option>
      </select>
    </label>

    <label class="flex flex-col text-sm text-gray-600">
      Warehouse
      <select
        class="mt-1 rounded-md border border-gray-300 px-2 py-1.5 text-sm"
        :value="filter.warehouse_id ?? ''"
        @change="onWarehouseChange"
      >
        <option value="">All</option>
        <option v-for="w in warehouses" :key="w.id" :value="w.id">{{ w.code }} — {{ w.name }}</option>
      </select>
    </label>

    <label class="flex flex-col text-sm text-gray-600">
      From
      <input
        type="date"
        class="mt-1 rounded-md border border-gray-300 px-2 py-1.5 text-sm"
        :value="filter.date_from ?? ''"
        @change="onDateFromChange"
      >
    </label>

    <label class="flex flex-col text-sm text-gray-600">
      To
      <input
        type="date"
        class="mt-1 rounded-md border border-gray-300 px-2 py-1.5 text-sm"
        :value="filter.date_to ?? ''"
        @change="onDateToChange"
      >
    </label>
  </div>
</template>
