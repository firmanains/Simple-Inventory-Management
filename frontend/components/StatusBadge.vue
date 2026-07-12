<script setup lang="ts">
import type { DocumentStatus } from '~/types/inventory'

defineProps<{ status: DocumentStatus }>()

const classesByStatus: Record<DocumentStatus, string> = {
  draft: 'bg-gray-200 text-gray-700',
  posted: 'bg-green-100 text-green-700',
  cancelled: 'bg-red-100 text-red-700',
}
</script>

<template>
  <span
    class="inline-block rounded-full px-2.5 py-0.5 text-xs font-medium capitalize"
    :class="classesByStatus[status]"
  >
    {{ status }}
  </span>
</template>
