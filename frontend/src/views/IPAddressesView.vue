<script setup lang="ts">
import { inputHints } from '../validation/inputHints'
import { computed, onMounted, onScopeDispose, reactive, shallowRef } from 'vue'
import {
  Alert,
  Button,
  Form,
  FormItem,
  Input,
  Modal,
  Select,
  Space,
  Table,
  message,
} from 'ant-design-vue'
import {
  listIPs,
  saveIP,
  deleteIP,
  type IPAddress,
  type IPInput,
} from '../api/cmdb'
import { listDepartments, type Department } from '../api/identity'
import { useRemoteList } from '../composables/useRemoteList'
import { confirmDeletion } from '../components/deletion'
import AssetSelect from '../components/assets/AssetSelect.vue'
const props = defineProps<{ capabilities: string[] }>()
const can = computed(() => props.capabilities.includes('cmdb.ip.manage'))
const { items, pending, error, reload } = useRemoteList<IPAddress>(
  async (signal) => (await listIPs(signal)).items,
)
const departments = shallowRef<Department[]>([]),
  open = shallowRef(false),
  editing = shallowRef<IPAddress | null>(null),
  saving = shallowRef(false),
  formError = shallowRef('')
const form = reactive<IPInput>({
  network_space: '',
  address: '',
  department_id: '',
  asset_id: '',
  purpose: '',
})
const controller = new AbortController()
onScopeDispose(() => controller.abort())
const selected = computed({
  get: () => (form.asset_id ? [form.asset_id] : []),
  set: (ids) => {
    form.asset_id = ids[0] ?? ''
  },
})
onMounted(async () => {
  await reload()
  if (!can.value) return
  try {
    departments.value = (await listDepartments(controller.signal)).items
  } catch (cause) {
    if (!controller.signal.aborted)
      message.error(cause instanceof Error ? cause.message : '部门加载失败')
  }
})
function edit(row: IPAddress | null) {
  editing.value = row
  Object.assign(
    form,
    row
      ? {
          network_space: row.network_space,
          address: row.address,
          department_id: row.department_id,
          asset_id: row.asset_id,
          purpose: row.purpose,
          version: row.version,
        }
      : {
          network_space: '',
          address: '',
          department_id: '',
          asset_id: '',
          purpose: '',
          version: undefined,
        },
  )
  formError.value = ''
  open.value = true
}
async function save() {
  saving.value = true
  try {
    await saveIP(editing.value?.id, form)
    message.success('地址已保存')
    open.value = false
    await reload()
  } catch (cause) {
    formError.value = cause instanceof Error ? cause.message : '保存失败'
  } finally {
    saving.value = false
  }
}
function remove(row: IPAddress) {
  confirmDeletion(
    row.address,
    '已分配地址必须先编辑解除分配，方可删除。',
    () => deleteIP(row),
    reload,
  )
}
const columns = [
  { title: '网络空间', dataIndex: 'network_space' },
  { title: '地址', dataIndex: 'address' },
  { title: '用途', dataIndex: 'purpose' },
  { title: '分配资产 ID', dataIndex: 'asset_id' },
  { title: '操作', key: 'actions' },
]
</script>
<template>
  <section>
    <div class="page-heading">
      <div>
        <p class="section-context">资源与配置</p>
        <h1>IP 地址管理</h1>
        <p class="muted">
          同一网络空间内 IPv4 / IPv6 地址唯一；不同 VPC 可使用重叠私网地址。
        </p>
      </div>
      <Button v-if="can" type="primary" @click="edit(null)">登记 IP</Button>
    </div>
    <Alert v-if="error" :message="error" type="error" />
    <div class="surface table-surface">
      <div class="table-toolbar">
        <span>当前最多展示 500 个地址</span
        ><Button @click="reload">刷新</Button>
      </div>
      <Table
        :columns="columns"
        :data-source="items"
        :loading="pending"
        row-key="id"
        ><template #bodyCell="{ column, record }"
          ><Space v-if="column.key === 'actions' && can"
            ><Button type="link" @click="edit(record as IPAddress)"
              >编辑分配</Button
            ><Button type="link" danger @click="remove(record as IPAddress)"
              >删除</Button
            ></Space
          ></template
        ></Table
      >
    </div>
    <Modal
      :open="open"
      title="维护 IP 地址"
      :footer="null"
      :mask-closable="false"
      :closable="!saving"
      @cancel="open = false"
      ><Alert v-if="formError" :message="formError" type="error" /><Form
        :model="form"
        layout="vertical"
        @finish="save"
        ><FormItem
          label="网络空间 / VPC"
          name="network_space"
          :rules="[{ required: true, whitespace: true }]"
          :extra="inputHints.networkSpace"
          ><Input
            v-model:value="form.network_space"
            :disabled="!!editing"
            :maxlength="100" /></FormItem
        ><FormItem
          label="IP 地址"
          name="address"
          :rules="[{ required: true }]"
          :extra="inputHints.ip"
          ><Input
            v-model:value="form.address"
            :disabled="!!editing"
            placeholder="192.0.2.10 或 2001:db8::1" /></FormItem
        ><FormItem
          label="负责部门"
          name="department_id"
          :rules="[{ required: true }]"
          :extra="'请选择已建立且在当前授权范围内的部门。'"
          ><Select
            v-model:value="form.department_id"
            :options="departments.map((d) => ({ value: d.id, label: d.name }))"
            :disabled="!!editing"
            @change="form.asset_id = ''" /></FormItem
        ><FormItem label="分配资产（留空解除分配）"
          ><AssetSelect
            v-model:value="selected"
            :department-id="form.department_id" /></FormItem
        ><FormItem label="用途" :extra="'可选，最多 500 字节。'"
          ><Input v-model:value="form.purpose" :maxlength="500"
        /></FormItem>
        <div class="form-actions">
          <Button :disabled="saving" @click="open = false">取消</Button
          ><Button type="primary" html-type="submit" :loading="saving"
            >保存</Button
          >
        </div></Form
      ></Modal
    >
  </section>
</template>
