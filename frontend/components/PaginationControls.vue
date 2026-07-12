<script setup lang="ts">
const props = defineProps<{ page: number; lastPage: number }>()
const emit = defineEmits<{ 'update:page': [page: number] }>()

function prev() {
  if (props.page > 1) emit('update:page', props.page - 1)
}
function next() {
  if (props.page < props.lastPage) emit('update:page', props.page + 1)
}
</script>

<template>
  <div class="flex items-center gap-3 text-sm text-gray-600">
    <button
      type="button"
      class="rounded-md border border-gray-300 px-2.5 py-1 disabled:cursor-not-allowed disabled:opacity-40"
      :disabled="page <= 1"
      @click="prev"
    >
      Prev
    </button>
    <span>Page {{ page }} of {{ lastPage }}</span>
    <button
      type="button"
      class="rounded-md border border-gray-300 px-2.5 py-1 disabled:cursor-not-allowed disabled:opacity-40"
      :disabled="page >= lastPage"
      @click="next"
    >
      Next
    </button>
  </div>
</template>
