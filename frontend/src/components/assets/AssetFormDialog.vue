<script setup lang="ts">
import { inputHints } from '../../validation/inputHints'
import { computed, reactive, shallowRef, watch } from 'vue'
import {
  Alert,
  Button,
  Form,
  FormItem,
  Input,
  Modal,
  Select,
  Textarea,
  message,
} from 'ant-design-vue'
import {
  environments,
  statuses,
  saveAsset,
  type Asset,
  type AssetInput,
  type AssetType,
  type Project,
} from '../../api/cmdb'
import type { Department } from '../../api/identity'
import DynamicAssetFields from './DynamicAssetFields.vue'
const props = defineProps<{
  open: boolean
  record: Asset | null
  types: AssetType[]
  departments: Department[]
  projects: Project[]
}>()
const emit = defineEmits<{ close: []; saved: [] }>()
const form = reactive<AssetInput>({
  code: '',
  name: '',
  department_id: '',
  project_id: '',
  type_version_id: '',
  environment: 'development',
  status: 'registered',
  description: '',
  metadata: {},
  attributes: {},
  reason: '',
})
const metadataText = shallowRef('{}'),
  saving = shallowRef(false),
  error = shallowRef('')
const selected = computed(() =>
  props.types.find((type) => type.version_id === form.type_version_id),
)
const projectOptions = computed(() =>
  props.projects
    .filter(
      (p) =>
        !p.archived &&
        p.department_id === form.department_id &&
        p.environment === form.environment,
    )
    .map((p) => ({ label: p.name, value: p.id })),
)
watch(
  () => props.open,
  (open) => {
    if (!open) return
    Object.assign(
      form,
      props.record
        ? {
            code: props.record.code,
            name: props.record.name,
            department_id: props.record.department_id,
            project_id: props.record.project_id,
            type_version_id: props.record.type_version_id,
            environment: props.record.environment,
            status: props.record.status,
            description: props.record.description,
            metadata: { ...props.record.metadata },
            attributes: { ...props.record.attributes },
            reason: '',
            version: props.record.version,
          }
        : {
            code: '',
            name: '',
            department_id: '',
            project_id: '',
            type_version_id: '',
            environment: 'development',
            status: 'registered',
            description: '',
            metadata: {},
            attributes: {},
            reason: '',
            version: undefined,
          },
    )
    metadataText.value = JSON.stringify(form.metadata, null, 2)
    error.value = ''
  },
)
async function save() {
  if (saving.value) return
  saving.value = true
  error.value = ''
  try {
    const metadata: unknown = JSON.parse(metadataText.value)
    if (!metadata || typeof metadata !== 'object' || Array.isArray(metadata))
      throw new Error('公共信息必须为 JSON 对象')
    await saveAsset(props.record?.id, {
      ...form,
      metadata: metadata as Record<string, unknown>,
    })
    message.success('资产已保存，变更历史已记录')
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
    :title="record ? '编辑资产' : '登记资产'"
    :width="760"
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
    <Form :model="form" layout="vertical" @finish="save">
      <div class="form-grid">
        <FormItem
          label="资产编码"
          name="code"
          :rules="[
            {
              required: true,
              pattern: /^[a-zA-Z0-9_.-]{3,64}$/,
              message: '请输入 3–64 位有效编码',
            },
          ]"
          :extra="inputHints.code"
          ><Input v-model:value="form.code" :disabled="!!record"
        /></FormItem>
        <FormItem
          label="资产名称"
          name="name"
          :rules="[{ required: true, whitespace: true }]"
          :extra="inputHints.name"
          ><Input v-model:value="form.name" :maxlength="80"
        /></FormItem>
        <FormItem
          label="类型版本"
          name="type_version_id"
          :rules="[{ required: true }]"
          ><Select
            v-model:value="form.type_version_id"
            :options="
              types
                .filter(
                  (t) => t.active && (!record || t.code === record.type_code),
                )
                .map((t) => ({
                  value: t.version_id,
                  label: `${t.name} · v${t.version}`,
                }))
            "
            @change="!record && (form.attributes = {})"
        /></FormItem>
        <FormItem
          label="负责部门"
          name="department_id"
          :rules="[{ required: true }]"
          :extra="'请选择已建立且在当前授权范围内的部门。'"
          ><Select
            v-model:value="form.department_id"
            :disabled="!!record"
            :options="departments.map((d) => ({ value: d.id, label: d.name }))"
            @change="form.project_id = ''"
        /></FormItem>
        <FormItem label="环境"
          ><Select
            v-model:value="form.environment"
            :options="environments"
            @change="form.project_id = ''"
        /></FormItem>
        <FormItem label="所属项目"
          ><Select
            :value="form.project_id || undefined"
            :options="projectOptions"
            allow-clear
            @update:value="
              form.project_id = typeof $event === 'string' ? $event : ''
            "
        /></FormItem>
        <FormItem label="生命周期"
          ><Select v-model:value="form.status" :options="statuses"
        /></FormItem>
      </div>
      <FormItem label="描述"
        ><Textarea v-model:value="form.description" :maxlength="4000" :rows="2"
      /></FormItem>
      <h3>类型属性</h3>
      <div v-if="selected" class="form-grid">
        <DynamicAssetFields
          v-model="form.attributes"
          :schema="selected.schema"
        />
      </div>
      <FormItem label="公共运维信息（JSON）"
        ><Textarea
          v-model:value="metadataText"
          :rows="5"
          placeholder='{"business_owner":"负责人","cost_center":"成本中心"}'
      /></FormItem>
      <p class="muted">
        支持负责人、标签 tags（数组）、成本中心 cost_center、到期日期
        expiry_date、SLA、Runbook 与备份引用等公共字段。口令和密钥只能记录
        secret_reference，不填写明文凭据。
      </p>
      <FormItem
        label="变更原因"
        name="reason"
        :rules="[{ required: true, whitespace: true }]"
        :extra="inputHints.reason"
        ><Input v-model:value="form.reason" :maxlength="500"
      /></FormItem>
      <div class="form-actions">
        <Button :disabled="saving" @click="$emit('close')">取消</Button
        ><Button type="primary" html-type="submit" :loading="saving"
          >保存资产</Button
        >
      </div>
    </Form>
  </Modal>
</template>
