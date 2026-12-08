<script setup lang="ts">
import {
  computed,
  onMounted,
  onScopeDispose,
  reactive,
  shallowRef,
  watch,
} from 'vue'
import {
  Alert,
  Button,
  Form,
  FormItem,
  Input,
  InputPassword,
  Modal,
  Select,
  Table,
  Tag,
  message,
} from 'ant-design-vue'
import { PlusOutlined, ReloadOutlined } from '@ant-design/icons-vue'
import {
  createUser,
  listDepartments,
  listUsers,
  type Department,
  type UserRecord,
} from '../api/identity'
import { useRemoteList } from '../composables/useRemoteList'

const props = defineProps<{ capabilities: string[] }>()
const departmentRequest = new AbortController()
onScopeDispose(() => departmentRequest.abort())
const page = shallowRef(1)
const total = shallowRef(0)
const departments = shallowRef<Department[]>([])
const open = shallowRef(false)
const saving = shallowRef(false)
const formError = shallowRef('')
const form = reactive({
  username: '',
  display_name: '',
  department_id: '',
  password: '',
})
const canCreate = computed(() => props.capabilities.includes('iam.user.create'))
const departmentOptions = computed(() =>
  departments.value.map((item) => ({ label: item.name, value: item.id })),
)
const columns = [
  { title: '用户', key: 'user' },
  { title: '登录账号', dataIndex: 'username' },
  { title: '所属部门', dataIndex: 'department_name' },
  { title: '状态', key: 'status' },
]
const { items, pending, error, reload } = useRemoteList<UserRecord>(
  async (signal) => {
    const response = await listUsers(page.value, signal)
    if (!signal.aborted) total.value = response.total
    return response.items
  },
)
watch(page, reload, { immediate: true })
onMounted(async () => {
  if (!canCreate.value) return
  try {
    departments.value = (await listDepartments(departmentRequest.signal)).items
  } catch {
    if (!departmentRequest.signal.aborted)
      formError.value = '无法加载部门，请刷新页面后重试'
  }
})
function closeForm() {
  open.value = false
  Object.assign(form, {
    username: '',
    display_name: '',
    department_id: '',
    password: '',
  })
  formError.value = ''
}
async function save() {
  if (saving.value) return
  saving.value = true
  formError.value = ''
  try {
    await createUser({ ...form })
    closeForm()
    message.success('用户已创建，管理权限需单独分配')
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
        <h1>用户管理</h1>
        <p class="muted">管理团队账号，明确每个用户的部门归属。</p>
      </div>
      <Button v-if="canCreate" type="primary" @click="open = true"
        ><PlusOutlined />新增用户</Button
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
        ><Button :loading="pending" @click="reload"
          ><ReloadOutlined />刷新</Button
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
        :scroll="{ x: 650 }"
      >
        <template #bodyCell="{ column, record }"
          ><template v-if="column.key === 'user'"
            ><div class="table-user">
              <span class="avatar">{{
                record.display_name.slice(0, 1)
              }}</span><strong>{{ record.display_name }}</strong>
            </div></template
          ><Tag
            v-else-if="column.key === 'status'"
            :color="record.active ? 'green' : 'default'"
            >{{ record.active ? '启用' : '停用' }}</Tag
          ></template
        >
        <template #emptyText>当前范围内暂无用户</template>
      </Table>
    </section>
    <p class="data-scope-hint">
      列表仅包含你有权查看的部门数据。新账号不会自动获得管理员权限。
    </p>
    <Modal
      :open="open"
      title="新增用户"
      :footer="null"
      :closable="!saving"
      :mask-closable="false"
      @cancel="closeForm"
    >
      <Alert
        v-if="formError"
        type="error"
        :message="formError"
        role="alert"
        class="form-alert"
      />
      <Form layout="vertical" :model="form" @finish="save">
        <FormItem
          label="登录账号"
          name="username"
          :rules="[
            {
              required: true,
              pattern: /^[a-zA-Z0-9_.-]{3,64}$/,
              message: '使用 3–64 位字母、数字、下划线、点或短横线',
            },
          ]"
          ><Input
            v-model:value="form.username"
            autocomplete="off"
            :maxlength="64"
        /></FormItem>
        <FormItem
          label="显示名称"
          name="display_name"
          :rules="[
            { required: true, whitespace: true, message: '请输入显示名称' },
          ]"
          ><Input v-model:value="form.display_name" :maxlength="80"
        /></FormItem>
        <FormItem
          label="所属部门"
          name="department_id"
          :rules="[{ required: true, message: '请选择部门' }]"
          ><Select
            v-model:value="form.department_id"
            :options="departmentOptions"
            placeholder="选择部门"
        /></FormItem>
        <FormItem
          label="初始密码"
          name="password"
          :rules="[
            {
              required: true,
              min: 12,
              message: '密码至少 12 位，UTF-8 编码不超过 72 字节',
            },
          ]"
          ><InputPassword
            v-model:value="form.password"
            autocomplete="new-password"
            :maxlength="72"
        /></FormItem>
        <div class="form-actions">
          <Button :disabled="saving" @click="closeForm">取消</Button
          ><Button type="primary" html-type="submit" :loading="saving"
            >创建用户</Button
          >
        </div>
      </Form>
    </Modal>
  </section>
</template>
