<script setup lang="ts">
import { computed, onMounted, shallowRef } from 'vue'
import { Alert, Button, Space, Table, Tag } from 'ant-design-vue'
import { PlusOutlined, ReloadOutlined } from '@ant-design/icons-vue'
import { deleteRole, getRole, listRoles, type Role } from '../api/identity'
import { useRemoteList } from '../composables/useRemoteList'
import { useDetails } from '../composables/useDetails'
import DetailDialog from '../components/DetailDialog.vue'
import RoleFormDialog from '../components/RoleFormDialog.vue'
import { confirmDeletion } from '../components/deletion'
const props = defineProps<{ capabilities: string[] }>()
const can = (action: string) =>
  props.capabilities.includes(`iam.role.${action}`)
const { items, pending, error, reload } = useRemoteList<Role>(
  async (signal) => (await listRoles(signal)).items,
)
const columns = [
  { title: '角色名称', key: 'name' },
  { title: '角色编码', dataIndex: 'code' },
  { title: '操作权限', key: 'permissions' },
  { title: '操作', key: 'actions', width: 190 },
]
const editorOpen = shallowRef(false)
const editing = shallowRef<Role | null>(null)
const detail = useDetails(getRole)
const fields = computed(() =>
  detail.record.value
    ? [
        { label: '角色名称', value: detail.record.value.name },
        { label: '角色编码', value: detail.record.value.code },
        {
          label: '类型',
          value: detail.record.value.builtin ? '内置角色' : '自定义角色',
        },
        {
          label: '权限',
          value: detail.record.value.permissions.join('、') || '无',
        },
        { label: '记录版本', value: detail.record.value.version },
      ]
    : [],
)
onMounted(reload)
function edit(record: Role | null) {
  editing.value = record
  editorOpen.value = true
}
function remove(record: Role) {
  confirmDeletion(
    record.name,
    '仅可删除没有授权绑定的自定义角色。请先在授权管理中解除引用。',
    () => deleteRole(record),
    reload,
  )
}
</script>
<template>
  <section>
    <div class="page-heading">
      <div>
        <p class="section-context">组织与权限</p>
        <h1>角色权限</h1>
        <p class="muted">将系统操作组合为角色，再通过授权绑定确定使用范围。</p>
      </div>
      <Button v-if="can('create')" type="primary" @click="edit(null)"
        ><PlusOutlined />新增角色</Button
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
          >角色定义 <span class="count-badge">{{ items.length }}</span></strong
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
      >
        <template #bodyCell="{ column, record }"
          ><span v-if="column.key === 'name'"
            >{{ record.name }}
            <Tag v-if="record.builtin" color="blue">内置</Tag></span
          >
          <div v-else-if="column.key === 'permissions'" class="permission-tags">
            <Tag v-for="permission in record.permissions" :key="permission">{{
              permission
            }}</Tag>
          </div>
          <Space v-else-if="column.key === 'actions'"
            ><Button type="link" size="small" @click="detail.show(record.id)"
              >详情</Button
            ><Button
              v-if="can('update') && !record.builtin"
              type="link"
              size="small"
              @click="edit(record as Role)"
              >编辑</Button
            ><Button
              v-if="can('delete') && !record.builtin"
              type="link"
              size="small"
              danger
              @click="remove(record as Role)"
              >删除</Button
            ></Space
          ></template
        >
        <template #emptyText>暂无角色定义</template>
      </Table>
    </section>
    <p class="data-scope-hint">
      内置管理员角色不可修改或删除。权限码由系统定义，新增角色时可勾选；授予权限请前往授权管理。
    </p>
    <RoleFormDialog
      :open="editorOpen"
      :record="editing"
      @close="editorOpen = false"
      @saved="reload"
    />
    <DetailDialog
      :open="detail.open.value"
      title="角色详情"
      :pending="detail.pending.value"
      :error="detail.error.value"
      :fields="fields"
      @close="detail.close"
    />
  </section>
</template>
