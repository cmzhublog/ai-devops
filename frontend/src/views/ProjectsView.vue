<script setup lang="ts">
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
  Switch,
  Table,
  Tag,
  message,
} from 'ant-design-vue'
import {
  listProjects,
  saveProject,
  deleteProject,
  environments,
  type Project,
  type ProjectInput,
} from '../api/cmdb'
import {
  listDepartments,
  listGroups,
  type Department,
  type Group,
} from '../api/identity'
import { useRemoteList } from '../composables/useRemoteList'
import { confirmDeletion } from '../components/deletion'
import UserSelect from '../components/UserSelect.vue'
const props = defineProps<{ capabilities: string[] }>()
const can = (action: string) => props.capabilities.includes(`project.${action}`)
const { items, pending, error, reload } = useRemoteList<Project>(
  async (signal) => (await listProjects(signal)).items,
)
const departments = shallowRef<Department[]>([]),
  groups = shallowRef<Group[]>([]),
  open = shallowRef(false),
  editing = shallowRef<Project | null>(null),
  saving = shallowRef(false),
  formError = shallowRef('')
const form = reactive<ProjectInput>({
  code: '',
  name: '',
  department_id: '',
  owner_id: '',
  support_group_id: '',
  environment: 'development',
  archived: false,
})
const controller = new AbortController()
onScopeDispose(() => controller.abort())
const selected = computed({
  get: () => (form.owner_id ? [form.owner_id] : []),
  set: (ids) => {
    form.owner_id = ids[0] ?? ''
  },
})
onMounted(async () => {
  await reload()
  if (!can('create') && !can('update')) return
  try {
    const [d, g] = await Promise.all([
      listDepartments(controller.signal),
      listGroups(controller.signal),
    ])
    departments.value = d.items
    groups.value = g.items
  } catch (cause) {
    if (!controller.signal.aborted)
      message.error(cause instanceof Error ? cause.message : '项目选项加载失败')
  }
})
function edit(row: Project | null) {
  editing.value = row
  Object.assign(
    form,
    row
      ? {
          code: row.code,
          name: row.name,
          department_id: row.department_id,
          owner_id: row.owner_id,
          support_group_id: row.support_group_id,
          environment: row.environment,
          archived: row.archived,
          version: row.version,
        }
      : {
          code: '',
          name: '',
          department_id: '',
          owner_id: '',
          support_group_id: '',
          environment: 'development',
          archived: false,
          version: undefined,
        },
  )
  formError.value = ''
  open.value = true
}
async function save() {
  saving.value = true
  try {
    await saveProject(editing.value?.id, form)
    message.success('项目已保存')
    open.value = false
    await reload()
  } catch (cause) {
    formError.value = cause instanceof Error ? cause.message : '保存失败'
  } finally {
    saving.value = false
  }
}
function remove(row: Project) {
  confirmDeletion(
    row.name,
    '已有资产或申请引用的项目不能删除，可以改为归档。',
    () => deleteProject(row),
    reload,
  )
}
const columns = [
  { title: '名称', dataIndex: 'name' },
  { title: '编码', dataIndex: 'code' },
  { title: '环境', dataIndex: 'environment' },
  { title: '状态', key: 'status' },
  { title: '操作', key: 'actions' },
]
</script>
<template>
  <section>
    <div class="page-heading">
      <div>
        <p class="section-context">业务归属</p>
        <h1>项目管理</h1>
        <p class="muted">明确负责部门、业务负责人、环境与业务运维支持组。</p>
      </div>
      <Button v-if="can('create')" type="primary" @click="edit(null)"
        >新增项目</Button
      >
    </div>
    <Alert v-if="error" :message="error" type="error" />
    <div class="surface table-surface">
      <div class="table-toolbar">
        <span>当前最多展示 500 个项目</span
        ><Button @click="reload">刷新</Button>
      </div>
      <Table
        :columns="columns"
        :data-source="items"
        :loading="pending"
        row-key="id"
        ><template #bodyCell="{ column, record }"
          ><Tag v-if="column.key === 'status'">{{
            record.archived ? '已归档' : '进行中'
          }}</Tag
          ><Space v-if="column.key === 'actions'"
            ><Button
              v-if="can('update')"
              type="link"
              @click="edit(record as Project)"
              >编辑</Button
            ><Button
              v-if="can('delete')"
              type="link"
              danger
              @click="remove(record as Project)"
              >删除</Button
            ></Space
          ></template
        ></Table
      >
    </div>
    <Modal
      :open="open"
      title="维护项目"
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
          ><Input v-model:value="form.code" :disabled="!!editing" /></FormItem
        ><FormItem
          label="名称"
          name="name"
          :rules="[{ required: true, whitespace: true }]"
          ><Input v-model:value="form.name" :maxlength="80" /></FormItem
        ><FormItem
          label="负责部门"
          name="department_id"
          :rules="[{ required: true }]"
          ><Select
            v-model:value="form.department_id"
            :options="departments.map((d) => ({ value: d.id, label: d.name }))"
            :disabled="!!editing" /></FormItem
        ><FormItem
          label="业务负责人（须为本部门有效用户）"
          name="owner_id"
          :rules="[{ required: true }]"
          ><UserSelect v-model:value="selected" /></FormItem
        ><FormItem
          label="运维支持组"
          name="support_group_id"
          :rules="[{ required: true }]"
          ><Select
            v-model:value="form.support_group_id"
            :options="
              groups.map((g) => ({ value: g.id, label: g.name }))
            " /></FormItem
        ><FormItem label="环境"
          ><Select
            v-model:value="form.environment"
            :options="environments" /></FormItem
        ><FormItem label="归档"
          ><Switch v-model:checked="form.archived"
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
