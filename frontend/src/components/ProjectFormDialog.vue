<script setup lang="ts">
import { computed, onScopeDispose, reactive, shallowRef, watch } from 'vue'
import {
  Alert,
  Button,
  Form,
  FormItem,
  Input,
  Modal,
  Select,
  Switch,
  message,
} from 'ant-design-vue'
import {
  environments,
  saveProject,
  type Project,
  type ProjectInput,
} from '../api/cmdb'
import { getUser, type Department, type Group } from '../api/identity'
import { ApiError } from '../api/client'
import { inputHints } from '../validation/inputHints'
import UserSelect from './UserSelect.vue'
const props = defineProps<{
  open: boolean
  record: Project | null
  departments: Department[]
  groups: Group[]
}>()
const emit = defineEmits<{ close: []; saved: [] }>()
const saving = shallowRef(false),
  error = shallowRef(''),
  fieldErrors = shallowRef<Record<string, string>>({})
const form = reactive<ProjectInput>({
  code: '',
  name: '',
  department_id: '',
  owner_id: '',
  support_group_id: '',
  environment: 'development',
  archived: false,
})
const selected = computed({
  get: () => (form.owner_id ? [form.owner_id] : []),
  set: (ids) => {
    form.owner_id = ids[0] ?? ''
  },
})
const controller = new AbortController()
onScopeDispose(() => controller.abort())
watch(
  () => props.open,
  (open) => {
    if (!open) return
    const row = props.record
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
    error.value = ''
    fieldErrors.value = {}
  },
)
for (const key of [
  'code',
  'name',
  'department_id',
  'owner_id',
  'support_group_id',
  'environment',
  'archived',
] as const) {
  watch(
    () => form[key],
    () => {
      const remaining = { ...fieldErrors.value }
      delete remaining[key]
      fieldErrors.value = remaining
      error.value = ''
    },
  )
}
function departmentChanged() {
  form.owner_id = ''
}
async function ownerIssue() {
  const owner = await getUser(form.owner_id, controller.signal)
  if (!owner.active) return '该负责人已停用，请重新选择'
  if (owner.department_id !== form.department_id)
    return '业务负责人必须属于所选负责部门，请重新选择'
  return ''
}
async function save() {
  if (saving.value || !props.open) return
  saving.value = true
  error.value = ''
  fieldErrors.value = {}
  try {
    const issue = await ownerIssue()
    if (!props.open || controller.signal.aborted) return
    if (issue) {
      fieldErrors.value = { owner_id: issue }
      error.value = '请修正标红字段后重试'
      return
    }
    await saveProject(props.record?.id, { ...form, name: form.name.trim() })
    message.success('项目已保存')
    emit('saved')
    emit('close')
  } catch (cause) {
    if (cause instanceof ApiError) {
      fieldErrors.value = { ...cause.fieldErrors }
      error.value =
        Object.keys(cause.fieldErrors).length && !cause.fieldErrors.version
          ? '请修正标红字段后重试'
          : cause.message
    } else error.value = cause instanceof Error ? cause.message : '保存失败'
  } finally {
    saving.value = false
  }
}
</script>
<template>
  <Modal
    :open="open"
    :title="record ? '编辑项目' : '新增项目'"
    :footer="null"
    :mask-closable="false"
    :closable="!saving"
    @cancel="$emit('close')"
  >
    <Alert
      v-if="error"
      :message="error"
      type="error"
      show-icon
      class="form-alert"
    />
    <Form :model="form" layout="vertical" :disabled="saving" @finish="save">
      <FormItem
        label="编码"
        name="code"
        :extra="
          record
            ? '项目编码创建后不可修改。'
            : inputHints.code + ' 项目编码须唯一，创建后不可修改。'
        "
        :validate-status="fieldErrors.code ? 'error' : undefined"
        :help="fieldErrors.code"
        :rules="[
          {
            required: true,
            pattern: /^[a-zA-Z0-9_.-]{3,64}$/,
            message: inputHints.code,
          },
        ]"
        ><Input
          v-model:value="form.code"
          :disabled="!!record"
          :maxlength="64"
          placeholder="例如 th_project"
      /></FormItem>
      <FormItem
        label="名称"
        name="name"
        :extra="inputHints.name"
        :validate-status="fieldErrors.name ? 'error' : undefined"
        :help="fieldErrors.name"
        :rules="[
          {
            required: true,
            whitespace: true,
            message: '请输入 1–80 个字符的项目名称',
          },
          { max: 80, message: '项目名称不能超过 80 个字符' },
        ]"
        ><Input
          v-model:value="form.name"
          :maxlength="80"
          placeholder="例如 泰国项目"
      /></FormItem>
      <FormItem
        label="负责部门"
        name="department_id"
        :extra="record ? '负责部门创建后不可直接修改。' : inputHints.department"
        :validate-status="fieldErrors.department_id ? 'error' : undefined"
        :help="fieldErrors.department_id"
        :rules="[{ required: true, message: '请选择负责部门' }]"
        ><Select
          v-model:value="form.department_id"
          :options="departments.map((d) => ({ value: d.id, label: d.name }))"
          :disabled="!!record"
          placeholder="请选择负责部门"
          @change="departmentChanged"
      /></FormItem>
      <FormItem
        label="业务负责人"
        name="owner_id"
        required
        :extra="inputHints.owner"
        :validate-status="fieldErrors.owner_id ? 'error' : undefined"
        :help="fieldErrors.owner_id"
        :rules="[{ required: true, message: '请选择所选部门的启用用户' }]"
        ><UserSelect
          v-model:value="selected"
          :department-id="form.department_id"
          active-only
          :disabled="!form.department_id"
          :placeholder="
            form.department_id ? '搜索本部门启用用户' : '请先选择负责部门'
          "
      /></FormItem>
      <FormItem
        label="运维支持组"
        name="support_group_id"
        :extra="inputHints.supportGroup"
        :validate-status="fieldErrors.support_group_id ? 'error' : undefined"
        :help="fieldErrors.support_group_id"
        :rules="[{ required: true, message: '请选择运维支持用户组' }]"
        ><Select
          v-model:value="form.support_group_id"
          :options="groups.map((g) => ({ value: g.id, label: g.name }))"
          placeholder="请选择运维支持用户组"
      /></FormItem>
      <FormItem
        label="环境"
        name="environment"
        :extra="inputHints.environment"
        :validate-status="fieldErrors.environment ? 'error' : undefined"
        :help="fieldErrors.environment"
        :rules="[{ required: true, message: '请选择项目环境' }]"
        ><Select
          v-model:value="form.environment"
          :options="environments"
          placeholder="请选择项目环境"
      /></FormItem>
      <FormItem
        label="归档"
        name="archived"
        :extra="inputHints.archived"
        :validate-status="fieldErrors.archived ? 'error' : undefined"
        :help="fieldErrors.archived"
        ><Switch v-model:checked="form.archived" :disabled="!record"
      /></FormItem>
      <div class="form-actions">
        <Button :disabled="saving" @click="$emit('close')">取消</Button
        ><Button type="primary" html-type="submit" :loading="saving"
          >保存</Button
        >
      </div>
    </Form>
  </Modal>
</template>
