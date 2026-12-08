<script setup lang="ts">
import { shallowRef, watch } from 'vue'
import { Alert, Button, Table } from 'ant-design-vue'
import { listAudit, type AuditEvent } from '../api/cmdb'
import { useRemoteList } from '../composables/useRemoteList'
const page = shallowRef(1),
  total = shallowRef(0)
const { items, pending, error, reload } = useRemoteList<AuditEvent>(
  async (signal) => {
    const result = await listAudit(page.value, signal)
    if (!signal.aborted) total.value = result.total
    return result.items
  },
)
watch(page, reload, { immediate: true })
const columns = [
  { title: '时间', dataIndex: 'created_at' },
  { title: '操作', dataIndex: 'action' },
  { title: '操作者 ID', dataIndex: 'actor_id' },
  { title: '对象 ID', dataIndex: 'object_id' },
  { title: '请求 ID', dataIndex: 'request_id' },
]
</script>
<template>
  <section>
    <div class="page-heading">
      <div>
        <p class="section-context">追踪与审计</p>
        <h1>操作审计</h1>
        <p class="muted">查看组织权限、资产和业务状态变更的操作轨迹。</p>
      </div>
      <Button @click="reload">刷新</Button>
    </div>
    <Alert v-if="error" :message="error" type="error" />
    <div class="surface table-surface">
      <Table
        :columns="columns"
        :data-source="items"
        :loading="pending"
        row-key="id"
        :scroll="{ x: 1100 }"
        :pagination="{
          current: page,
          pageSize: 20,
          total,
          showSizeChanger: false,
          onChange: (p: number) => (page = p),
        }"
      />
    </div>
  </section>
</template>
