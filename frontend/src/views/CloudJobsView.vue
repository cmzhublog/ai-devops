<script setup lang="ts">
import CloudSchedulesPanel from '../components/cloud/CloudSchedulesPanel.vue'
import { onMounted, onScopeDispose, shallowRef, watch } from 'vue'
import {
  Alert,
  Button,
  Checkbox,
  Drawer,
  Modal,
  Select,
  Space,
  Table,
  Tag,
  message,
} from 'ant-design-vue'
import {
  listCloudJobs,
  listCloudAccounts,
  enqueueCloudJob,
  getCloudPreview,
  applyCloudDiffs,
  cancelCloudJob,
  cloudJobLabels,
  cloudErrors,
  type CloudJob,
  type CloudAccount,
  type CloudPreview,
} from '../api/cloud'
import { useRemoteList } from '../composables/useRemoteList'
import { confirmDeletion } from '../components/deletion'
const props = defineProps<{ capabilities: string[] }>()
const can = (action: string) =>
  props.capabilities.includes(`cloud.sync.${action}`)
const { items, pending, error, reload } = useRemoteList<CloudJob>(
  async (signal) => (await listCloudJobs(signal)).items,
)
const accounts = shallowRef<CloudAccount[]>([]),
  open = shallowRef(false),
  account = shallowRef(''),
  type = shallowRef('ecs'),
  saving = shallowRef(false),
  selectedJob = shallowRef<CloudJob | null>(null),
  preview = shallowRef<CloudPreview | null>(null),
  previewPending = shallowRef(false),
  previewError = shallowRef(''),
  selected = shallowRef<string[]>([]),
  page = shallowRef(1)
const controller = new AbortController()
onScopeDispose(() => controller.abort())
let previewController: AbortController | undefined
onScopeDispose(() => previewController?.abort())
onMounted(async () => {
  await reload()
  if (!can('run') && !props.capabilities.includes('cloud.schedule.manage'))
    return
  try {
    accounts.value = (await listCloudAccounts(controller.signal)).items
  } catch (cause) {
    if (!controller.signal.aborted)
      message.error(cause instanceof Error ? cause.message : '账号加载失败')
  }
})
async function enqueue() {
  saving.value = true
  try {
    await enqueueCloudJob(account.value, type.value)
    open.value = false
    message.success('只读同步任务已持久化，worker 将按分页执行')
    await reload()
  } catch (cause) {
    message.error(cause instanceof Error ? cause.message : '启动失败')
  } finally {
    saving.value = false
  }
}
function view(job: CloudJob) {
  selectedJob.value = job
  page.value = 1
  void loadPreview()
}
async function loadPreview() {
  previewController?.abort()
  const job = selectedJob.value
  if (!job) return
  const current = new AbortController()
  previewController = current
  previewPending.value = true
  previewError.value = ''
  selected.value = []
  try {
    const result = await getCloudPreview(job.id, page.value, current.signal)
    if (!current.signal.aborted) preview.value = result
  } catch (cause) {
    if (!current.signal.aborted)
      previewError.value = cause instanceof Error ? cause.message : '预览失败'
  } finally {
    if (!current.signal.aborted) previewPending.value = false
  }
}
watch(page, loadPreview)
function toggle(id: string) {
  if (selected.value.includes(id))
    selected.value = selected.value.filter((value) => value !== id)
  else if (selected.value.length < 20) selected.value = [...selected.value, id]
  else message.warning('单批最多确认 20 条差异')
}
async function apply() {
  const job = selectedJob.value
  if (!job) return
  saving.value = true
  try {
    await applyCloudDiffs(job.id, job.version, selected.value)
    message.success('选中差异已入库，业务字段保持原值')
    await reload()
    selectedJob.value = items.value.find((row) => row.id === job.id) ?? null
    await loadPreview()
  } catch (cause) {
    previewError.value = cause instanceof Error ? cause.message : '应用失败'
  } finally {
    saving.value = false
  }
}
function cancel(job: CloudJob) {
  confirmDeletion(
    job.name,
    '取消后旧租约结果不再写入，已有 CMDB 资产和已应用差异保留。',
    () => cancelCloudJob(job),
    reload,
  )
}
const columns = [
  { title: '账号', dataIndex: 'name' },
  { title: '来源计划（空为手动）', dataIndex: 'schedule_name' },
  { title: '资源类型', dataIndex: 'type_code' },
  { title: '状态', key: 'status' },
  { title: '分页', dataIndex: 'page' },
  { title: '当前页尝试', dataIndex: 'attempts' },
  { title: '错误', key: 'error' },
  { title: '操作', key: 'actions' },
]
const diffColumns = [
  { title: '选择', key: 'select', width: 65 },
  { title: '外部 ID', dataIndex: 'external_id' },
  { title: '名称', dataIndex: 'name' },
  { title: '变化', dataIndex: 'action' },
  { title: '状态', dataIndex: 'state' },
  { title: '技术属性', key: 'attributes' },
]
function closePreview() {
  selectedJob.value = null
  previewController?.abort()
}
</script>
<template>
  <section>
    <div class="page-heading">
      <div>
        <p class="section-context">阿里云集成</p>
        <h1>云同步与差异</h1>
        <p class="muted">
          只读拉取后预览确认，按资源身份匹配，保留人工登记的业务字段。
        </p>
      </div>
      <Button v-if="can('run')" type="primary" @click="open = true"
        >启动同步</Button
      >
    </div>
    <CloudSchedulesPanel
      :accounts="accounts"
      :can-manage="capabilities.includes('cloud.schedule.manage')"
      :can-run="can('run')"
    />
    <Alert v-if="error" :message="error" type="error" />
    <div class="surface table-surface">
      <div class="table-toolbar">
        <span>最近 100 个任务 · 手动刷新查看 worker 进度</span
        ><Button @click="reload">刷新</Button>
      </div>
      <Table
        :columns="columns"
        :data-source="items"
        :loading="pending"
        row-key="id"
        :scroll="{ x: 1000 }"
        ><template #bodyCell="{ column, record }"
          ><Tag v-if="column.key === 'status'">{{
            cloudJobLabels[record.status] ?? record.status
          }}</Tag
          ><span v-if="column.key === 'error'">{{
            cloudErrors[record.error_code] ?? record.error_code
          }}</span
          ><Space v-if="column.key === 'actions'"
            ><Button
              v-if="['PREVIEW', 'APPLIED'].includes(record.status)"
              type="link"
              @click="view(record as CloudJob)"
              >查看差异</Button
            ><Button
              v-if="
                can('run') && !['APPLIED', 'CANCELLED'].includes(record.status)
              "
              type="link"
              danger
              @click="cancel(record as CloudJob)"
              >取消 / 放弃预览</Button
            ></Space
          ></template
        ></Table
      >
    </div>
    <Modal
      :open="open"
      title="启动阿里云只读同步"
      :confirm-loading="saving"
      :mask-closable="false"
      @cancel="open = false"
      @ok="enqueue"
      ><p>
        同一账号和类型在完成或放弃当前预览前不能启动新任务。首次同步需要有效项目归属与
        worker 可用的 AK/SK 凭据。
      </p>
      <Select
        v-model:value="account"
        placeholder="选择云账号"
        :options="
          accounts
            .filter((a) => a.enabled)
            .map((a) => ({ value: a.id, label: `${a.name} · ${a.region}` }))
        "
        style="width: 100%; margin-bottom: 20px" /><Select
        v-model:value="type"
        :options="[
          { value: 'ecs', label: 'ECS 云服务器' },
          { value: 'rds', label: 'RDS 云数据库' },
        ]"
        style="width: 100%"
    /></Modal>
    <Drawer
      :open="!!selectedJob"
      title="同步差异预览"
      :width="1000"
      @close="closePreview"
      ><Alert
        v-if="previewError"
        :message="previewError"
        type="error"
        class="form-alert"
      /><Alert
        type="info"
        message="每页 100 条，单批最多确认 20 条；若资产版本已变更，整批拒绝。缺失仅累计完整成功轮次，三轮后需人工核验，不会自动退役或销毁。"
        class="form-alert"
      /><Space class="form-alert"
        ><Button :disabled="page <= 1" @click="page--">上一页</Button
        ><span>第 {{ page }} 页</span
        ><Button
          :disabled="!preview || preview.items.length < 100"
          @click="page++"
          >下一页</Button
        ><Button @click="loadPreview">刷新预览</Button
        ><Button
          v-if="can('apply') && selectedJob?.status === 'PREVIEW'"
          type="primary"
          :loading="saving"
          :disabled="!selected.length"
          @click="apply"
          >确认入库 {{ selected.length }} 条</Button
        ></Space
      ><Table
        :columns="diffColumns"
        :data-source="preview?.items ?? []"
        :loading="previewPending"
        row-key="id"
        :pagination="false"
        :scroll="{ x: 900 }"
        ><template #bodyCell="{ column, record }"
          ><Checkbox
            v-if="column.key === 'select'"
            :checked="selected.includes(record.id)"
            :disabled="record.state !== 'PENDING' || saving"
            @change="toggle(record.id)"
          />
          <details v-if="column.key === 'attributes'">
            <summary>查看提议值</summary>
            <pre class="json-preview">{{
              JSON.stringify(record.attributes, null, 2)
            }}</pre>
          </details></template
        ></Table
      >
      <h3>当前账号缺失资源质量</h3>
      <p v-for="missing in preview?.missing ?? []" :key="missing.asset_id">
        {{ missing.name }} · {{ missing.external_id }} · 连续
        {{ missing.missing_rounds }} 轮未发现
        <Tag v-if="missing.missing_rounds >= 3" color="orange">待人工核验</Tag>
      </p></Drawer
    >
  </section>
</template>
