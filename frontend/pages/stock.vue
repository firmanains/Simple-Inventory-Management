<script setup lang="ts">
import { rowKey } from '~/composables/useStockDashboard'

const { warehouseFilter, warehouses, rows, loading, error, highlighted, status } = useStockDashboard()

const statusLabel: Record<string, string> = {
  connecting: 'Connecting…',
  connected: 'Connected',
  reconnecting: 'Reconnecting…',
  disconnected: 'Disconnected',
}
const statusClass: Record<string, string> = {
  connecting: 'bg-gray-100 text-gray-600',
  connected: 'bg-green-100 text-green-700',
  reconnecting: 'bg-amber-100 text-amber-700',
  disconnected: 'bg-red-100 text-red-700',
}
</script>

<template>
  <div class="mx-auto max-w-4xl p-6">
    <div class="flex items-center justify-between">
      <h1 class="text-xl font-semibold text-gray-900">Stock Dashboard</h1>
      <span
        data-testid="connection-indicator"
        class="inline-flex items-center gap-1.5 rounded-full px-2.5 py-0.5 text-xs font-medium"
        :class="statusClass[status]"
      >
        <span class="h-1.5 w-1.5 rounded-full bg-current" />
        {{ statusLabel[status] }}
      </span>
    </div>

    <div class="mt-4">
      <label class="flex max-w-xs flex-col text-sm text-gray-600">
        Warehouse
        <select v-model="warehouseFilter" class="mt-1 rounded-md border border-gray-300 px-2 py-1.5 text-sm">
          <option value="">All warehouses</option>
          <option v-for="w in warehouses" :key="w.id" :value="w.id">{{ w.code }} — {{ w.name }}</option>
        </select>
      </label>
    </div>

    <p v-if="loading" class="mt-4 text-sm text-gray-500">Loading...</p>
    <p v-else-if="error" class="mt-4 text-sm text-red-600">{{ error }}</p>

    <div v-else class="mt-4 overflow-x-auto">
      <table class="w-full min-w-max border-collapse text-left text-sm">
        <thead>
          <tr class="border-b border-gray-200 text-gray-500">
            <th class="py-2 pr-4 font-medium">SKU</th>
            <th class="py-2 pr-4 font-medium">Item</th>
            <th class="py-2 pr-4 font-medium">Warehouse</th>
            <th class="py-2 pr-4 font-medium">Qty</th>
          </tr>
        </thead>
        <tbody>
          <tr
            v-for="row in rows"
            :key="rowKey(row.item.id, row.warehouse.id)"
            class="border-b border-gray-100 transition-colors duration-1000"
            :class="highlighted[rowKey(row.item.id, row.warehouse.id)] ? 'bg-yellow-100' : ''"
          >
            <td class="py-2 pr-4 font-medium text-gray-900">{{ row.item.sku }}</td>
            <td class="py-2 pr-4 text-gray-600">{{ row.item.name }}</td>
            <td class="py-2 pr-4 text-gray-600">{{ row.warehouse.code }}</td>
            <td class="py-2 pr-4 text-gray-900">{{ row.qty }}</td>
          </tr>
          <tr v-if="rows.length === 0">
            <td colspan="4" class="py-6 text-center text-gray-400">No stock found.</td>
          </tr>
        </tbody>
      </table>
    </div>
  </div>
</template>
