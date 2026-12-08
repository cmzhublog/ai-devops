<script setup lang="ts">
import { inputHints } from '../validation/inputHints'
import { computed, reactive, shallowRef, watch } from 'vue'
import {
  Alert,
  Button,
  Form,
  FormItem,
  Input,
  InputPassword,
  Modal,
  Select,
  Switch,
  message,
} from 'ant-design-vue'
import {
  createUser,
  updateUser,
  type Department,
  type UserRecord,
} from '../api/identity'
const props = defineProps<{
  open: boolean
  record: UserRecord | null
  departments: Department[]
}>()
const emit = defineEmits<{ close: []; saved: [] }>()
const form = reactive({
  username: '',
  display_name: '',
  department_id: '',
  password: '',
  active: true,
})
const saving = shallowRef(false)
const error = shallowRef('')
const editing = computed(() => props.record !== null)
watch(
  () => props.open,
  (open) => {
    if (!open) {
      form.password = ''
      return
    }
    Object.assign(form, {
      username: props.record?.username ?? '',
      display_name: props.record?.display_name ?? '',
      department_id: props.record?.department_id ?? '',
      active: props.record?.active ?? true,
      password: '',
    })
    error.value = ''
  },
)
function validatePassword(_rule: unknown, value: string) {
  const size = new TextEncoder().encode(value ?? '').length
  return (!value && editing.value) || (size >= 12 && size <= 72)
    ? Promise.resolve()
    : Promise.reject('密码长度必须为 12–72 字节')
}

async function save() {
  if (saving.value) return
  saving.value = true
  error.value = ''
  try {
    if (props.record)
      await updateUser(props.record.id, {
        display_name: form.display_name,
        department_id: form.department_id,
        active: form.active,
        password: form.password,
        version: props.record.version,
      })
    else
      await createUser({
        username: form.username,
        display_name: form.display_name,
        department_id: form.department_id,
        password: form.password,
      })
    message.success(
      editing.value
        ? '用户已更新，原有会话已撤销'
        : '用户已创建，请按需分配权限',
    )
    emit('saved')
    emit('close')
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : '保存失败'
  } finally {
    saving.value = false
    form.password = ''
  }
}
</script>
<template>
  <Modal
    :open="open"
    :title="editing ? '编辑用户' : '新增用户'"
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
        label="登录账号"
        name="username"
        :rules="[
          {
            required: true,
            pattern: /^[a-zA-Z0-9_.-]{3,64}$/,
            message: '请输入 3–64 位合法账号',
          },
        ]"
        :extra="inputHints.username"
        ><Input
          v-model:value="form.username"
          :disabled="editing"
          :maxlength="64"
          autocomplete="off"
      /></FormItem>
      <FormItem
        label="显示名称"
        name="display_name"
        :rules="[
          { required: true, whitespace: true, message: '请输入显示名称' },
        ]"
        :extra="inputHints.name"
        ><Input v-model:value="form.display_name" :maxlength="80"
      /></FormItem>
      <FormItem
        label="所属部门"
        name="department_id"
        :rules="[{ required: true, message: '请选择部门' }]"
        :extra="'请选择已建立且在当前授权范围内的部门。'"
        ><Select
          v-model:value="form.department_id"
          :options="departments.map((d) => ({ value: d.id, label: d.name }))"
      /></FormItem>
      <FormItem v-if="editing" label="启用账号"
        ><Switch v-model:checked="form.active"
      /></FormItem>
      <FormItem
        v-if="record?.identity_source !== 'ldap'"
        :label="editing ? '重置密码（留空保持不变）' : '初始密码'"
        name="password"
        :rules="[{ required: !editing, validator: validatePassword }]"
        :extra="inputHints.password"
        ><InputPassword
          v-model:value="form.password"
          autocomplete="new-password"
          :maxlength="72"
      /></FormItem>
      <p v-if="editing" class="muted">
        保存会撤销该用户的已有会话。账号名不可更改，不能停用当前登录账号。
      </p>
      <div class="form-actions">
        <Button :disabled="saving" @click="$emit('close')">取消</Button
        ><Button type="primary" html-type="submit" :loading="saving"
          >保存用户</Button
        >
      </div>
    </Form>
  </Modal>
</template>
