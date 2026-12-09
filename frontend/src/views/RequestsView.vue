<script setup lang="ts">
import { shallowRef, watch } from 'vue'
import { useRoute } from 'vue-router'
import {
  Alert,
  Button,
  RadioGroup,
  RadioButton,
  Space,
  Table,
  Tag,
} from 'ant-design-vue'
import {
  listRequests,
  stateLabels,
  type WorkflowRequest,
} from '../api/workflow'
import type { User } from '../api/identity'
import { useRemoteList } from '../composables/useRemoteList'
import RequestFormDialog from '../components/RequestFormDialog.vue'
import RequestDetails from '../components/RequestDetails.vue'
defineProps<{ user: User; capabilities: string[] }>()
const page = shallowRef(1),
  mine = shallowRef(true),
  total = shallowRef(0),
  editing = shallowRef<WorkflowRequest | null>(null),
  open = shallowRef(false),
  detail = shallowRef<string | null>(null)
const route = useRoute()
watch(
  () => route.query.id,
  (id) => {
    if (typeof id === 'string') detail.value = id
  },
  { immediate: true },
)
const { items, pending, error, reload } = useRemoteList<WorkflowRequest>(
  async (signal) => {
    const result = await listRequests(page.value, mine.value, signal)
    if (!signal.aborted) total.value = result.total
    return result.items
  },
)
watch([page, mine], reload, { immediate: true })
function edit(row: WorkflowRequest | null) {
  editing.value = row
  open.value = true
}
const columns = [
  { title: '申请单号', dataIndex: 'code' },
  { title: '标题', dataIndex: 'title' },
  { title: '申请归属', key: 'application_scope' },
  { title: '环境', dataIndex: 'environment' },
  { title: '状态', key: 'status' },
  { title: '操作', key: 'actions' },
]
</script>
<template>
  <section>
    <div class="page-heading">
      <div>
        <p class="section-context">申请与交付</p>
        <h1>申请管理</h1>
        <p class="muted">从开发申请、逐级审批，到运维交付和开发验收。</p>
      </div>
      <Button
        v-if="capabilities.includes('request.create')"
        type="primary"
        @click="edit(null)"
        >新建申请</Button
      >
    </div>
    <Alert v-if="error" :message="error" type="error" />
    <div class="surface table-surface">
      <div class="table-toolbar">
        <RadioGroup v-model:value="mine" @change="page = 1"
          ><RadioButton :value="true">我的申请</RadioButton
          ><RadioButton :value="false"
            >授权范围内全部申请</RadioButton
          ></RadioGroup
        ><Button @click="reload">刷新</Button>
      </div>
      <Table
        :columns="columns"
        :data-source="items"
        :loading="pending"
        row-key="id"
        :scroll="{ x: 900 }"
        :pagination="{
          current: page,
          pageSize: 20,
          total,
          showSizeChanger: false,
          onChange: (p: number) => (page = p),
        }"
        ><template #bodyCell="{ column, record }"
          ><Tag v-if="column.key === 'application_scope'">{{
            record.application_scope === 'personal' ? '个人申请' : '项目申请'
          }}</Tag
          ><Tag v-if="column.key === 'status'">{{
            stateLabels[record.status] ?? record.status
          }}</Tag
          ><Space v-if="column.key === 'actions'"
            ><Button type="link" @click="detail = record.id">查看 / 处理</Button
            ><Button
              v-if="
                record.applicant_id === user.id &&
                ['DRAFT', 'RETURNED'].includes(record.status) &&
                capabilities.includes('request.update')
              "
              type="link"
              @click="edit(record as WorkflowRequest)"
              >编辑</Button
            ></Space
          ></template
        ></Table
      >
    </div>
    <RequestFormDialog
      :open="open"
      :record="editing"
      @close="open = false"
      @saved="reload"
    /><RequestDetails
      :id="detail"
      :user="user"
      :capabilities="capabilities"
      @close="detail = null"
      @changed="reload"
    />
  </section>
</template>
