<script setup lang="ts">
import AssetCloudAccount from '../components/assets/AssetCloudAccount.vue'
import AssetAddressList from '../components/assets/AssetAddressList.vue'
import { onMounted, onScopeDispose, shallowRef, watch } from 'vue'
import {
  Alert,
  Button,
  InputSearch,
  Modal,
  RadioButton,
  RadioGroup,
  Select,
  Space,
  Table,
  Tag,
  Textarea,
  message,
} from 'ant-design-vue'
import {
  listAssets,
  listAssetTypes,
  listProjects,
  setAssetDeleted,
  type Asset,
  type AssetType,
  type Project,
} from '../api/cmdb'
import { listDepartments, type Department } from '../api/identity'
import { useRemoteList } from '../composables/useRemoteList'
import AssetFormDialog from '../components/assets/AssetFormDialog.vue'
import AssetDetails from '../components/assets/AssetDetails.vue'
import AssetTransferDialog from '../components/assets/AssetTransferDialog.vue'
import ResourceGrantDialog from '../components/ResourceGrantDialog.vue'
import AgentPanel from '../components/agents/AgentPanel.vue'
const agentAsset = shallowRef<Asset | null>(null)
const grantTarget = shallowRef<{
  kind: 'projects' | 'assets'
  id: string
  name: string
  ownerId?: string
  version?: number
} | null>(null)
const props = defineProps<{ capabilities: string[] }>()
const can = (action: string) =>
  props.capabilities.includes(`cmdb.asset.${action}`)
const page = shallowRef(1),
  total = shallowRef(0),
  search = shallowRef(''),
  deleted = shallowRef(false),
  typeID = shallowRef(''),
  types = shallowRef<AssetType[]>([]),
  departments = shallowRef<Department[]>([]),
  projects = shallowRef<Project[]>([])
const editor = shallowRef(false),
  editing = shallowRef<Asset | null>(null),
  detailID = shallowRef<string | null>(null),
  transfer = shallowRef(false),
  actionAsset = shallowRef<Asset | null>(null),
  reason = shallowRef(''),
  actionPending = shallowRef(false),
  actionError = shallowRef('')
const controller = new AbortController()
onScopeDispose(() => controller.abort())
const query = () =>
  new URLSearchParams({
    page: String(page.value),
    page_size: '20',
    q: search.value,
    deleted: String(deleted.value),
    type_id: typeID.value,
  })
const { items, pending, error, reload } = useRemoteList<Asset>(
  async (signal) => {
    const result = await listAssets(query(), signal)
    if (!signal.aborted) total.value = result.total
    return result.items
  },
)
watch([page, search, deleted, typeID], reload, { immediate: true })
onMounted(async () => {
  const tasks: Promise<void>[] = []
  if (props.capabilities.includes('cmdb.type.read'))
    tasks.push(
      listAssetTypes(controller.signal).then((r) => {
        types.value = r.items
      }),
    )
  if (props.capabilities.includes('iam.department.read'))
    tasks.push(
      listDepartments(controller.signal).then((r) => {
        departments.value = r.items
      }),
    )
  if (props.capabilities.includes('project.read'))
    tasks.push(
      listProjects(controller.signal).then((r) => {
        projects.value = r.items
      }),
    )
  const results = await Promise.allSettled(tasks)
  if (
    !controller.signal.aborted &&
    results.some((r) => r.status === 'rejected')
  )
    message.warning('部分表单选项未能加载，请检查权限后刷新')
})
function edit(record: Asset | null) {
  editing.value = record
  editor.value = true
}
function askAction(record: Asset) {
  actionAsset.value = record
  reason.value = ''
  actionError.value = ''
}
async function applyAction() {
  if (!actionAsset.value || !reason.value.trim()) return
  actionPending.value = true
  try {
    await setAssetDeleted(actionAsset.value, reason.value, !deleted.value)
    message.success(deleted.value ? '资产已恢复' : '资产已移入回收站')
    actionAsset.value = null
    await reload()
  } catch (cause) {
    actionError.value = cause instanceof Error ? cause.message : '操作失败'
  } finally {
    actionPending.value = false
  }
}
async function exportPage() {
  try {
    const result = await listAssets(query(), controller.signal, true)
    const blob = new Blob([JSON.stringify(result, null, 2)], {
      type: 'application/json',
    })
    const url = URL.createObjectURL(blob)
    const link = document.createElement('a')
    link.href = url
    link.download = `assets-page-${page.value}.json`
    link.click()
    URL.revokeObjectURL(url)
  } catch (cause) {
    message.error(cause instanceof Error ? cause.message : '导出失败')
  }
}
const columns = [
  { title: '资产编码', dataIndex: 'code' },
  { title: '名称', dataIndex: 'name' },
  { title: '类型', dataIndex: 'type_name' },
  { title: '云账号', key: 'cloud_account', width: 190 },
  { title: '内网 IP', key: 'private_ips', width: 180 },
  { title: '公网 IP / EIP', key: 'public_ips', width: 180 },
  { title: 'IPv6', key: 'ipv6_addresses', width: 220 },
  { title: '资源归属', key: 'ownership' },
  { title: '环境', dataIndex: 'environment' },
  { title: '状态', key: 'status' },
  { title: '操作', key: 'actions', width: 210 },
]
function searchAssets(value: string) {
  search.value = value
  page.value = 1
}
function selectType(value: unknown) {
  typeID.value = typeof value === 'string' ? value : ''
  page.value = 1
}
</script>
<template>
  <section>
    <div class="page-heading">
      <div>
        <p class="section-context">资源与配置</p>
        <h1>资产中心</h1>
        <p class="muted">统一登记资源，按类型扩展字段，保留每次变更。</p>
      </div>
      <Space
        ><Button v-if="can('import')" @click="transfer = true">导入 JSON</Button
        ><Button v-if="can('export')" @click="exportPage">导出当前页</Button
        ><Button
          v-if="can('create') && !deleted"
          type="primary"
          @click="edit(null)"
          >登记资产</Button
        ></Space
      >
    </div>
    <Alert v-if="error" :message="error" type="error" class="form-alert" />
    <section class="surface table-surface">
      <div class="table-toolbar">
        <Space wrap
          ><RadioGroup v-model:value="deleted" @change="page = 1"
            ><RadioButton :value="false">在册资产</RadioButton
            ><RadioButton :value="true">回收站</RadioButton></RadioGroup
          ><InputSearch
            placeholder="搜索名称或编码"
            allow-clear
            @search="searchAssets" /><Select
            :value="typeID || undefined"
            placeholder="全部类型"
            allow-clear
            style="width: 170px"
            :options="
              types
                .filter(
                  (v, index, all) =>
                    all.findIndex((t) => t.id === v.id) === index,
                )
                .map((t) => ({ label: t.name, value: t.id }))
            "
            @update:value="selectType" /></Space
        ><Button @click="reload">刷新</Button>
      </div>
      <Table
        :columns="columns"
        :data-source="items"
        :loading="pending"
        row-key="id"
        :pagination="{
          current: page,
          pageSize: 20,
          total,
          showSizeChanger: false,
          onChange: (p: number) => (page = p),
        }"
        :scroll="{ x: 1700 }"
        ><template #bodyCell="{ column, record }"
          ><AssetCloudAccount
            v-if="column.key === 'cloud_account'"
            :name="record.cloud_account_name"
            :code="record.cloud_account_code"
          />
          <template
            v-if="
              column.key === 'private_ips' ||
              column.key === 'public_ips' ||
              column.key === 'ipv6_addresses'
            "
          >
            <AssetAddressList
              :attributes="record.attributes"
              :fields="
                column.key === 'public_ips'
                  ? ['public_ips', 'eip_addresses']
                  : [column.key]
              "
            /> </template
          ><span v-if="column.key === 'ownership'">{{
            record.owner_id
              ? `个人 · ${record.owner_id}`
              : record.project_id
                ? (projects.find((p) => p.id === record.project_id)?.name ??
                  '项目资源')
                : '资源池'
          }}</span
          ><template v-if="column.key === 'status'"
            ><Tag>{{ record.status }}</Tag></template
          ><Space v-if="column.key === 'actions'"
            ><Button
              v-if="
                (capabilities.includes('agent.read') ||
                  capabilities.includes('agent.enroll')) &&
                ['server', 'ecs'].includes(record.type_code) &&
                !deleted
              "
              type="link"
              size="small"
              @click="agentAsset = record as Asset"
              >Agent</Button
            ><Button
              v-if="capabilities.includes('resource.access.manage')"
              type="link"
              @click="
                grantTarget = {
                  kind: record.project_id ? 'projects' : 'assets',
                  id: record.project_id || record.id,
                  name: record.project_id ? '资产所属项目' : record.name,
                  ownerId: record.owner_id,
                  version: record.version,
                }
              "
              >访问授权</Button
            ><Button type="link" size="small" @click="detailID = record.id"
              >详情</Button
            ><Button
              v-if="can('update') && !deleted"
              type="link"
              size="small"
              @click="edit(record as Asset)"
              >编辑</Button
            ><Button
              v-if="deleted ? can('restore') : can('delete')"
              type="link"
              size="small"
              :danger="!deleted"
              @click="askAction(record as Asset)"
              >{{ deleted ? '恢复' : '删除' }}</Button
            ></Space
          ></template
        ></Table
      >
    </section>
    <AgentPanel
      :asset="agentAsset"
      :capabilities="capabilities"
      @close="agentAsset = null"
    />
    <ResourceGrantDialog
      :target="grantTarget"
      @changed="reload"
      @close="grantTarget = null"
    />
    <AssetFormDialog
      :open="editor"
      :record="editing"
      :types="types"
      :departments="departments"
      :projects="projects"
      @close="editor = false"
      @saved="reload"
    /><AssetDetails
      :id="detailID"
      :relations-allowed="
        !deleted && capabilities.includes('cmdb.relation.read')
      "
      @close="detailID = null"
    /><AssetTransferDialog
      :open="transfer"
      @close="transfer = false"
      @saved="reload"
    />
    <Modal
      :open="!!actionAsset"
      :title="deleted ? '恢复资产' : '移入回收站'"
      :confirm-loading="actionPending"
      :closable="!actionPending"
      :mask-closable="false"
      @cancel="actionAsset = null"
      @ok="applyAction"
      ><p>
        {{ actionAsset?.name }}：{{
          deleted
            ? '恢复会重新校验字段、归属与唯一性。'
            : '仅逻辑删除 CMDB 记录，不操作云端资源；有效分配和依赖会阻止删除。'
        }}
      </p>
      <Alert v-if="actionError" :message="actionError" type="error" /><Textarea
        v-model:value="reason"
        placeholder="填写操作原因"
        :maxlength="500"
        aria-label="操作原因"
    /></Modal>
  </section>
</template>
