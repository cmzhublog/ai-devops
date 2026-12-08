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
import { listPermissions, saveRole, type Role } from '../api/identity'
const props = defineProps<{ open: boolean; record: Role | null }>()
const emit = defineEmits<{ close: []; saved: [] }>()
const form = reactive({ code: '', name: '', permissions: [] as string[] })
const permissions = shallowRef<string[]>([])
const saving = shallowRef(false)
const error = shallowRef('')
const options = computed(() =>
  permissions.value.map((code) => ({ value: code, label: code })),
)
watch(
  () => props.open,
  async (open) => {
    if (!open) return
    Object.assign(form, {
      code: props.record?.code ?? '',
      name: props.record?.name ?? '',
      permissions: [...(props.record?.permissions ?? [])],
    })
    error.value = ''
    try {
      permissions.value = (await listPermissions()).items
    } catch (cause) {
      error.value = cause instanceof Error ? cause.message : '权限目录加载失败'
    }
  },
)
async function save() {
  if (saving.value) return
  saving.value = true
  error.value = ''
  try {
    await saveRole(props.record?.id, {
      ...form,
      version: props.record?.version,
    })
    message.success('角色已保存，受影响用户需重新登录')
    emit('saved')
    emit('close')
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : '保存失败'
  } finally {
    saving.value = false
  }
}
</script>
<template>
  <Modal
    :open="open"
    :title="record ? '编辑角色' : '新增角色'"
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
        label="角色编码"
        name="code"
        :rules="[
          {
            required: true,
            pattern: /^[a-zA-Z0-9_.-]{3,64}$/,
            message: '请输入 3–64 位字母、数字或点、下划线、短横线',
          },
        ]"
        :extra="inputHints.code"
        ><Input v-model:value="form.code" :disabled="!!record" :maxlength="64"
      /></FormItem>
      <FormItem
        label="角色名称"
        name="name"
        :rules="[
          { required: true, whitespace: true, message: '请输入角色名称' },
        ]"
        :extra="inputHints.name"
        ><Input v-model:value="form.name" :maxlength="80"
      /></FormItem>
      <FormItem label="操作权限" name="permissions"
        ><Select
          v-model:value="form.permissions"
          mode="multiple"
          :options="options"
          show-search
          placeholder="选择角色允许执行的操作"
      /></FormItem>
      <p class="muted">
        只能配置自己拥有的全局权限。角色定义不直接授予访问能力，需在授权绑定中指定对象和数据范围。
      </p>
      <div class="form-actions">
        <Button :disabled="saving" @click="$emit('close')">取消</Button
        ><Button type="primary" html-type="submit" :loading="saving"
          >保存角色</Button
        >
      </div>
    </Form>
  </Modal>
</template>
