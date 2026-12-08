<script setup lang="ts">
import { computed, onMounted, shallowRef } from 'vue'
import { Alert, Button, Space, Table } from 'ant-design-vue'
import {
  ApartmentOutlined,
  PlusOutlined,
  ReloadOutlined,
} from '@ant-design/icons-vue'
import {
  deleteDepartment,
  getDepartment,
  listDepartments,
  type Department,
} from '../api/identity'
import { useRemoteList } from '../composables/useRemoteList'
import { useDetails } from '../composables/useDetails'
import DetailDialog from '../components/DetailDialog.vue'
import DepartmentFormDialog from '../components/DepartmentFormDialog.vue'
import { confirmDeletion } from '../components/deletion'
const props = defineProps<{ capabilities: string[] }>()
const can = (action: string) =>
  props.capabilities.includes(`iam.department.${action}`)
const { items, pending, error, reload } = useRemoteList<Department>(
  async (signal) => (await listDepartments(signal)).items,
)
const names = computed(() => new Map(items.value.map((d) => [d.id, d.name])))
const columns = [
  { title: '部门名称', key: 'name' },
  { title: '上级部门', key: 'parent' },
  { title: '操作', key: 'actions', width: 190 },
]
const editorOpen = shallowRef(false)
const editing = shallowRef<Department | null>(null)
const detail = useDetails(getDepartment)
const fields = computed(() =>
  detail.record.value
    ? [
        { label: '部门名称', value: detail.record.value.name },
        {
          label: '上级部门',
          value:
            names.value.get(detail.record.value.parent_id) ?? '无上级或范围外',
        },
        { label: '记录版本', value: detail.record.value.version },
      ]
    : [],
)
onMounted(reload)
function edit(record: Department | null) {
  editing.value = record
  editorOpen.value = true
}
function remove(record: Department) {
  confirmDeletion(
    record.name,
    '仅可删除没有下级部门、在用用户和授权引用的部门，历史记录保留。',
    () => deleteDepartment(record),
    reload,
  )
}
</script>
<template>
  <section>
    <div class="page-heading">
      <div>
        <p class="section-context">组织与权限</p>
        <h1>部门管理</h1>
        <p class="muted">维护组织层级，为账号归属和数据范围提供依据。</p>
      </div>
      <Button v-if="can('create')" type="primary" @click="edit(null)"
        ><PlusOutlined />新增部门</Button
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
          >组织目录 <span class="count-badge">{{ items.length }}</span></strong
        ><Button :loading="pending" @click="reload"
          ><ReloadOutlined />刷新</Button
        >
      </div>
      <Table
        :data-source="items"
        :columns="columns"
        row-key="id"
        :loading="pending"
        :pagination="{ pageSize: 20, showSizeChanger: false }"
        :scroll="{ x: 650 }"
      >
        <template #bodyCell="{ column, record }"
          ><span v-if="column.key === 'name'" class="department-name"
            ><ApartmentOutlined />{{ record.name }}</span
          ><span v-else-if="column.key === 'parent'">{{
            record.parent_id
              ? (names.get(record.parent_id) ?? '范围外部门')
              : '根部门'
          }}</span
          ><Space v-else-if="column.key === 'actions'"
            ><Button type="link" size="small" @click="detail.show(record.id)"
              >详情</Button
            ><Button
              v-if="can('update')"
              type="link"
              size="small"
              @click="edit(record as Department)"
              >编辑</Button
            ><Button
              v-if="can('delete')"
              type="link"
              size="small"
              danger
              @click="remove(record as Department)"
              >删除</Button
            ></Space
          ></template
        >
        <template #emptyText>当前范围内暂无部门</template>
      </Table>
    </section>
    <p class="data-scope-hint">
      删除前请先处理成员、下级部门和授权引用。部门层级不等于操作权限继承。
    </p>
    <DepartmentFormDialog
      :open="editorOpen"
      :record="editing"
      :departments="items"
      @close="editorOpen = false"
      @saved="reload"
    />
    <DetailDialog
      :open="detail.open.value"
      title="部门详情"
      :pending="detail.pending.value"
      :error="detail.error.value"
      :fields="fields"
      @close="detail.close"
    />
  </section>
</template>
