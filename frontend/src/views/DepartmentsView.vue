<script setup lang="ts">
import { computed, onMounted, reactive, shallowRef } from 'vue'
import {
  Alert,
  Button,
  Form,
  FormItem,
  Input,
  Modal,
  Select,
  Table,
  message,
} from 'ant-design-vue'
import {
  ApartmentOutlined,
  PlusOutlined,
  ReloadOutlined,
} from '@ant-design/icons-vue'
import {
  createDepartment,
  listDepartments,
  type Department,
} from '../api/identity'
import { useRemoteList } from '../composables/useRemoteList'

const props = defineProps<{ capabilities: string[] }>()
const { items, pending, error, reload } = useRemoteList<Department>(
  async (signal) => (await listDepartments(signal)).items,
)
const canCreate = computed(() =>
  props.capabilities.includes('iam.department.create'),
)
const names = computed(
  () => new Map(items.value.map((item) => [item.id, item.name])),
)
const options = computed(() => [
  { label: '无上级部门', value: '' },
  ...items.value.map((item) => ({ label: item.name, value: item.id })),
])
const columns = [
  { title: '部门名称', key: 'name' },
  { title: '上级部门', key: 'parent' },
  { title: '部门标识', dataIndex: 'id' },
]
const open = shallowRef(false)
const saving = shallowRef(false)
const formError = shallowRef('')
const form = reactive({ name: '', parent_id: '' })
onMounted(reload)
function closeForm() {
  open.value = false
  form.name = ''
  form.parent_id = ''
  formError.value = ''
}
async function save() {
  if (saving.value) return
  saving.value = true
  formError.value = ''
  try {
    await createDepartment({ ...form })
    closeForm()
    message.success('部门已创建')
    await reload()
  } catch (cause) {
    formError.value = cause instanceof Error ? cause.message : '创建失败'
  } finally {
    saving.value = false
  }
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
      <Button v-if="canCreate" type="primary" @click="open = true"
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
          }}</span></template
        >
        <template #emptyText>当前范围内暂无部门</template>
      </Table>
    </section>
    <p class="data-scope-hint">
      部门层级不会自动授予权限，是否包含下级部门由授权范围明确指定。
    </p>
    <Modal
      :open="open"
      title="新增部门"
      :footer="null"
      :closable="!saving"
      :mask-closable="false"
      @cancel="closeForm"
    >
      <Alert
        v-if="formError"
        :message="formError"
        type="error"
        role="alert"
        class="form-alert"
      />
      <Form layout="vertical" :model="form" @finish="save">
        <FormItem
          label="部门名称"
          name="name"
          :rules="[
            { required: true, whitespace: true, message: '请输入部门名称' },
          ]"
          ><Input v-model:value="form.name" :maxlength="80"
        /></FormItem>
        <FormItem label="上级部门" name="parent_id"
          ><Select v-model:value="form.parent_id" :options="options"
        /></FormItem>
        <div class="form-actions">
          <Button :disabled="saving" @click="closeForm">取消</Button
          ><Button type="primary" html-type="submit" :loading="saving"
            >创建部门</Button
          >
        </div>
      </Form>
    </Modal>
  </section>
</template>
