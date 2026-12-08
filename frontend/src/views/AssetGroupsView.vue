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
  listAssetGroups,
  saveAssetGroup,
  deleteAssetGroup,
  type AssetGroup,
  type AssetGroupInput,
} from '../api/cmdb'
import { listDepartments, type Department } from '../api/identity'
import { useRemoteList } from '../composables/useRemoteList'
import { confirmDeletion } from '../components/deletion'
import AssetSelect from '../components/assets/AssetSelect.vue'
const props = defineProps<{ capabilities: string[] }>()
const can = computed(() => props.capabilities.includes('cmdb.group.manage'))
const { items, pending, error, reload } = useRemoteList<AssetGroup>(
  async (signal) => (await listAssetGroups(signal)).items,
)
const departments = shallowRef<Department[]>([]),
  open = shallowRef(false),
  editing = shallowRef<AssetGroup | null>(null),
  saving = shallowRef(false),
  formError = shallowRef('')
const form = reactive<AssetGroupInput>({
  code: '',
  name: '',
  department_id: '',
  member_ids: [],
})
const controller = new AbortController()
onScopeDispose(() => controller.abort())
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
function edit(row: AssetGroup | null) {
  editing.value = row
  Object.assign(
    form,
    row
      ? {
          code: row.code,
          name: row.name,
          department_id: row.department_id,
          member_ids: [...row.member_ids],
          version: row.version,
        }
      : {
          code: '',
          name: '',
          department_id: '',
          member_ids: [],
          version: undefined,
        },
  )
  formError.value = ''
  open.value = true
}
async function save() {
  saving.value = true
  try {
    await saveAssetGroup(editing.value?.id, form)
    message.success('资产属组已保存')
    open.value = false
    await reload()
  } catch (cause) {
    formError.value = cause instanceof Error ? cause.message : '保存失败'
  } finally {
    saving.value = false
  }
}
function remove(row: AssetGroup) {
  confirmDeletion(
    row.name,
    '删除分类组不会删除资产。',
    () => deleteAssetGroup(row),
    reload,
  )
}
const columns = [
  { title: '名称', dataIndex: 'name' },
  { title: '编码', dataIndex: 'code' },
  { title: '资产数量', key: 'members' },
  { title: '操作', key: 'actions' },
]
</script>
<template>
  <section>
    <div class="page-heading">
      <div>
        <p class="section-context">资源与配置</p>
        <h1>资产属组</h1>
        <p class="muted">按部门维护显式资产集合，分类组与用户组分别管理。</p>
      </div>
      <Button v-if="can" type="primary" @click="edit(null)">新增属组</Button>
    </div>
    <Alert v-if="error" :message="error" type="error" />
    <div class="surface table-surface">
      <div class="table-toolbar">
        <span>资产分类组</span><Button @click="reload">刷新</Button>
      </div>
      <Table
        :columns="columns"
        :data-source="items"
        :loading="pending"
        row-key="id"
        ><template #bodyCell="{ column, record }"
          ><span v-if="column.key === 'members'">{{
            record.member_ids.length
          }}</span
          ><Space v-if="column.key === 'actions' && can"
            ><Button type="link" @click="edit(record as AssetGroup)"
              >编辑成员</Button
            ><Button type="link" danger @click="remove(record as AssetGroup)"
              >删除</Button
            ></Space
          ></template
        ></Table
      >
    </div>
    <Modal
      :open="open"
      title="维护资产属组"
      :footer="null"
      :mask-closable="false"
      :closable="!saving"
      @cancel="open = false"
      ><Alert v-if="formError" :message="formError" type="error" /><Form
        :model="form"
        layout="vertical"
        @finish="save"
        ><FormItem
          label="编码"
          name="code"
          :rules="[{ required: true, pattern: /^[a-zA-Z0-9_.-]{3,64}$/ }]"
          :extra="inputHints.code"
          ><Input v-model:value="form.code" :disabled="!!editing" /></FormItem
        ><FormItem
          label="名称"
          name="name"
          :rules="[{ required: true, whitespace: true }]"
          :extra="inputHints.name"
          ><Input v-model:value="form.name" :maxlength="80" /></FormItem
        ><FormItem
          label="负责部门"
          name="department_id"
          :rules="[{ required: true }]"
          :extra="'请选择已建立且在当前授权范围内的部门。'"
          ><Select
            v-model:value="form.department_id"
            :options="departments.map((d) => ({ value: d.id, label: d.name }))"
            :disabled="!!editing"
            @change="form.member_ids = []" /></FormItem
        ><FormItem label="资产成员（最多 200 个）"
          ><AssetSelect
            v-model:value="form.member_ids"
            multiple
            :department-id="form.department_id"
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
