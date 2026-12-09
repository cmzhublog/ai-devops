<script setup lang="ts">
import { inputHints } from '../validation/inputHints'
import { computed, reactive, shallowRef, watch } from 'vue'
import {
  Alert,
  Button,
  Form,
  FormItem,
  Input,
  Modal,
  Select,
  message,
} from 'ant-design-vue'
import {
  saveBinding,
  type Binding,
  type BindingInput,
  type Role,
  type Group,
  type Department,
} from '../api/identity'
import UserSelect from './UserSelect.vue'
const props = defineProps<{
  open: boolean
  record: Binding | null
  roles: Role[]
  groups: Group[]
  departments: Department[]
}>()
const emit = defineEmits<{ close: []; saved: [] }>()
const form = reactive({
  role_id: '',
  subject_type: 'user' as BindingInput['subject_type'],
  subject_id: '',
  scope_kind: 'department' as BindingInput['scope_kind'],
  department_id: '',
  expires: '',
})
const saving = shallowRef(false)
const error = shallowRef('')
const selectedUsers = computed({
  get: () => (form.subject_id ? [form.subject_id] : []),
  set: (value) => {
    form.subject_id = value[0] ?? ''
  },
})
const departmentOptions = computed(() =>
  props.departments.map((d) => ({ label: d.name, value: d.id })),
)
watch(
  () => props.open,
  (open) => {
    if (!open) return
    const r = props.record
    Object.assign(form, {
      role_id: r?.role_id ?? '',
      subject_type: r?.subject_type ?? 'user',
      subject_id: r?.subject_id ?? '',
      scope_kind: r?.scope_kind ?? 'department',
      department_id: r?.department_id ?? '',
      expires: r?.expires_at
        ? new Date(
            new Date(r.expires_at).getTime() -
              new Date().getTimezoneOffset() * 60000,
          )
            .toISOString()
            .slice(0, 16)
        : '',
    })
    error.value = ''
  },
)
async function save() {
  if (saving.value) return
  saving.value = true
  error.value = ''
  try {
    const expires = form.expires ? new Date(form.expires).toISOString() : null
    await saveBinding(props.record?.id, {
      role_id: form.role_id,
      subject_type: form.subject_type,
      subject_id: form.subject_id,
      scope_kind: form.scope_kind,
      department_id: form.scope_kind === 'all' ? '' : form.department_id,
      expires_at: expires,
      version: props.record?.version,
    })
    message.success('授权已保存，受影响用户需重新登录')
    emit('saved')
    emit('close')
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : '授权失败'
  } finally {
    saving.value = false
  }
}
</script>
<template>
  <Modal
    :open="open"
    :title="record ? '编辑授权' : '新增授权'"
    :footer="null"
    :closable="!saving"
    :mask-closable="false"
    @cancel="$emit('close')"
  >
    <Alert
      v-if="error"
      :message="error"
      type="error"
      show-icon
      class="form-alert"
    />
    <Form :model="form" layout="vertical" @finish="save">
      <FormItem
        label="角色"
        name="role_id"
        :rules="[{ required: true, message: '请选择角色' }]"
        ><Select
          v-model:value="form.role_id"
          :options="roles.map((r) => ({ value: r.id, label: r.name }))"
      /></FormItem>
      <FormItem label="授权对象类型"
        ><Select
          v-model:value="form.subject_type"
          :options="[
            { value: 'user', label: '用户' },
            { value: 'group', label: '用户组' },
            { value: 'department', label: '部门全体成员' },
          ]"
          @change="form.subject_id = ''"
      /></FormItem>
      <FormItem
        label="授权对象"
        name="subject_id"
        :rules="[{ required: true, message: '请选择授权对象' }]"
        ><UserSelect
          v-if="form.subject_type === 'user'"
          v-model:value="selectedUsers" /><Select
          v-else
          v-model:value="form.subject_id"
          :options="
            form.subject_type === 'group'
              ? groups.map((g) => ({ value: g.id, label: g.name }))
              : departmentOptions
          "
      /></FormItem>
      <FormItem
        label="数据范围"
        extra="仅指定部门只覆盖本级；父部门领导需要处理下级部门业务时，选择“部门及全部下级”。人员所属部门和用户组不会自动扩大数据范围。"
        ><Select
          v-model:value="form.scope_kind"
          :options="[
            { value: 'department', label: '仅指定部门（不含下级）' },
            { value: 'department_tree', label: '部门及全部下级' },
            { value: 'all', label: '全部数据' },
          ]"
      /></FormItem>
      <FormItem
        v-if="form.scope_kind !== 'all'"
        label="范围部门"
        name="department_id"
        :rules="[{ required: true, message: '请选择部门' }]"
        :extra="'请选择已建立且在当前授权范围内的部门。'"
        ><Select
          v-model:value="form.department_id"
          :options="departmentOptions"
      /></FormItem>
      <FormItem label="有效期（留空为长期）" :extra="inputHints.expires"
        ><Input v-model:value="form.expires" type="datetime-local"
      /></FormItem>
      <p class="muted">
        部门授权适用于该部门当前的直属成员。操作与范围共同生效，不能授予超出自己权限的数据范围；必须保留一位长期有效的管理员。
      </p>
      <div class="form-actions">
        <Button :disabled="saving" @click="$emit('close')">取消</Button
        ><Button type="primary" html-type="submit" :loading="saving"
          >保存授权</Button
        >
      </div>
    </Form>
  </Modal>
</template>
