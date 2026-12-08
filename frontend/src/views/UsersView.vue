<script setup lang="ts">
import { computed, onMounted, onScopeDispose, shallowRef, watch } from 'vue'
import {
  Alert,
  Button,
  InputSearch,
  Space,
  Table,
  Tag,
  message,
} from 'ant-design-vue'
import { PlusOutlined, ReloadOutlined } from '@ant-design/icons-vue'
import {
  deleteUser,
  getUser,
  listDepartments,
  listUsers,
  type Department,
  type UserRecord,
} from '../api/identity'
import { useRemoteList } from '../composables/useRemoteList'
import { useDetails } from '../composables/useDetails'
import DetailDialog from '../components/DetailDialog.vue'
import UserFormDialog from '../components/UserFormDialog.vue'
import DirectoryUserDialog from '../components/DirectoryUserDialog.vue'
import { confirmDeletion } from '../components/deletion'
const props = defineProps<{ capabilities: string[] }>()
const can = (action: string) =>
  props.capabilities.includes(`iam.user.${action}`)
const page = shallowRef(1)
const search = shallowRef('')
const total = shallowRef(0)
const departments = shallowRef<Department[]>([])
const directoryOpen = shallowRef(false)
const editorOpen = shallowRef(false)
const editing = shallowRef<UserRecord | null>(null)
const controller = new AbortController()
onScopeDispose(() => controller.abort())
const { items, pending, error, reload } = useRemoteList<UserRecord>(
  async (signal) => {
    const result = await listUsers(page.value, signal, search.value)
    if (!signal.aborted) total.value = result.total
    return result.items
  },
)
watch([page, search], reload, { immediate: true })
onMounted(async () => {
  if (!can('create') && !can('update')) return
  try {
    departments.value = (await listDepartments(controller.signal)).items
  } catch (cause) {
    if (!controller.signal.aborted)
      message.warning(cause instanceof Error ? cause.message : '部门未加载')
  }
})
function edit(record: UserRecord | null) {
  editing.value = record
  editorOpen.value = true
}
function remove(record: UserRecord) {
  confirmDeletion(
    record.display_name,
    '删除后立即停止登录并撤销会话。历史审计记录保留，登录名不再复用。',
    () => deleteUser(record),
    async () => {
      if (items.value.length === 1 && page.value > 1) page.value--
      else await reload()
    },
  )
}
const detail = useDetails(getUser)
const fields = computed(() =>
  detail.record.value
    ? [
        { label: '登录账号', value: detail.record.value.username },
        { label: '名称', value: detail.record.value.display_name },
        { label: '部门', value: detail.record.value.department_name },
        { label: '状态', value: detail.record.value.active ? '启用' : '停用' },
        { label: '记录版本', value: detail.record.value.version },
      ]
    : [],
)
const columns = [
  { title: '用户', key: 'user' },
  { title: '登录账号', dataIndex: 'username' },
  { title: '所属部门', dataIndex: 'department_name' },
  { title: '身份源', dataIndex: 'identity_source' },
  { title: '状态', key: 'status' },
  { title: '操作', key: 'actions', width: 190 },
]
</script>
<template>
  <section>
    <div class="page-heading">
      <div>
        <p class="section-context">组织与权限</p>
        <h1>用户管理</h1>
        <p class="muted">管理账号、部门归属和启停状态，历史操作始终可追溯。</p>
      </div>
      <Space
        ><Button v-if="can('create')" @click="directoryOpen = true"
          >导入 LDAP 用户</Button
        >
        <Button v-if="can('create')" type="primary" @click="edit(null)"
          ><PlusOutlined />新增用户</Button
        ></Space
      >
    </div>
    <Alert
      v-if="error"
      type="error"
      :message="error"
      show-icon
      class="form-alert"
    />
    <section class="surface table-surface">
      <div class="table-toolbar">
        <strong
          >用户列表 <span class="count-badge">{{ total }}</span></strong
        ><Space
          ><InputSearch
            placeholder="查询姓名或账号"
            allow-clear
            :maxlength="100"
            @search="
              (value) => {
                page = 1
                search = value
              }
            "
          /><Button :loading="pending" @click="reload"
            ><ReloadOutlined />刷新</Button
          ></Space
        >
      </div>
      <Table
        :columns="columns"
        :data-source="items"
        :loading="pending"
        row-key="id"
        :pagination="{
          current: page,
          total,
          pageSize: 20,
          showSizeChanger: false,
          onChange: (value: number) => (page = value),
        }"
        :scroll="{ x: 850 }"
      >
        <template #bodyCell="{ column, record }">
          <div v-if="column.key === 'user'" class="table-user">
            <span class="avatar">{{
              record.display_name.slice(0, 1)
            }}</span><strong>{{ record.display_name }}</strong>
          </div>
          <Tag
            v-else-if="column.key === 'status'"
            :color="record.active ? 'green' : 'default'"
            >{{ record.active ? '启用' : '停用' }}</Tag
          >
          <Space v-else-if="column.key === 'actions'"
            ><Button type="link" size="small" @click="detail.show(record.id)"
              >详情</Button
            ><Button
              v-if="can('update')"
              type="link"
              size="small"
              @click="edit(record as UserRecord)"
              >编辑</Button
            ><Button
              v-if="can('delete')"
              type="link"
              size="small"
              danger
              @click="remove(record as UserRecord)"
              >删除</Button
            ></Space
          >
        </template>
        <template #emptyText>当前范围内暂无用户</template>
      </Table>
    </section>
    <p class="data-scope-hint">
      当前账号不能删除或停用自身；修改用户会撤销该用户会话。新用户默认没有角色。
    </p>
    <DirectoryUserDialog
      :open="directoryOpen"
      :departments="departments"
      @close="directoryOpen = false"
      @saved="reload"
    />
    <UserFormDialog
      :open="editorOpen"
      :record="editing"
      :departments="departments"
      @close="editorOpen = false"
      @saved="reload"
    />
    <DetailDialog
      :open="detail.open.value"
      title="用户详情"
      :pending="detail.pending.value"
      :error="detail.error.value"
      :fields="fields"
      @close="detail.close"
    />
  </section>
</template>
