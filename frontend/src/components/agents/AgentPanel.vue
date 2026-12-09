<script setup lang="ts">
import { computed, onScopeDispose, shallowRef, watch } from 'vue'
import {
  Alert,
  Button,
  Checkbox,
  Descriptions,
  DescriptionsItem,
  Form,
  FormItem,
  Input,
  Modal,
  Space,
  Table,
  Tag,
  message,
} from 'ant-design-vue'
import type { Asset } from '../../api/cmdb'
import {
  getAssetAgent,
  getAgentMetrics,
  createEnrollment,
  changeAgentStatus,
  type Agent,
  type AgentLatest,
  type MetricSample,
  type EnrollmentBundle,
} from '../../api/agents'
const props = defineProps<{ asset: Asset | null; capabilities: string[] }>()
const emit = defineEmits<{ close: [] }>()
const agent = shallowRef<Agent | null>(null),
  metrics = shallowRef<AgentLatest | null>(null),
  error = shallowRef(''),
  reason = shallowRef(''),
  reset = shallowRef(false),
  loading = shallowRef(false),
  saving = shallowRef(false),
  bundle = shallowRef<EnrollmentBundle | null>(null)
const can = (action: string) => props.capabilities.includes('agent.' + action)
let controller: AbortController | undefined
let timer: ReturnType<typeof setTimeout> | undefined
let generation = 0
function stop() {
  generation++
  controller?.abort()
  clearTimeout(timer)
}
async function load() {
  const target = props.asset
  if (!target) return
  const current = ++generation
  controller?.abort()
  controller = new AbortController()
  clearTimeout(timer)
  loading.value = true
  try {
    const result = can('read')
      ? await getAssetAgent(target.id, controller.signal)
      : { agent: null }
    if (current !== generation) return
    agent.value = result.agent
    if (result.agent && can('metrics.read')) {
      const latest = await getAgentMetrics(target.id, controller.signal)
      if (current !== generation) return
      metrics.value = latest
    } else metrics.value = null
    error.value = ''
  } catch (cause) {
    if (!controller.signal.aborted && current === generation)
      error.value =
        cause instanceof Error ? cause.message : 'Agent 状态加载失败'
  } finally {
    if (current === generation) {
      loading.value = false
      timer = setTimeout(load, 15000)
    }
  }
}
watch(
  () => props.asset,
  (asset) => {
    stop()
    agent.value = null
    metrics.value = null
    bundle.value = null
    error.value = ''
    reason.value = ''
    reset.value = false
    if (asset) void load()
  },
  { immediate: true },
)
onScopeDispose(stop)
async function enroll() {
  if (!props.asset || saving.value) return
  if (!reason.value.trim()) {
    error.value = '请填写注册原因'
    return
  }
  saving.value = true
  error.value = ''
  bundle.value = null
  try {
    bundle.value = await createEnrollment(props.asset.id, {
      version: props.asset.version,
      reason: reason.value,
      allow_rebind: reset.value,
    })
    message.success('单机注册配置已生成，请在有效期内下载并交付给对应服务器')
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : '注册配置生成失败'
  } finally {
    saving.value = false
  }
}
function download() {
  if (!bundle.value) return
  const url = URL.createObjectURL(
    new Blob([JSON.stringify(bundle.value, null, 2)], {
      type: 'application/json',
    }),
  )
  const link = document.createElement('a')
  link.href = url
  link.download = 'enrollment.json'
  link.click()
  setTimeout(() => URL.revokeObjectURL(url), 1000)
}
function status(action: 'confirm' | 'revoke') {
  const target = props.asset,
    current = agent.value
  if (!target || !current || saving.value) return
  if (!reason.value.trim()) {
    error.value = '请填写操作原因'
    return
  }
  Modal.confirm({
    title:
      action === 'confirm'
        ? '确认这台服务器与资产对应？'
        : '吊销这台 Agent 的身份？',
    content:
      action === 'confirm'
        ? '请核对主机名、机器 ID 和来源摘要。确认后允许接收监控。'
        : '旧证书将不能继续上报。重装需重新生成注册配置并核验。',
    onOk: async () => {
      saving.value = true
      try {
        await changeAgentStatus(target.id, action, {
          version: current.version,
          reason: reason.value,
        })
        bundle.value = null
        await load()
        message.success('Agent 状态已更新')
      } catch (cause) {
        error.value = cause instanceof Error ? cause.message : '操作失败'
        throw cause
      } finally {
        saving.value = false
      }
    },
  })
}
const columns = [
  { title: '指标', dataIndex: 'name' },
  { title: '设备 / 挂载点', dataIndex: 'device' },
  { title: '值', key: 'value' },
]
const metricRows = computed(() =>
  (metrics.value?.sample?.samples ?? []).map((row) => ({
    ...row,
    key: row.name + ':' + row.device,
  })),
)
function metricValue(row: MetricSample) {
  if (row.name.endsWith('_ratio')) return (row.value * 100).toFixed(1) + '%'
  if (row.name.endsWith('_bytes')) {
    const units = ['B', 'KiB', 'MiB', 'GiB', 'TiB']
    let value = row.value,
      index = 0
    while (value >= 1024 && index < units.length - 1) {
      value /= 1024
      index++
    }
    return value.toFixed(1) + ' ' + units[index]
  }
  return Number.isInteger(row.value) ? String(row.value) : row.value.toFixed(2)
}
const stateLabels: Record<string, string> = {
  PENDING: '待确认绑定',
  ACTIVE: '已确认',
  REVOKED: '已吊销',
}
</script>
<template>
  <Modal
    :open="!!asset"
    :title="`Agent · ${asset?.name ?? ''}`"
    :width="920"
    :footer="null"
    :mask-closable="false"
    :closable="!saving"
    @cancel="emit('close')"
  >
    <Alert v-if="error" :message="error" type="error" />
    <Space
      ><Button :loading="loading" :disabled="saving" @click="load"
        >刷新状态</Button
      ><Tag v-if="agent"
        >{{ stateLabels[agent.status] }} ·
        {{ agent.online ? '在线' : '离线 / 待上线' }}</Tag
      ></Space
    >
    <Descriptions v-if="agent" :column="2" bordered class="form-alert">
      <DescriptionsItem label="机器 ID" :span="2">{{
        agent.agent_id
      }}</DescriptionsItem><DescriptionsItem label="安装身份">{{
        agent.installation_id
      }}</DescriptionsItem
      ><DescriptionsItem label="身份代次">{{
        agent.identity_epoch
      }}</DescriptionsItem
      ><DescriptionsItem label="主机名">{{ agent.hostname }}</DescriptionsItem
      ><DescriptionsItem label="平台"
        >{{ agent.platform }} / {{ agent.architecture }}</DescriptionsItem
      ><DescriptionsItem label="版本">{{
        agent.agent_version
      }}</DescriptionsItem
      ><DescriptionsItem label="最近心跳">{{
        agent.last_seen ?? '尚未上报'
      }}</DescriptionsItem
      ><DescriptionsItem label="来源">{{ agent.source_kind }}</DescriptionsItem
      ><DescriptionsItem label="来源摘要" :span="2">{{
        agent.source_digest
      }}</DescriptionsItem>
    </Descriptions>
    <p v-else class="muted">
      尚未注册 Agent，或当前身份没有 Agent 状态读取权限。
    </p>
    <Form
      :model="{ reason, reset }"
      layout="vertical"
      :disabled="saving"
      @finish="enroll"
    >
      <FormItem
        label="注册 / 状态操作原因"
        extra="1–500 UTF-8 字节。首次注册后需核对机器信息并确认绑定。"
        ><Input v-model:value="reason" :maxlength="500"
      /></FormItem>
      <Checkbox
        v-if="can('rebind') && agent?.status === 'REVOKED'"
        v-model:checked="reset"
        >明确重新绑定（旧身份保持失效）</Checkbox
      >
      <Space>
        <Button
          v-if="can('enroll') && (!agent || agent.status === 'REVOKED')"
          html-type="submit"
          type="primary"
          :loading="saving"
          >生成单机注册配置</Button
        >
        <Button
          v-if="can('confirm') && agent?.status === 'PENDING'"
          type="primary"
          :disabled="saving"
          @click="status('confirm')"
          >核验并确认绑定</Button
        >
        <Button
          v-if="can('revoke') && agent && agent.status !== 'REVOKED'"
          danger
          :disabled="saving"
          @click="status('revoke')"
          >吊销身份</Button
        >
      </Space></Form
    >
    <Alert
      v-if="bundle"
      type="warning"
      class="form-alert"
      :message="`注册配置仅对应本资产，有效期至 ${bundle.expires_at}。含一次性令牌，请安全交付并在安装后删除。`"
    />
    <Button v-if="bundle" @click="download">下载 enrollment.json</Button>
    <h3>最新监控</h3>
    <p class="muted">
      当前版本提供最新快照。历史趋势、文件/配置写入和后台自更新尚未开放。
    </p>
    <template v-if="metrics?.sample"
      ><Alert
        v-if="metrics.stale"
        type="warning"
        message="数据已过期或 Agent 未处于有效在线状态，不能代表当前实时值。" />
      <p>
        采集时间：{{ metrics.sample.collected_at }} · 已丢弃批次：{{
          metrics.sample.dropped
        }}
      </p>
      <Alert
        v-if="metrics.sample.errors.length"
        type="warning"
        :message="'部分采集项不可用：' + metrics.sample.errors.join('、')"
    /></template>
    <Table
      :columns="columns"
      :data-source="metricRows"
      row-key="key"
      :pagination="{ pageSize: 12 }"
      :loading="loading"
      ><template #bodyCell="{ column, record }"
        ><span v-if="column.key === 'value'">{{
          metricValue(record as MetricSample)
        }}</span></template
      ></Table
    >
  </Modal>
</template>
