<script setup lang="ts">
import { onMounted, shallowRef, watch, onScopeDispose } from 'vue'
import {
  Alert,
  Button,
  Drawer,
  Space,
  Table,
  Tag,
  message,
} from 'ant-design-vue'
import {
  listCloudSchedules,
  deleteCloudSchedule,
  listCloudScheduleRuns,
  scheduleResultLabels,
  cloudJobLabels,
  type CloudAccount,
  type CloudSchedule,
  type CloudScheduleRun,
} from '../../api/cloud'
import { useRemoteList } from '../../composables/useRemoteList'
import { confirmDeletion } from '../deletion'
import CloudScheduleForm from './CloudScheduleForm.vue'
defineProps<{ accounts: CloudAccount[]; canManage: boolean; canRun: boolean }>()
const { items, pending, error, reload } = useRemoteList(
  async (signal) => (await listCloudSchedules(signal)).items,
)
const editor = shallowRef(false),
  record = shallowRef<CloudSchedule | null>(null),
  history = shallowRef<CloudSchedule | null>(null),
  runs = shallowRef<CloudScheduleRun[]>([]),
  runsPending = shallowRef(false),
  runsError = shallowRef('')
let active: AbortController | undefined
onMounted(reload)
onScopeDispose(() => active?.abort())
watch(history, async (row) => {
  active?.abort()
  runs.value = []
  runsError.value = ''
  if (!row) return
  const controller = new AbortController()
  active = controller
  runsPending.value = true
  try {
    const result = await listCloudScheduleRuns(row.id, controller.signal)
    if (!controller.signal.aborted) runs.value = result.items
  } catch (cause) {
    if (!controller.signal.aborted)
      runsError.value = cause instanceof Error ? cause.message : '记录加载失败'
  } finally {
    if (!controller.signal.aborted) runsPending.value = false
  }
})
function edit(row: CloudSchedule | null) {
  record.value = row
  editor.value = true
}
function remove(row: CloudSchedule) {
  confirmDeletion(
    row.name,
    '停止未来调度，已有同步任务、差异及历史记录保留。',
    () => deleteCloudSchedule(row),
    reload,
  )
}
function date(value: string | null, timezone: string) {
  if (!value) return '—'
  try {
    return new Intl.DateTimeFormat('zh-CN', {
      timeZone: timezone,
      year: 'numeric',
      month: '2-digit',
      day: '2-digit',
      hour: '2-digit',
      minute: '2-digit',
      second: '2-digit',
      hour12: false,
    }).format(new Date(value))
  } catch {
    return value
  }
}
async function refreshed() {
  await reload()
  message.success('定时计划已刷新')
}
const columns = [
  { title: '名称', dataIndex: 'name' },
  { title: '账号', dataIndex: 'account_name' },
  { title: '类型', dataIndex: 'type_code' },
  { title: 'Cron', dataIndex: 'cron_expression' },
  { title: '时区', dataIndex: 'timezone' },
  { title: '执行身份', dataIndex: 'actor_name' },
  { title: '状态', key: 'enabled' },
  { title: '下次执行', key: 'next' },
  { title: '上次触发', key: 'last' },
  { title: '上次结果', key: 'result' },
  { title: '操作', key: 'actions', width: 210 },
]
const runColumns = [
  { title: '计划时间', key: 'scheduled' },
  { title: '实际触发', key: 'triggered' },
  { title: '调度结果', key: 'result' },
  { title: '任务 ID', dataIndex: 'job_id' },
  { title: '任务状态', key: 'job_status' },
]
</script>
<template>
  <section class="surface table-surface">
    <div class="table-toolbar">
      <span>定时同步计划 · 最多 500 条</span
      ><Space
        ><Button @click="refreshed">刷新计划</Button
        ><Button v-if="canManage" type="primary" @click="edit(null)"
          >新增定时任务</Button
        ></Space
      >
    </div>
    <Alert
      type="info"
      message="自动拉取并生成差异，入库仍需确认。同账号、同类型只保留一个计划；存在运行中或待确认任务时，本轮跳过并记录原因。下次执行时间按各计划时区展示。"
      class="form-alert"
    />
    <Alert v-if="error" :message="error" type="error" />
    <Table
      :columns="columns"
      :data-source="items"
      :loading="pending"
      row-key="id"
      :scroll="{ x: 1800 }"
    >
      <template #bodyCell="{ column, record: row }">
        <Tag v-if="column.key === 'enabled'">{{
          row.enabled ? '启用' : '停用'
        }}</Tag>
        <span v-if="column.key === 'next'">{{
          date(row.next_run_at, row.timezone)
        }}</span>
        <span v-if="column.key === 'last'">{{
          date(row.last_triggered_at, row.timezone)
        }}</span>
        <span v-if="column.key === 'result'">{{
          scheduleResultLabels[row.last_result] ?? (row.last_result || '—')
        }}</span>
        <Space v-if="column.key === 'actions'"
          ><Button type="link" @click="history = row as CloudSchedule"
            >执行记录</Button
          ><Button
            v-if="canManage"
            type="link"
            @click="edit(row as CloudSchedule)"
            >编辑 / 启停</Button
          ><Button
            v-if="canManage"
            type="link"
            danger
            @click="remove(row as CloudSchedule)"
            >删除</Button
          ></Space
        >
      </template>
    </Table>
    <CloudScheduleForm
      :open="editor"
      :record="record"
      :accounts="accounts"
      :can-run="canRun"
      @close="editor = false"
      @saved="reload"
    />
    <Drawer
      :open="!!history"
      :title="`${history?.name ?? ''} · 最近触发记录`"
      :width="1000"
      @close="history = null"
    >
      <p class="muted">
        保留最近 90 天记录，最多展示 100
        条。任务创建后可在下方同步任务列表查看差异与取消；调度成功不代表云端拉取成功。
      </p>
      <Alert v-if="runsError" :message="runsError" type="error" />
      <Table
        :columns="runColumns"
        :data-source="runs"
        :loading="runsPending"
        row-key="id"
        :pagination="false"
        :scroll="{ x: 900 }"
      >
        <template #bodyCell="{ column, record: run }">
          <span v-if="column.key === 'scheduled'">{{
            date(run.scheduled_for, history?.timezone ?? 'Asia/Shanghai')
          }}</span>
          <span v-if="column.key === 'triggered'">{{
            date(run.triggered_at, history?.timezone ?? 'Asia/Shanghai')
          }}</span>
          <span v-if="column.key === 'result'">{{
            scheduleResultLabels[run.result] ?? run.result
          }}</span>
          <Tag v-if="column.key === 'job_status'">{{
            cloudJobLabels[run.job_status] ?? (run.job_status || '—')
          }}</Tag>
        </template>
      </Table>
    </Drawer>
  </section>
</template>
