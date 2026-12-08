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
  message,
} from 'ant-design-vue'
import { saveGroup, type Group } from '../api/identity'
import UserSelect from './UserSelect.vue'
const props = defineProps<{ open: boolean; record: Group | null }>()
const emit = defineEmits<{ close: []; saved: [] }>()
const form = reactive({ code: '', name: '', member_ids: [] as string[] })
const saving = shallowRef(false)
const error = shallowRef('')
watch(
  () => props.open,
  (open) => {
    if (open) {
      Object.assign(form, {
        code: props.record?.code ?? '',
        name: props.record?.name ?? '',
        member_ids: [...(props.record?.member_ids ?? [])],
      })
      error.value = ''
    }
  },
)
async function save() {
  if (saving.value) return
  saving.value = true
  error.value = ''
  try {
    await saveGroup(props.record?.id, {
      ...form,
      version: props.record?.version,
    })
    message.success('用户组已保存，受影响成员需重新登录')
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
    :title="record ? '编辑用户组' : '新增用户组'"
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
        label="用户组编码"
        name="code"
        :rules="[
          {
            required: true,
            pattern: /^[a-zA-Z0-9_.-]{3,64}$/,
            message: '请输入合法编码',
          },
        ]"
        :extra="inputHints.code"
        ><Input v-model:value="form.code" :disabled="!!record" :maxlength="64"
      /></FormItem>
      <FormItem
        label="用户组名称"
        name="name"
        :rules="[{ required: true, whitespace: true, message: '请输入名称' }]"
        :extra="inputHints.name"
        ><Input v-model:value="form.name" :maxlength="80"
      /></FormItem>
      <FormItem
        label="组内成员"
        name="member_ids"
        :extra="'最多 500 个成员，支持跨部门；变更会撤销相关会话。'"
        ><UserSelect v-model:value="form.member_ids" multiple
      /></FormItem>
      <p class="muted">
        最多配置 500
        位成员。组内成员继承用户组的授权，变更成员不得扩大操作者本身的权限。
      </p>
      <div class="form-actions">
        <Button :disabled="saving" @click="$emit('close')">取消</Button
        ><Button type="primary" html-type="submit" :loading="saving"
          >保存用户组</Button
        >
      </div>
    </Form>
  </Modal>
</template>
