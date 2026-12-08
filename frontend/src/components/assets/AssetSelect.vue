<script setup lang="ts">
import { computed, shallowRef, watch } from 'vue'
import { Select } from 'ant-design-vue'
import { listAssets, type Asset } from '../../api/cmdb'
import { useRemoteList } from '../../composables/useRemoteList'
const props = defineProps<{
  value: string[]
  multiple?: boolean
  departmentId?: string
}>()
const emit = defineEmits<{ 'update:value': [value: string[]] }>()
const search = shallowRef('')
// Keep selected IDs visible even when the search result changes.
const known = shallowRef<Asset[]>([])
const source = useRemoteList<Asset>(
  async (signal) =>
    (
      await listAssets(
        new URLSearchParams({ page: '1', page_size: '100', q: search.value }),
        signal,
      )
    ).items,
)
watch(
  search,
  (_, __, cleanup) => {
    const timer = setTimeout(source.reload, 200)
    cleanup(() => clearTimeout(timer))
  },
  { immediate: true },
)
watch(source.items, (rows) => {
  known.value = [
    ...new Map([...known.value, ...rows].map((row) => [row.id, row])).values(),
  ].slice(-300)
})
const options = computed(() => {
  const values = new Map(
    [...known.value, ...source.items.value]
      .filter(
        (row) =>
          !props.departmentId || row.department_id === props.departmentId,
      )
      .map((row) => [
        row.id,
        {
          value: row.id,
          label: `${row.name}（${row.code}）${row.cloud_account_name ? ` · ${row.cloud_account_name}` : ''}`,
        },
      ]),
  )
  for (const id of props.value)
    if (!values.has(id)) values.set(id, { value: id, label: id })
  return [...values.values()]
})
function change(value: unknown) {
  emit(
    'update:value',
    typeof value === 'string'
      ? [value]
      : Array.isArray(value)
        ? value.filter((v): v is string => typeof v === 'string')
        : [],
  )
}
</script>
<template>
  <Select
    :value="multiple ? value : value[0]"
    :mode="multiple ? 'multiple' : undefined"
    :options="options"
    :loading="source.pending.value"
    show-search
    allow-clear
    :filter-option="false"
    placeholder="搜索资产名称或编码"
    @search="search = $event"
    @change="change"
  />
</template>
