<script setup lang="ts">
import type { Item, Warehouse, InventoryInInput, InventoryOutInput } from '~/types/inventory'

const props = defineProps<{ type: 'in' | 'out'; items: Item[]; warehouses: Warehouse[] }>()
const emit = defineEmits<{ submit: [payload: InventoryInInput | InventoryOutInput] }>()

interface LineDraft {
  item_id: string
  quantity: number
  unit_cost: number
}

const referenceNumber = ref('')
const warehouseId = ref('')
const docDate = ref('')
const note = ref('')
const lines = ref<LineDraft[]>([{ item_id: '', quantity: 1, unit_cost: 0 }])

function addLine() {
  lines.value.push({ item_id: '', quantity: 1, unit_cost: 0 })
}
function removeLine(index: number) {
  lines.value.splice(index, 1)
}

function handleSubmit() {
  const basePayload = {
    reference_number: referenceNumber.value,
    warehouse_id: warehouseId.value,
    doc_date: docDate.value,
    note: note.value || undefined,
  }
  if (props.type === 'in') {
    emit('submit', {
      ...basePayload,
      lines: lines.value.map((l) => ({ item_id: l.item_id, quantity: l.quantity, unit_cost: l.unit_cost })),
    } satisfies InventoryInInput)
  } else {
    emit('submit', {
      ...basePayload,
      lines: lines.value.map((l) => ({ item_id: l.item_id, quantity: l.quantity })),
    } satisfies InventoryOutInput)
  }
}
</script>

<template>
  <form class="flex flex-col gap-4" @submit.prevent="handleSubmit">
    <div class="grid grid-cols-1 gap-4 sm:grid-cols-2">
      <label class="flex flex-col text-sm text-gray-600">
        Reference Number
        <input v-model="referenceNumber" required type="text" class="mt-1 rounded-md border border-gray-300 px-2 py-1.5 text-sm">
      </label>
      <label class="flex flex-col text-sm text-gray-600">
        Warehouse
        <select v-model="warehouseId" required class="mt-1 rounded-md border border-gray-300 px-2 py-1.5 text-sm">
          <option value="" disabled>Select warehouse</option>
          <option v-for="w in warehouses" :key="w.id" :value="w.id">{{ w.code }} — {{ w.name }}</option>
        </select>
      </label>
      <label class="flex flex-col text-sm text-gray-600">
        Doc Date
        <input v-model="docDate" required type="date" class="mt-1 rounded-md border border-gray-300 px-2 py-1.5 text-sm">
      </label>
      <label class="flex flex-col text-sm text-gray-600 sm:col-span-2">
        Note
        <textarea v-model="note" rows="2" class="mt-1 rounded-md border border-gray-300 px-2 py-1.5 text-sm" />
      </label>
    </div>

    <div>
      <div class="flex items-center justify-between">
        <h3 class="text-sm font-medium text-gray-700">Line Items</h3>
        <button type="button" class="text-sm text-blue-600 hover:underline" @click="addLine">+ Add line</button>
      </div>
      <table class="mt-2 w-full text-left text-sm">
        <thead>
          <tr class="text-gray-500">
            <th class="py-1 pr-2 font-medium">Item</th>
            <th class="py-1 pr-2 font-medium">Quantity</th>
            <th v-if="type === 'in'" class="py-1 pr-2 font-medium">Unit Cost</th>
            <th class="py-1 pr-2" />
          </tr>
        </thead>
        <tbody>
          <tr v-for="(line, index) in lines" :key="index">
            <td class="py-1 pr-2">
              <select v-model="line.item_id" required class="rounded-md border border-gray-300 px-2 py-1 text-sm">
                <option value="" disabled>Select item</option>
                <option v-for="it in items" :key="it.id" :value="it.id">{{ it.sku }} — {{ it.name }}</option>
              </select>
            </td>
            <td class="py-1 pr-2">
              <input v-model.number="line.quantity" required type="number" min="1" class="w-24 rounded-md border border-gray-300 px-2 py-1 text-sm">
            </td>
            <td v-if="type === 'in'" class="py-1 pr-2">
              <input v-model.number="line.unit_cost" required type="number" min="0" step="0.01" class="w-28 rounded-md border border-gray-300 px-2 py-1 text-sm">
            </td>
            <td class="py-1 pr-2">
              <button type="button" class="text-red-600 hover:underline disabled:opacity-40" :disabled="lines.length <= 1" @click="removeLine(index)">
                Remove
              </button>
            </td>
          </tr>
        </tbody>
      </table>
    </div>

    <div>
      <button type="submit" class="rounded-md bg-blue-600 px-4 py-2 text-sm text-white hover:bg-blue-700">
        Create
      </button>
    </div>
  </form>
</template>
