<script setup lang="ts">
import type { Allocation } from '~/types/inventory'

defineProps<{ allocations: Allocation[] }>()
</script>

<template>
  <table class="w-full text-left text-xs">
    <thead>
      <tr class="text-gray-500">
        <th class="py-1 pr-2 font-medium">Batch Received At</th>
        <th class="py-1 pr-2 font-medium">Unit Cost</th>
        <th class="py-1 pr-2 font-medium">Qty Taken</th>
        <th class="py-1 pr-2 font-medium">Released</th>
      </tr>
    </thead>
    <tbody>
      <tr v-for="alloc in allocations" :key="alloc.batch_id + alloc.batch_received_at" class="border-t border-gray-100">
        <td class="py-1 pr-2 text-gray-900">{{ alloc.batch_received_at }}</td>
        <td class="py-1 pr-2 text-gray-600">{{ alloc.batch_unit_cost }}</td>
        <td class="py-1 pr-2 text-gray-600">{{ alloc.quantity }}</td>
        <td class="py-1 pr-2 text-gray-600">{{ alloc.released_at ?? '—' }}</td>
      </tr>
      <tr v-if="allocations.length === 0">
        <td colspan="4" class="py-2 text-center text-gray-400">No allocations yet.</td>
      </tr>
    </tbody>
  </table>
</template>
