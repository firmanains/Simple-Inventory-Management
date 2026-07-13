<script setup lang="ts">
import { warehouseService } from '~/services/warehouse.service'

const { data: warehousesData } = await useAsyncData('warehouses', () => warehouseService.list())
const warehouses = computed(() => warehousesData.value ?? [])

const { filter, documents, lastPage, loading, error } = useInventoryOutList()
</script>

<template>
  <div class="mx-auto max-w-5xl p-6">
    <div class="flex items-center justify-between">
      <h1 class="text-xl font-semibold text-gray-900">Inventory Out</h1>
      <NuxtLink to="/inventory/out/create" class="rounded-md bg-blue-600 px-3 py-1.5 text-sm text-white hover:bg-blue-700">
        + Create
      </NuxtLink>
    </div>

    <div class="mt-4">
      <DocumentFilterBar v-model="filter" :warehouses="warehouses" />
    </div>

    <p v-if="loading" class="mt-4 text-sm text-gray-500">Loading...</p>
    <p v-else-if="error" class="mt-4 text-sm text-red-600">{{ error }}</p>
    <div v-else class="mt-4 overflow-x-auto">
      <DocumentListTable type="out" :documents="documents" :warehouses="warehouses" />
    </div>

    <div class="mt-4">
      <PaginationControls :page="filter.page ?? 1" :last-page="lastPage" @update:page="(p) => (filter.page = p)" />
    </div>
  </div>
</template>
