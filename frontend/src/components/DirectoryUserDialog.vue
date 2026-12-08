<script setup lang="ts">
import { inputHints } from '../validation/inputHints'
import { reactive, shallowRef, watch } from 'vue'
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
  createDirectoryUser,
  directoryStatus,
  type Department,
} from '../api/identity'
const props = defineProps<{ open: boolean; departments: Department[] }>()
const emit = defineEmits<{ close: []; saved: [] }>()
const form = reactive({ username: '', department_id: '' })
const enabled = shallowRef(false),
  saving = shallowRef(false),
  error = shallowRef('')
watch(
  () => props.open,
  async (open) => {
    if (!open) return
    enabled.value = false
    form.username = ''
    form.department_id = ''
    error.value = ''
    try {
      enabled.value = (await directoryStatus()).enabled
    } catch (cause) {
      error.value = cause instanceof Error ? cause.message : '目录状态不可用'
    }
  },
)
async function submit() {
  saving.value = true
  try {
    await createDirectoryUser(form.username, form.department_id)
    message.success('目录用户已导入，请按需分配权限')
    emit('saved')
    emit('close')
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : '导入失败'
  } finally {
    saving.value = false
  }
}
</script>
<template>
  <Modal
    :open="open"
    title="导入 LDAP 用户"
    :footer="null"
    :mask-closable="false"
    :closable="!saving"
    @cancel="$emit('close')"
    ><Alert
      v-if="!enabled"
      type="info"
      message="LDAP 暂未配置。请先由部署管理员配置 LDAPS 地址、CA 和只读查询账号；不要在此填写服务凭据。"
      class="form-alert"
    /><Alert v-if="error" :message="error" type="error" /><Form
      :model="form"
      layout="vertical"
      @finish="submit"
      ><FormItem
        label="LDAP 登录名"
        name="username"
        :rules="[{ required: true, pattern: /^[a-zA-Z0-9_.-]{3,64}$/ }]"
        :extra="inputHints.username"
        ><Input v-model:value="form.username" :maxlength="64" /></FormItem
      ><FormItem
        label="负责部门"
        name="department_id"
        :rules="[{ required: true }]"
        :extra="'请选择已建立且在当前授权范围内的部门。'"
        ><Select
          v-model:value="form.department_id"
          :options="departments.map((d) => ({ value: d.id, label: d.name }))"
      /></FormItem>
      <p class="muted">
        服务端从 LDAP
        查询显示名并固定不可变身份标识。不会合并同名本地账号，不自动授予角色；密码由目录验证，本系统不能重置。
      </p>
      <div class="form-actions">
        <Button :disabled="saving" @click="$emit('close')">取消</Button
        ><Button
          type="primary"
          html-type="submit"
          :disabled="!enabled"
          :loading="saving"
          >查询并导入</Button
        >
      </div></Form
    ></Modal
  >
</template>
