<script setup lang="ts">
import { shallowRef, watch } from 'vue'
import { Alert, Button, Modal, Textarea, message } from 'ant-design-vue'
import { importAssets, type AssetInput } from '../../api/cmdb'
const props = defineProps<{ open: boolean }>()
const emit = defineEmits<{ close: []; saved: [] }>()
const text = shallowRef('[]'),
  error = shallowRef(''),
  pending = shallowRef(false)
watch(
  () => props.open,
  () => {
    text.value = '[]'
    error.value = ''
  },
)
async function submit() {
  pending.value = true
  error.value = ''
  try {
    const parsed: unknown = JSON.parse(text.value)
    if (!Array.isArray(parsed)) throw new Error('请输入资产对象数组')
    await importAssets(parsed as AssetInput[])
    message.success('全部资产已导入')
    emit('saved')
    emit('close')
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : '导入失败'
  } finally {
    pending.value = false
  }
}
</script>
<template>
  <Modal
    :open="open"
    title="导入资产"
    :footer="null"
    :closable="!pending"
    :mask-closable="false"
    @cancel="$emit('close')"
    ><p>
      粘贴符合 AssetInput 契约的 JSON 数组，单批最多 20 条且请求不超过 32
      KiB。全部校验通过才提交；字段与登记表单一致，必须填写变更原因。
    </p>
    <Alert
      v-if="error"
      :message="error"
      type="error"
      class="form-alert"
    /><Textarea v-model:value="text" :rows="14" aria-label="导入资产 JSON" />
    <div class="form-actions">
      <Button :disabled="pending" @click="$emit('close')">取消</Button
      ><Button type="primary" :loading="pending" @click="submit"
        >校验并导入</Button
      >
    </div></Modal
  >
</template>
