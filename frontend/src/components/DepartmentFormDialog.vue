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
  createDepartment,
  updateDepartment,
  type Department,
} from '../api/identity'
const props = defineProps<{
  open: boolean
  record: Department | null
  departments: Department[]
}>()
const emit = defineEmits<{ close: []; saved: [] }>()
const form = reactive({ name: '', parent_id: '' })
const saving = shallowRef(false)
const error = shallowRef('')
const options = computed(() => [
  { label: '无上级部门', value: '' },
  ...props.departments
    .filter((d) => d.id !== props.record?.id)
    .map((d) => ({ label: d.name, value: d.id })),
])
watch(
  () => props.open,
  (open) => {
    if (open) {
      form.name = props.record?.name ?? ''
      form.parent_id = props.record?.parent_id ?? ''
      error.value = ''
    }
  },
)
async function save() {
  if (saving.value) return
  saving.value = true
  error.value = ''
  try {
    if (props.record)
      await updateDepartment(props.record.id, {
        ...form,
        version: props.record.version,
      })
    else await createDepartment({ ...form })
    message.success('部门已保存')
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
    :title="record ? '编辑部门' : '新增部门'"
    :footer="null"
    :closable="!saving"
    :mask-closable="false"
    @cancel="$emit('close')"
  >
    <Alert
      v-if="error"
      :message="error"
      type="error"
      class="form-alert"
      show-icon
    />
    <Form :model="form" layout="vertical" @finish="save">
      <FormItem
        label="部门名称"
        name="name"
        :rules="[
          { required: true, whitespace: true, message: '请输入部门名称' },
        ]"
        :extra="inputHints.name"
        ><Input v-model:value="form.name" :maxlength="80"
      /></FormItem>
      <FormItem
        label="上级部门"
        name="parent_id"
        :extra="'留空为顶级部门；不能选择本部门或其下级部门。'"
        ><Select v-model:value="form.parent_id" :options="options"
      /></FormItem>
      <p class="muted">
        调整层级会影响范围继承，仅具备完整管理权限的账号可以执行。系统会阻止形成部门循环。
      </p>
      <div class="form-actions">
        <Button :disabled="saving" @click="$emit('close')">取消</Button
        ><Button type="primary" html-type="submit" :loading="saving"
          >保存部门</Button
        >
      </div>
    </Form>
  </Modal>
</template>
