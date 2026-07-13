<script setup lang="ts">
import { itemService } from '~/services/item.service'

const route = useRoute()
const id = route.params.id as string

const { data: itemsData } = await useAsyncData('items', () => itemService.list())
const itemByID = computed(() => new Map((itemsData.value ?? []).map((it) => [it.id, it])))
function itemLabel(itemId: string): string {
  const it = itemByID.value.get(itemId)
  return it ? `${it.sku} — ${it.name}` : itemId
}

const { document, loading, error, actionPending, actionError, post, cancel } = useInventoryOutDetail(id)

const showPostConfirm = ref(false)
const showCancelConfirm = ref(false)

async function confirmPost() {
  showPostConfirm.value = false
  await post()
}
async function confirmCancel() {
  showCancelConfirm.value = false
  await cancel()
}
</script>

<template>
  <div class="mx-auto max-w-3xl p-6">
    <NuxtLink to="/inventory/out" class="text-sm text-blue-600 hover:underline">&larr; Back to list</NuxtLink>

    <p v-if="loading" class="mt-4 text-sm text-gray-500">Loading...</p>
    <p v-else-if="error" class="mt-4 text-sm text-red-600">{{ error }}</p>

    <template v-else-if="document">
      <div class="mt-4 flex items-center justify-between">
        <h1 class="text-xl font-semibold text-gray-900">{{ document.reference_number }}</h1>
        <StatusBadge :status="document.status" />
      </div>

      <p v-if="actionError" class="mt-2 text-sm text-red-600">{{ actionError }}</p>

      <dl class="mt-4 grid grid-cols-2 gap-x-4 gap-y-2 text-sm">
        <dt class="text-gray-500">Doc Date</dt>
        <dd class="text-gray-900">{{ document.doc_date }}</dd>
        <dt class="text-gray-500">Note</dt>
        <dd class="text-gray-900">{{ document.note || '—' }}</dd>
      </dl>

      <div class="mt-6 flex flex-col gap-4">
        <div v-for="line in document.lines" :key="line.id" class="rounded-md border border-gray-200 p-3">
          <div class="flex items-center justify-between text-sm">
            <span class="font-medium text-gray-900">{{ itemLabel(line.item_id) }}</span>
            <span class="text-gray-600">Qty {{ line.quantity }}</span>
          </div>
          <div class="mt-2">
            <p class="text-xs font-medium text-gray-500">FIFO Allocation</p>
            <div class="mt-1 overflow-x-auto">
              <FifoAllocationTable :allocations="line.allocations" />
            </div>
          </div>
        </div>
      </div>

      <div v-if="document.status === 'draft'" class="mt-6 flex gap-2">
        <button
          type="button"
          class="rounded-md bg-green-600 px-3 py-1.5 text-sm text-white hover:bg-green-700 disabled:opacity-40"
          :disabled="actionPending"
          @click="showPostConfirm = true"
        >
          Post
        </button>
      </div>
      <div v-if="document.status === 'posted'" class="mt-6 flex gap-2">
        <button
          type="button"
          class="rounded-md bg-red-600 px-3 py-1.5 text-sm text-white hover:bg-red-700 disabled:opacity-40"
          :disabled="actionPending"
          @click="showCancelConfirm = true"
        >
          Cancel
        </button>
      </div>
    </template>

    <ConfirmDialog
      :open="showPostConfirm"
      title="Post this document?"
      message="Posting consumes stock via FIFO from the oldest batches available."
      confirm-label="Post"
      @confirm="confirmPost"
      @cancel="showPostConfirm = false"
    />
    <ConfirmDialog
      :open="showCancelConfirm"
      title="Cancel this document?"
      message="Cancelling releases all allocations back to their origin batches."
      confirm-label="Cancel document"
      @confirm="confirmCancel"
      @cancel="showCancelConfirm = false"
    />
  </div>
</template>
