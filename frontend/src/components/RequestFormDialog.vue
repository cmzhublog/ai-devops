<script setup lang="ts">
import { computed, onScopeDispose, reactive, shallowRef, watch } from 'vue'
import {
  Alert,
  Button,
  Form,
  FormItem,
  Input,
  InputNumber,
  Modal,
  Select,
  Textarea,
  message,
} from 'ant-design-vue'
import { environments, listProjects, type Project } from '../api/cmdb'
import {
  requestKinds,
  saveRequest,
  type RequestDraft,
  type WorkflowRequest,
} from '../api/workflow'
const props = defineProps<{ open: boolean; record: WorkflowRequest | null }>()
const emit = defineEmits<{ close: []; saved: [] }>()
const projects = shallowRef<Project[]>([]),
  saving = shallowRef(false),
  error = shallowRef('')
const controller = new AbortController()
onScopeDispose(() => controller.abort())
const emptyForm = () => ({
  background: '',
  asset_type: '',
  quantity: 1,
  specification: '',
  network: '',
  cost_center: '',
  expires_at: '',
  acceptance_criteria: '',
  rollback_plan: '',
})
const form = reactive<RequestDraft>({
  application_scope: 'project',
  environment: 'development',
  title: '',
  kind: 'resource',
  project_id: '',
  form: emptyForm(),
})
watch(
  () => form.application_scope,
  () => {
    if (!props.record) form.project_id = ''
  },
)
const selected = computed(() =>
  projects.value.find((p) => p.id === form.project_id),
)
watch(
  () => props.open,
  async (open) => {
    if (!open) return
    Object.assign(
      form,
      props.record
        ? {
            application_scope: props.record.application_scope ?? 'project',
            environment: props.record.environment,
            title: props.record.title,
            kind: props.record.kind,
            project_id: props.record.project_id,
            form: { ...props.record.form },
            version: props.record.version,
          }
        : {
            application_scope: 'project',
            environment: 'development',
            title: '',
            kind: 'resource',
            project_id: '',
            form: emptyForm(),
            version: undefined,
          },
    )
    error.value = ''
    try {
      projects.value = (await listProjects(controller.signal)).items
    } catch (cause) {
      if (!controller.signal.aborted)
        error.value = cause instanceof Error ? cause.message : '项目加载失败'
    }
  },
)
async function save() {
  saving.value = true
  error.value = ''
  try {
    await saveRequest(props.record?.id, form)
    message.success('申请已保存为草稿，请检查后提交')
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
    :title="record ? '修改申请' : '新建申请'"
    :width="760"
    :footer="null"
    :mask-closable="false"
    :closable="!saving"
    @cancel="$emit('close')"
    ><Alert v-if="error" :message="error" type="error" /><Form
      :model="form"
      layout="vertical"
      @finish="save"
      ><FormItem
        label="标题"
        name="title"
        :rules="[{ required: true, whitespace: true }]"
        :extra="'1–120 个字符，不能全为空白。'"
        ><Input v-model:value="form.title" :maxlength="120"
      /></FormItem>
      <div class="form-grid">
        <FormItem label="申请归属" required
          ><Select
            v-model:value="form.application_scope"
            :disabled="!!record"
            :options="[
              { value: 'project', label: '项目申请' },
              { value: 'personal', label: '个人申请' },
            ]" /></FormItem
        ><FormItem label="业务类型"
          ><Select
            v-model:value="form.kind"
            :options="requestKinds"
            :disabled="!!record" /></FormItem
        ><FormItem
          v-if="form.application_scope !== 'personal'"
          label="所属项目"
          name="project_id"
          :rules="[{ required: true }]"
          ><Select
            v-model:value="form.project_id"
            :options="
              projects
                .filter((p) => !p.archived)
                .map((p) => ({
                  value: p.id,
                  label: `${p.name} · ${p.environment}`,
                }))
            "
            :disabled="!!record"
        /></FormItem>
      </div>
      <FormItem
        v-if="form.application_scope === 'personal'"
        label="环境"
        required
        ><Select
          v-model:value="form.environment"
          :disabled="!!record"
          :options="environments"
      /></FormItem>
      <p v-if="form.application_scope === 'personal'" class="muted">
        按本人所属部门审批，不关联项目；验收通过后资源单独授权本人。审批模板须配置固定运维组。
      </p>
      <p v-if="selected" class="muted">
        环境由项目确定：{{
          selected.environment
        }}；提交时服务端按可信项目配置匹配模板。
      </p>
      <FormItem
        label="业务背景"
        :name="['form', 'background']"
        :rules="[{ required: true, whitespace: true }]"
        ><Textarea
          v-model:value="form.form.background"
          :rows="3"
          :maxlength="3000"
      /></FormItem>
      <div class="form-grid">
        <FormItem label="资产类型"
          ><Input
            v-model:value="form.form.asset_type"
            :maxlength="100" /></FormItem
        ><FormItem label="数量" :extra="'1–1000 的整数，不支持小数。'"
          ><InputNumber
            v-model:value="form.form.quantity"
            :min="1"
            :max="1000"
            :precision="0" /></FormItem
        ><FormItem label="规格要求"
          ><Input
            v-model:value="form.form.specification"
            :maxlength="3000" /></FormItem
        ><FormItem label="网络需求"
          ><Input
            v-model:value="form.form.network"
            :maxlength="3000" /></FormItem
        ><FormItem label="成本中心"
          ><Input
            v-model:value="form.form.cost_center"
            :maxlength="100" /></FormItem
        ><FormItem label="预计到期时间"
          ><Input v-model:value="form.form.expires_at" type="date"
        /></FormItem>
      </div>
      <FormItem
        label="验收标准"
        :name="['form', 'acceptance_criteria']"
        :rules="[{ required: true, whitespace: true }]"
        ><Textarea
          v-model:value="form.form.acceptance_criteria"
          :rows="3"
          :maxlength="3000" /></FormItem
      ><FormItem label="回滚方案（生产变更必填）"
        ><Textarea
          v-model:value="form.form.rollback_plan"
          :rows="3"
          :maxlength="3000"
      /></FormItem>
      <p class="muted">
        申请与交付说明中不得记录口令或私钥。运维执行为人工处理，关闭申请不会自动修改或销毁云资源。
      </p>
      <div class="form-actions">
        <Button :disabled="saving" @click="$emit('close')">取消</Button
        ><Button type="primary" html-type="submit" :loading="saving"
          >保存草稿</Button
        >
      </div></Form
    ></Modal
  >
</template>
