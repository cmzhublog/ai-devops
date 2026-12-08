<script setup lang="ts">
import { computed, onMounted, onScopeDispose, shallowRef } from 'vue'
import { Alert, Button, Space, Table, Tag, message } from 'ant-design-vue'
import { PlusOutlined, ReloadOutlined } from '@ant-design/icons-vue'
import {
  deleteBinding,
  getBinding,
  listBindings,
  listDepartments,
  listGroups,
  listRoles,
  type Binding,
  type Department,
  type Group,
  type Role,
} from '../api/identity'
import { useRemoteList } from '../composables/useRemoteList'
import { useDetails } from '../composables/useDetails'
import BindingFormDialog from '../components/BindingFormDialog.vue'
import DetailDialog from '../components/DetailDialog.vue'
import { confirmDeletion } from '../components/deletion'
const props = defineProps<{ capabilities: string[] }>()
const can = (action: string) =>
  props.capabilities.includes(`iam.binding.${action}`)
const { items, pending, error, reload } = useRemoteList<Binding>(
  async (signal) => (await listBindings(signal)).items,
)
const roles = shallowRef<Role[]>([])
const groups = shallowRef<Group[]>([])
const departments = shallowRef<Department[]>([])
const controller = new AbortController()
onScopeDispose(() => controller.abort())
const editorOpen = shallowRef(false)
const editing = shallowRef<Binding | null>(null)
const subjectLabel = { user: '用户', group: '用户组', department: '部门成员' }
const scopeLabel = {
  all: '全部数据',
  department: '指定部门',
  department_tree: '部门及下级',
}
const columns = [
  { title: '授权对象', key: 'subject' },
  { title: '角色', dataIndex: 'role_name' },
  { title: '数据范围', key: 'scope' },
  { title: '有效期', key: 'expires' },
  { title: '操作', key: 'actions', width: 190 },
]
const detail = useDetails(getBinding)
const fields = computed(() =>
  detail.record.value
    ? [
        {
          label: '授权对象',
          value: `${subjectLabel[detail.record.value.subject_type]}：${detail.record.value.subject_name}`,
        },
        { label: '角色', value: detail.record.value.role_name },
        {
          label: '范围',
          value: `${scopeLabel[detail.record.value.scope_kind]} ${detail.record.value.department_name}`,
        },
        {
          label: '有效期',
          value: detail.record.value.expires_at
            ? new Date(detail.record.value.expires_at).toLocaleString()
            : '长期',
        },
        { label: '记录版本', value: detail.record.value.version },
      ]
    : [],
)
onMounted(reload)
async function edit(record: Binding | null) {
  try {
    const [r, g, d] = await Promise.all([
      listRoles(controller.signal),
      listGroups(controller.signal),
      listDepartments(controller.signal),
    ])
    roles.value = r.items
    groups.value = g.items
    departments.value = d.items
    editing.value = record
    editorOpen.value = true
  } catch (cause) {
    if (!controller.signal.aborted)
      message.error(cause instanceof Error ? cause.message : '授权选项加载失败')
  }
}
function remove(record: Binding) {
  confirmDeletion(
    `${record.subject_name} / ${record.role_name}`,
    '删除后立即撤销该条授权并使受影响会话失效，其他授权仍独立生效。系统会保留最后一个长期有效管理员。',
    () => deleteBinding(record),
    reload,
  )
}
</script>
<template>
  <section>
    <div class="page-heading">
      <div>
        <p class="section-context">组织与权限</p>
        <h1>授权管理</h1>
        <p class="muted">
          把角色授予用户、用户组或部门，并限定有效的数据范围。
        </p>
      </div>
      <Button v-if="can('create')" type="primary" @click="edit(null)"
        ><PlusOutlined />新增授权</Button
      >
    </div>
    <Alert
      v-if="error"
      :message="error"
      type="error"
      show-icon
      class="form-alert"
    />
    <section class="surface table-surface">
      <div class="table-toolbar">
        <strong
          >授权绑定 <span class="count-badge">{{ items.length }}</span></strong
        ><Button :loading="pending" @click="reload"
          ><ReloadOutlined />刷新</Button
        >
      </div>
      <Table
        :data-source="items"
        :columns="columns"
        :loading="pending"
        row-key="id"
        :pagination="{ pageSize: 20, showSizeChanger: false }"
        :scroll="{ x: 900 }"
        ><template #bodyCell="{ column, record }"
          ><span v-if="column.key === 'subject'"
            ><Tag>{{
              subjectLabel[record.subject_type as Binding['subject_type']]
            }}</Tag
            >{{ record.subject_name }}</span
          ><span v-else-if="column.key === 'scope'"
            >{{ scopeLabel[record.scope_kind as Binding['scope_kind']]
            }}<small v-if="record.department_name">
              / {{ record.department_name }}</small
            ></span
          ><span v-else-if="column.key === 'expires'">{{
            record.expires_at
              ? new Date(record.expires_at).toLocaleString()
              : '长期'
          }}</span
          ><Space v-else-if="column.key === 'actions'"
            ><Button type="link" size="small" @click="detail.show(record.id)"
              >详情</Button
            ><Button
              v-if="can('update')"
              type="link"
              size="small"
              @click="edit(record as Binding)"
              >编辑</Button
            ><Button
              v-if="can('delete')"
              type="link"
              size="small"
              danger
              @click="remove(record as Binding)"
              >删除</Button
            ></Space
          ></template
        ><template #emptyText>暂无授权绑定</template></Table
      >
    </section>
    <p class="data-scope-hint">
      不能授予超出自己实际权限的范围。修改自己所在的角色或授权时，可能需要重新登录。
    </p>
    <BindingFormDialog
      :open="editorOpen"
      :record="editing"
      :roles="roles"
      :groups="groups"
      :departments="departments"
      @close="editorOpen = false"
      @saved="reload"
    />
    <DetailDialog
      :open="detail.open.value"
      title="授权详情"
      :pending="detail.pending.value"
      :error="detail.error.value"
      :fields="fields"
      @close="detail.close"
    />
  </section>
</template>
