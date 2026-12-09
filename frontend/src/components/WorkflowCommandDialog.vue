<script setup lang="ts">
import { computed, reactive, shallowRef, watch } from 'vue'
import {
  Alert,
  Button,
  Form,
  FormItem,
  Modal,
  Textarea,
  message,
} from 'ant-design-vue'
import {
  command,
  type RequestDetail,
  type WorkflowTask,
  type WorkflowCommand,
  type DeliveryManifest,
} from '../api/workflow'
import { ApiError } from '../api/client'
import { deliveryFields, deliveryManifestErrors } from './deliveryManifest'
import UserSelect from './UserSelect.vue'
import AssetSelect from './assets/AssetSelect.vue'
const props = defineProps<{
  detail: RequestDetail | null
  operation: string
  decision?: string
  task: WorkflowTask | null
}>()
const emit = defineEmits<{ close: []; saved: [] }>()
const comment = shallowRef(''),
  assignees = shallowRef<string[]>([]),
  key = shallowRef(''),
  error = shallowRef(''),
  saving = shallowRef(false),
  submitted = shallowRef<WorkflowCommand | null>(null)
const fieldErrors = shallowRef<Record<string, string>>({})
const manifest = reactive<DeliveryManifest>({
  asset_ids: [],
  summary: '',
  runbook: '',
  monitoring: '',
  backup: '',
  known_issues: '',
  responsibility: '',
})
const labels: Record<string, string> = {
  submit: '提交审批',
  decide: '提交审批决定',
  claim: '认领运维任务',
  deliver: '提交交付清单',
  accept: '提交验收决定',
  cancel: '取消或申请终止',
  'confirm-termination': '确认终止与处置',
  reassign: '重新分配任务',
}
const title = computed(() => labels[props.operation] ?? '处理任务')
watch(
  () => props.operation,
  (operation) => {
    if (!operation) return
    comment.value = ''
    assignees.value = []
    key.value = crypto.randomUUID()
    error.value = ''
    fieldErrors.value = {}
    submitted.value = null
    Object.assign(manifest, {
      asset_ids: [],
      summary: '',
      runbook: '',
      monitoring: '',
      backup: '',
      known_issues: '',
      responsibility: '',
    })
  },
)
async function submit() {
  if (!props.detail || saving.value) return
  if (!submitted.value) {
    fieldErrors.value =
      props.operation === 'deliver' ? deliveryManifestErrors(manifest) : {}
    if (new TextEncoder().encode(comment.value).length > 3000)
      fieldErrors.value.comment = '意见 / 操作原因不能超过 3000 UTF-8 字节'
    if (Object.keys(fieldErrors.value).length) {
      error.value = '请补全或修改下方标红字段'
      return
    }
  }
  saving.value = true
  error.value = ''
  try {
    const payload = submitted.value ?? {
      version: props.detail.request.version ?? 0,
      task_id: props.task?.id ?? '',
      task_version: props.task?.version ?? 0,
      decision: props.decision ?? '',
      comment: comment.value,
      manifest: { ...manifest, asset_ids: [...manifest.asset_ids] },
      assignee_id: assignees.value[0] ?? '',
      idempotency_key: key.value,
    }
    submitted.value = payload
    await command(props.detail.request.id, props.operation, payload)
    message.success('操作已完成')
    emit('saved')
    emit('close')
  } catch (cause) {
    if (
      cause instanceof ApiError &&
      cause.code === 'INVALID_INPUT' &&
      Object.keys(cause.fieldErrors).length
    ) {
      fieldErrors.value = { ...cause.fieldErrors }
      submitted.value = null
      key.value = crypto.randomUUID()
    }
    error.value = Object.keys(fieldErrors.value).length
      ? Object.values(fieldErrors.value).join('；')
      : cause instanceof Error
        ? cause.message
        : '操作失败'
  } finally {
    saving.value = false
  }
}
</script>
<template>
  <Modal
    :open="!!operation"
    :title="title"
    :width="680"
    :footer="null"
    :mask-closable="false"
    :closable="!saving"
    @cancel="$emit('close')"
    ><Alert
      v-if="error"
      :message="error"
      type="error"
      class="form-alert"
    /><Alert
      v-if="submitted && error"
      type="info"
      message="可重试同一操作；若需修改内容或记录已发生变化，请关闭并刷新详情后重新操作。"
      class="form-alert"
    /><Form layout="vertical" :disabled="!!submitted" @finish="submit"
      ><p v-if="task">
        当前节点：{{ task.name }} · 任务版本 {{ task.version }}
      </p>
      <p v-if="operation === 'submit'">
        提交后固定申请内容与匹配的模板版本；找不到模板或同优先级冲突会阻止提交。
      </p>
      <p v-if="operation === 'cancel'">
        执行前直接取消；执行开始后转为待终止，由执行人确认补偿和资源处置。此操作不自动删除云资源。
      </p>
      <FormItem
        v-if="operation === 'reassign'"
        label="新处理人（须有当前节点权限且满足职责分离）"
        ><UserSelect v-model:value="assignees" /></FormItem
      ><template v-if="operation === 'deliver'"
        ><FormItem
          label="交付资产（申请部门、环境一致，未分配给个人）"
          required
          :validate-status="
            fieldErrors['manifest.asset_ids'] ? 'error' : undefined
          "
          :help="
            fieldErrors['manifest.asset_ids'] ||
            '请选择 1–20 个资源池资产或当前项目资产；验收通过后设置归属。'
          "
          ><AssetSelect
            v-model:value="manifest.asset_ids"
            multiple
            delivery
            :project-id="detail?.request.project_id"
            :environment="detail?.request.environment"
            :department-id="detail?.request.department_id" /></FormItem
        ><FormItem
          v-for="field in deliveryFields"
          :key="field.key"
          :label="field.label"
          :required="field.required"
          :validate-status="
            fieldErrors['manifest.' + field.key] ? 'error' : undefined
          "
          :help="fieldErrors['manifest.' + field.key] || field.hint"
          ><Textarea
            v-model:value="manifest[field.key]"
            :rows="3"
            :maxlength="3000"
            :placeholder="field.hint"
        /></FormItem>
        <p class="muted">
          每项文本最多 3000 UTF-8 字节（中文通常占 3
          字节），已知问题选填。只填写配置摘要和受控引用，不填写账号密码、AccessKey
          或私钥。
        </p></template
      ><FormItem
        :validate-status="fieldErrors.comment ? 'error' : undefined"
        :help="fieldErrors.comment"
        :label="
          operation === 'confirm-termination'
            ? '补偿与资源处置记录'
            : '意见 / 操作原因'
        "
        ><Textarea
          v-model:value="comment"
          :rows="3"
          :maxlength="3000" /></FormItem
    ></Form>
    <div class="form-actions">
      <Button :disabled="saving" @click="$emit('close')">取消</Button
      ><Button type="primary" :loading="saving" @click="submit">{{
        submitted && error ? '重试同一操作' : title
      }}</Button>
    </div></Modal
  >
</template>
