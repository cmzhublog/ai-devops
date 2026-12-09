<script setup lang="ts">
import { computed, shallowRef, watch } from 'vue'
import {
  Alert,
  Button,
  Descriptions,
  DescriptionsItem,
  Drawer,
  Space,
  Spin,
  Table,
  Tag,
  Timeline,
  TimelineItem,
} from 'ant-design-vue'
import { getRequest, stateLabels, type WorkflowTask } from '../api/workflow'
import type { User } from '../api/identity'
import { useDetails } from '../composables/useDetails'
import WorkflowCommandDialog from './WorkflowCommandDialog.vue'
const props = defineProps<{
  id: string | null
  user: User
  capabilities: string[]
}>()
const emit = defineEmits<{ close: []; changed: [] }>()
const detail = useDetails(getRequest),
  operation = shallowRef(''),
  decision = shallowRef(''),
  task = shallowRef<WorkflowTask | null>(null)
watch(
  () => props.id,
  (id) => {
    operation.value = ''
    if (id) void detail.show(id)
    else detail.close()
  },
)
const r = computed(() => detail.record.value?.request),
  can = (action: string) => props.capabilities.includes(action)
const mine = computed(
  () =>
    detail.record.value?.tasks.filter(
      (t) =>
        t.instance_id === r.value?.instance_id &&
        t.node_state === 'ACTIVE' &&
        t.assignee_id === props.user.id &&
        ['PENDING', 'CLAIMED'].includes(t.state),
    ) ?? [],
)
const editableOwner = computed(() => r.value?.applicant_id === props.user.id)
const activeStates = [
  'DRAFT',
  'RETURNED',
  'IN_APPROVAL',
  'APPROVED',
  'FULFILLING',
  'WAITING_ACCEPTANCE',
]
const canConfirmTermination = computed(
  () =>
    r.value?.status === 'TERMINATION_PENDING' &&
    can('request.fulfillment.execute') &&
    detail.record.value?.tasks.some(
      (t) =>
        t.instance_id === r.value?.instance_id &&
        t.kind === 'execution' &&
        t.assignee_id === props.user.id &&
        ['CLAIMED', 'COMPLETED'].includes(t.state),
    ),
)
function act(op: string, selected: WorkflowTask | null = null, value = '') {
  task.value = selected
  decision.value = value
  operation.value = op
}
async function refreshed() {
  if (props.id) await detail.show(props.id)
  emit('changed')
}
const columns = [
  { title: '轮次', dataIndex: 'revision' },
  { title: '节点', dataIndex: 'name' },
  { title: '处理人', dataIndex: 'assignee_name' },
  { title: '状态', dataIndex: 'state' },
  { title: '决定', dataIndex: 'decision' },
  { title: '意见', dataIndex: 'comment' },
  { title: '操作', key: 'actions' },
]
</script>
<template>
  <Drawer
    :open="!!id"
    title="申请详情与处理轨迹"
    :width="1000"
    @close="$emit('close')"
    ><Spin :spinning="detail.pending.value"
      ><Alert
        v-if="detail.error.value"
        :message="detail.error.value"
        type="error"
      />
      <template v-if="r && detail.record.value"
        ><div class="page-heading">
          <div>
            <h2>{{ r.title }}</h2>
            <p class="muted">
              {{ r.code }} · 修订 {{ r.revision }} · 版本 {{ r.version }}
            </p>
            <Tag>{{ stateLabels[r.status] ?? r.status }}</Tag>
          </div>
          <Space wrap
            ><Button @click="refreshed">刷新详情</Button
            ><Button
              v-if="
                editableOwner &&
                can('request.submit') &&
                ['DRAFT', 'RETURNED'].includes(r.status)
              "
              type="primary"
              @click="act('submit')"
              >提交审批</Button
            ><Button
              v-if="
                editableOwner &&
                can('request.submit') &&
                activeStates.includes(r.status)
              "
              danger
              @click="act('cancel')"
              >{{
                ['FULFILLING', 'WAITING_ACCEPTANCE'].includes(r.status)
                  ? '申请终止'
                  : '取消申请'
              }}</Button
            ><Button
              v-if="canConfirmTermination"
              danger
              @click="act('confirm-termination')"
              >确认终止处置</Button
            ></Space
          >
        </div>
        <Descriptions :column="2" bordered
          ><DescriptionsItem label="环境">{{ r.environment }}</DescriptionsItem
          ><DescriptionsItem label="申请归属">{{
            r.application_scope === 'personal' ? '个人申请' : '项目申请'
          }}</DescriptionsItem
          ><DescriptionsItem label="业务类型">{{ r.kind }}</DescriptionsItem
          ><DescriptionsItem label="业务背景" :span="2">{{
            r.form.background
          }}</DescriptionsItem
          ><DescriptionsItem label="资源类型">{{
            r.form.asset_type || '—'
          }}</DescriptionsItem
          ><DescriptionsItem label="数量">{{
            r.form.quantity
          }}</DescriptionsItem
          ><DescriptionsItem label="规格要求" :span="2">{{
            r.form.specification || '—'
          }}</DescriptionsItem
          ><DescriptionsItem label="网络">{{
            r.form.network || '—'
          }}</DescriptionsItem
          ><DescriptionsItem label="成本中心">{{
            r.form.cost_center || '—'
          }}</DescriptionsItem
          ><DescriptionsItem label="预计到期">{{
            r.form.expires_at || '—'
          }}</DescriptionsItem
          ><DescriptionsItem label="验收标准">{{
            r.form.acceptance_criteria
          }}</DescriptionsItem
          ><DescriptionsItem label="回滚方案" :span="2">{{
            r.form.rollback_plan || '—'
          }}</DescriptionsItem></Descriptions
        >
        <section
          v-for="blocked in detail.record.value.blocked_nodes"
          :key="blocked.id"
          class="workflow-step"
        >
          <Alert
            type="warning"
            :message="`${blocked.name}：没有符合当前资格的处理人，流程已暂停。`"
            description="请检查候选组成员、账号启用状态、节点与申请读取权限、部门范围及自审限制。修正后由流程管理员指定有效处理人恢复；修改模板不会自动改变当前实例。"
          /><Button
            v-if="
              can('workflow.manage') &&
              blocked.kind !== 'acceptance' &&
              blocked.instance_id === r.instance_id
            "
            @click="act('reassign')"
            >指定有效处理人</Button
          >
        </section>
        <section v-for="item in mine" :key="item.id" class="workflow-step">
          <h3>{{ item.name }}</h3>
          <p class="muted">
            {{
              item.mode === 'all'
                ? '会签：所有必要参与人均须同意'
                : '或签 / 单人处理'
            }}
            · 截止 {{ new Date(item.due_at).toLocaleString() }}
          </p>
          <Space v-if="r.status !== 'TERMINATION_PENDING'" wrap
            ><template
              v-if="
                item.kind === 'approval' &&
                item.state === 'PENDING' &&
                can('workflow.task.approve')
              "
              ><Button type="primary" @click="act('decide', item, 'approve')"
                >同意</Button
              ><Button @click="act('decide', item, 'return')">退回修改</Button
              ><Button danger @click="act('decide', item, 'reject')"
                >拒绝</Button
              ></template
            ><Button
              v-if="
                item.kind === 'execution' &&
                item.state === 'PENDING' &&
                can('request.fulfillment.execute')
              "
              type="primary"
              @click="act('claim', item)"
              >认领执行</Button
            ><Button
              v-if="
                item.kind === 'execution' &&
                item.state === 'CLAIMED' &&
                can('request.fulfillment.execute')
              "
              type="primary"
              @click="act('deliver', item)"
              >提交交付</Button
            ><template
              v-if="
                item.kind === 'acceptance' && can('request.delivery.accept')
              "
              ><Button type="primary" @click="act('accept', item, 'approve')"
                >验收通过</Button
              ><Button @click="act('accept', item, 'rework')"
                >退回运维返工</Button
              ></template
            ></Space
          >
        </section>
        <h3>任务与审批记录</h3>
        <Table
          :columns="columns"
          :data-source="detail.record.value.tasks"
          size="small"
          row-key="id"
          :scroll="{ x: 800 }"
          ><template #bodyCell="{ column, record }"
            ><Button
              v-if="
                column.key === 'actions' &&
                can('workflow.manage') &&
                record.node_state === 'ACTIVE' &&
                record.state === 'PENDING' &&
                record.kind !== 'acceptance' &&
                r.status !== 'TERMINATION_PENDING'
              "
              type="link"
              @click="act('reassign', record as WorkflowTask)"
              >重新分配</Button
            ></template
          ></Table
        >
        <h3>交付版本</h3>
        <section
          v-for="delivery in detail.record.value.deliveries"
          :key="delivery.id"
          class="workflow-step"
        >
          <h4>
            交付 v{{ delivery.version }} ·
            {{ new Date(delivery.created_at).toLocaleString() }}
          </h4>
          <Descriptions :column="1" bordered
            ><DescriptionsItem label="摘要">{{
              delivery.manifest.summary
            }}</DescriptionsItem
            ><DescriptionsItem label="资产 ID">{{
              delivery.manifest.asset_ids.join('、')
            }}</DescriptionsItem
            ><DescriptionsItem label="Runbook">{{
              delivery.manifest.runbook
            }}</DescriptionsItem
            ><DescriptionsItem label="监控">{{
              delivery.manifest.monitoring
            }}</DescriptionsItem
            ><DescriptionsItem label="备份">{{
              delivery.manifest.backup
            }}</DescriptionsItem
            ><DescriptionsItem label="责任归属">{{
              delivery.manifest.responsibility
            }}</DescriptionsItem
            ><DescriptionsItem label="已知问题">{{
              delivery.manifest.known_issues || '—'
            }}</DescriptionsItem></Descriptions
          >
        </section>
        <h3>命令轨迹</h3>
        <Timeline
          ><TimelineItem
            v-for="event in detail.record.value.events"
            :key="event.id"
            ><strong>{{ event.operation }} {{ event.decision }}</strong>
            <p>{{ event.comment || '—' }}</p>
            <p v-if="event.new_assignee_id">
              处理人：{{ event.previous_assignee_id || '暂停节点' }} →
              {{ event.new_assignee_id }}
            </p>
            <p class="muted">
              {{ new Date(event.created_at).toLocaleString() }} ·
              {{ event.actor_id }}
            </p></TimelineItem
          ></Timeline
        >
      </template></Spin
    ><WorkflowCommandDialog
      :detail="detail.record.value"
      :operation="operation"
      :decision="decision"
      :task="task"
      @close="operation = ''"
      @saved="refreshed"
  /></Drawer>
</template>
