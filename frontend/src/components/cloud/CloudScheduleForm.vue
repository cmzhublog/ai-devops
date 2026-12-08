<script setup lang="ts">
import { reactive, shallowRef, watch } from 'vue'
import {
  Alert,
  Button,
  Form,
  FormItem,
  Input,
  Modal,
  Select,
  Switch,
  message,
} from 'ant-design-vue'
import {
  saveCloudSchedule,
  type CloudAccount,
  type CloudSchedule,
  type CloudScheduleInput,
} from '../../api/cloud'
const props = defineProps<{
  open: boolean
  record: CloudSchedule | null
  accounts: CloudAccount[]
  canRun: boolean
}>()
const emit = defineEmits<{ close: []; saved: [] }>()
const saving = shallowRef(false),
  error = shallowRef('')
const form = reactive<CloudScheduleInput>({
  name: '',
  account_id: '',
  type_code: 'ecs',
  cron_expression: '0 */6 * * *',
  timezone: 'Asia/Shanghai',
  enabled: false,
})
watch(
  () => props.open,
  (open) => {
    if (!open) return
    const row = props.record
    Object.assign(
      form,
      row
        ? {
            name: row.name,
            account_id: row.account_id,
            type_code: row.type_code,
            cron_expression: row.cron_expression,
            timezone: row.timezone,
            enabled: row.enabled,
            version: row.version,
          }
        : {
            name: '',
            account_id: '',
            type_code: 'ecs',
            cron_expression: '0 */6 * * *',
            timezone: 'Asia/Shanghai',
            enabled: false,
            version: undefined,
          },
    )
    error.value = ''
  },
)
const presets = [
  { value: '*/15 * * * *', label: '每 15 分钟' },
  { value: '0 * * * *', label: '每小时整点' },
  { value: '0 */6 * * *', label: '每 6 小时' },
  { value: '0 2 * * *', label: '每天 02:00' },
  { value: '0 2 * * 1', label: '每周一 02:00' },
]
function preset(value: unknown) {
  if (typeof value === 'string') form.cron_expression = value
}
async function save() {
  if (saving.value || !props.open) return
  saving.value = true
  error.value = ''
  try {
    await saveCloudSchedule(props.record?.id, {
      ...form,
      name: form.name.trim(),
    })
    message.success('定时计划已保存')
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
    :title="record ? '编辑定时同步' : '新增定时同步'"
    :footer="null"
    :closable="!saving"
    :mask-closable="false"
    @cancel="$emit('close')"
  >
    <Alert v-if="error" :message="error" type="error" class="form-alert" />
    <Form :model="form" layout="vertical" :disabled="saving" @finish="save">
      <FormItem
        label="名称"
        name="name"
        extra="1–80 个字符，不能全为空白。"
        :rules="[
          { required: true, whitespace: true, message: '请输入计划名称' },
        ]"
        ><Input
          v-model:value="form.name"
          :maxlength="80"
          placeholder="例如 泰国 ECS 每日同步"
      /></FormItem>
      <FormItem
        label="云账号"
        name="account_id"
        extra="账号和资源类型创建后固定；停用的账号不会执行。"
        :rules="[{ required: true, message: '请选择云账号' }]"
        ><Select
          v-model:value="form.account_id"
          :disabled="!!record"
          :options="
            accounts.map((account) => ({
              value: account.id,
              label: `${account.name} · ${account.region}${account.enabled ? '' : ' · 已停用'}`,
            }))
          "
          placeholder="请选择云账号"
      /></FormItem>
      <FormItem
        label="资源类型"
        name="type_code"
        :rules="[{ required: true, message: '请选择资源类型' }]"
        ><Select
          v-model:value="form.type_code"
          :disabled="!!record"
          :options="[
            { value: 'ecs', label: 'ECS 云服务器' },
            { value: 'rds', label: 'RDS 云数据库' },
          ]"
      /></FormItem>
      <FormItem label="快捷配置"
        ><Select
          placeholder="选择常用周期，或在下方自定义"
          :options="presets"
          @change="preset"
      /></FormItem>
      <FormItem
        label="Cron 表达式"
        name="cron_expression"
        extra="五段：分 时 日 月 周。例如 0 2 * * * 为每天 02:00，*/15 * * * * 为每 15 分钟。最小粒度为分钟，不支持秒或 @every；日期与星期同时限定时按标准 Cron 的“或”规则匹配。"
        :rules="[
          {
            required: true,
            whitespace: true,
            message: '请输入五段 Cron 表达式',
          },
        ]"
        ><Input
          v-model:value="form.cron_expression"
          :maxlength="128"
          placeholder="0 2 * * *"
      /></FormItem>
      <FormItem
        label="时区"
        name="timezone"
        extra="IANA 时区，例如 Asia/Shanghai（北京时间）、UTC；夏令时按所选时区规则处理，不使用浏览器或宿主机的默认时区。"
        :rules="[{ required: true, message: '请输入 IANA 时区' }]"
        ><Input
          v-model:value="form.timezone"
          :maxlength="64"
          placeholder="Asia/Shanghai"
      /></FormItem>
      <FormItem
        label="启用"
        :extra="
          canRun
            ? '新计划默认停用；启用后按下次计划时间开始，不立即执行。保存者成为执行身份，每次触发重新检查其权限。'
            : '启用还需要“运行云同步”权限；您可以保存停用计划或删除计划。'
        "
        ><Switch
          v-model:checked="form.enabled"
          :disabled="!canRun && !form.enabled"
      /></FormItem>
      <Alert
        type="info"
        message="定时拉取只生成待确认差异，不自动入库。有未结束或待确认任务时跳过；停机错过的时间合并为一次触发，不逐次补跑。停用或删除计划不取消已创建的同步任务。"
        class="form-alert"
      />
      <div class="form-actions">
        <Button :disabled="saving" @click="$emit('close')">取消</Button
        ><Button type="primary" html-type="submit" :loading="saving"
          >保存</Button
        >
      </div>
    </Form>
  </Modal>
</template>
