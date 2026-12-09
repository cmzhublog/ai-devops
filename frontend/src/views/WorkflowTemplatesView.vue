<script setup lang="ts">
import { inputHints } from '../validation/inputHints'
import {
  computed,
  onMounted,
  onScopeDispose,
  reactive,
  shallowRef,
  watch,
} from 'vue'
import {
  Alert,
  Button,
  Form,
  FormItem,
  Input,
  InputNumber,
  Modal,
  Select,
  Space,
  Table,
  Tag,
  message,
} from 'ant-design-vue'
import {
  listTemplates,
  validateWorkflowConfiguration,
  type WorkflowConfigurationReport,
  publishTemplate,
  enableTemplate,
  requestKinds,
  type WorkflowTemplate,
  type WorkflowTemplateInput,
  type WorkflowNode,
} from '../api/workflow'
import { environments, listProjects, type Project } from '../api/cmdb'
import {
  listDepartments,
  listGroups,
  type Department,
  type Group,
} from '../api/identity'
import { useRemoteList } from '../composables/useRemoteList'
const props = defineProps<{ capabilities: string[] }>()
const can = computed(() =>
  props.capabilities.includes('workflow.template.manage'),
)
const { items, pending, error, reload } = useRemoteList<WorkflowTemplate>(
  async (signal) => (await listTemplates(signal)).items,
)
const open = shallowRef(false),
  editing = shallowRef<WorkflowTemplate | null>(null),
  saving = shallowRef(false),
  formError = shallowRef(''),
  groups = shallowRef<Group[]>([]),
  departments = shallowRef<Department[]>([]),
  projects = shallowRef<Project[]>([])
const node = (
  name: string,
  kind: WorkflowNode['kind'],
  group_id: string,
): WorkflowNode => ({ name, kind, group_id, mode: 'any', timeout_hours: 24 })
const defaultNodes = () => [
  node('开发组长审批', 'approval', ''),
  node('部门领导审批', 'approval', ''),
  node('业务运维处理', 'execution', 'project_support'),
  node('开发验收', 'acceptance', 'applicant'),
]
const form = reactive<WorkflowTemplateInput>({
  code: '',
  name: '',
  application_scope: 'project',
  kind: 'resource',
  department_id: '',
  project_id: '',
  environment: '*',
  priority: 100,
  definition: { nodes: defaultNodes() },
})
watch(
  () => form.application_scope,
  (value) => {
    if (value === 'personal') {
      form.project_id = ''
      for (const step of form.definition.nodes)
        if (step.group_id === 'project_support') step.group_id = ''
    }
  },
)
const checking = shallowRef(false),
  configuration = shallowRef<WorkflowConfigurationReport | null>(null)
watch(
  form,
  () => {
    configuration.value = null
  },
  { deep: true },
)
async function checkConfiguration() {
  checking.value = true
  formError.value = ''
  try {
    configuration.value = await validateWorkflowConfiguration(
      { ...form },
      controller.signal,
    )
  } catch (cause) {
    formError.value = cause instanceof Error ? cause.message : '配置检查失败'
  } finally {
    checking.value = false
  }
}
const controller = new AbortController()
onScopeDispose(() => controller.abort())
onMounted(async () => {
  await reload()
  if (!can.value) return
  try {
    const [g, d, p] = await Promise.all([
      listGroups(controller.signal),
      listDepartments(controller.signal),
      listProjects(controller.signal),
    ])
    groups.value = g.items
    departments.value = d.items
    projects.value = p.items
  } catch (cause) {
    if (!controller.signal.aborted)
      message.error(cause instanceof Error ? cause.message : '模板选项加载失败')
  }
})
function edit(row: WorkflowTemplate | null) {
  editing.value = row
  Object.assign(
    form,
    row
      ? {
          code: row.code,
          name: row.name,
          application_scope: row.application_scope ?? 'project',
          kind: row.kind,
          department_id: row.department_id,
          project_id: row.project_id,
          environment: row.environment,
          priority: row.priority,
          definition: { nodes: row.definition.nodes.map((n) => ({ ...n })) },
          version: row.version,
        }
      : {
          code: '',
          name: '',
          application_scope: 'project',
          kind: 'resource',
          department_id: '',
          project_id: '',
          environment: '*',
          priority: 100,
          definition: { nodes: defaultNodes() },
          version: undefined,
        },
  )
  formError.value = ''
  configuration.value = null
  open.value = true
}
async function save() {
  saving.value = true
  formError.value = ''
  try {
    configuration.value = await validateWorkflowConfiguration(
      { ...form },
      controller.signal,
    )
    if (!configuration.value.valid) {
      formError.value = '配置未通过，请按下方检查结果修正后发布'
      return
    }
    await publishTemplate(editing.value?.id, form)
    message.success('模板版本已发布，仅影响之后提交的新实例')
    open.value = false
    await reload()
  } catch (cause) {
    formError.value = cause instanceof Error ? cause.message : '发布失败'
  } finally {
    saving.value = false
  }
}
async function toggle(row: WorkflowTemplate) {
  try {
    await enableTemplate(row.id, !row.enabled)
    await reload()
  } catch (cause) {
    message.error(cause instanceof Error ? cause.message : '更新失败')
  }
}
function addApproval() {
  form.definition.nodes.splice(
    form.definition.nodes.length - 2,
    0,
    node('新增审批', 'approval', ''),
  )
}
const columns = [
  { title: '名称', dataIndex: 'name' },
  { title: '编码', dataIndex: 'code' },
  { title: '版本', dataIndex: 'version' },
  { title: '申请归属', dataIndex: 'application_scope' },
  { title: '业务类型', dataIndex: 'kind' },
  { title: '环境', dataIndex: 'environment' },
  { title: '优先级', dataIndex: 'priority' },
  { title: '状态', key: 'status' },
  { title: '操作', key: 'actions' },
]
</script>
<template>
  <section>
    <div class="page-heading">
      <div>
        <p class="section-context">流程治理</p>
        <h1>审批模板</h1>
        <p class="muted">
          按申请类型、部门、项目和环境自动匹配；同优先级冲突会阻止提交。
        </p>
      </div>
      <Button v-if="can" type="primary" @click="edit(null)">新增模板</Button>
    </div>
    <Alert
      type="info"
      class="form-alert"
      message="配置顺序：用户组成员 → 角色权限 → 授权范围 → 审批模板"
      description="审批组成员须有审批任务与读取申请权限，运维组成员须有执行交付、读取申请与交付资产读取权限，授权范围须覆盖负责部门；申请人还需验收权限。组名或角色名相同不会自动关联。发布前可检查配置，已提交申请不会随模板修改自动恢复。"
    />
    <Alert v-if="error" :message="error" type="error" />
    <div class="surface table-surface">
      <div class="table-toolbar">
        <span>模板与发布历史</span><Button @click="reload">刷新</Button>
      </div>
      <Table
        :columns="columns"
        :data-source="items"
        :loading="pending"
        row-key="version_id"
        :scroll="{ x: 1000 }"
        ><template #bodyCell="{ column, record }"
          ><Tag v-if="column.key === 'status'">{{
            record.enabled ? '启用' : '停用'
          }}</Tag
          ><Space
            v-if="
              column.key === 'actions' &&
              can &&
              items.find((t) => t.id === record.id)?.version === record.version
            "
            ><Button type="link" @click="edit(record as WorkflowTemplate)"
              >发布新版本</Button
            ><Button type="link" @click="toggle(record as WorkflowTemplate)">{{
              record.enabled ? '停用' : '启用'
            }}</Button></Space
          ></template
        ></Table
      >
    </div>
    <Modal
      :open="open"
      :title="editing ? '发布模板新版本' : '新增审批模板'"
      :width="850"
      :footer="null"
      :mask-closable="false"
      :closable="!saving && !checking"
      @cancel="open = false"
      ><Alert v-if="formError" :message="formError" type="error" /><Form
        :model="form"
        :disabled="saving || checking"
        layout="vertical"
        @finish="save"
        ><div class="form-grid">
          <FormItem
            label="编码"
            name="code"
            :rules="[{ required: true, pattern: /^[a-zA-Z0-9_.-]{3,64}$/ }]"
            :extra="inputHints.code"
            ><Input v-model:value="form.code" :disabled="!!editing" /></FormItem
          ><FormItem
            label="名称"
            name="name"
            :rules="[{ required: true, whitespace: true }]"
            :extra="'1–120 个字符，不能全为空白。'"
            ><Input
              v-model:value="form.name"
              :disabled="!!editing"
              :maxlength="120" /></FormItem
          ><FormItem label="申请归属"
            ><Select
              v-model:value="form.application_scope"
              :options="[
                { value: 'project', label: '项目申请' },
                { value: 'personal', label: '个人申请' },
              ]" /></FormItem
          ><FormItem label="业务类型"
            ><Select
              v-model:value="form.kind"
              :options="requestKinds" /></FormItem
          ><FormItem label="环境"
            ><Select
              v-model:value="form.environment"
              :options="[
                { value: '*', label: '全部环境' },
                ...environments,
              ]" /></FormItem
          ><FormItem label="部门（留空为全部）"
            ><Select
              :value="form.department_id || undefined"
              :options="
                departments.map((d) => ({ value: d.id, label: d.name }))
              "
              allow-clear
              @update:value="
                form.department_id = typeof $event === 'string' ? $event : ''
              " /></FormItem
          ><FormItem
            v-if="form.application_scope !== 'personal'"
            label="项目（留空为全部）"
            ><Select
              :value="form.project_id || undefined"
              :options="projects.map((p) => ({ value: p.id, label: p.name }))"
              allow-clear
              @update:value="
                form.project_id = typeof $event === 'string' ? $event : ''
              " /></FormItem
          ><FormItem
            label="路由优先级（越大越优先）"
            :extra="'0–1000 的整数，数值越大越优先；同优先级同时命中会阻止提交。'"
            ><InputNumber
              v-model:value="form.priority"
              :min="0"
              :max="1000"
              :precision="0"
          /></FormItem>
        </div>
        <h3>处理节点</h3>
        <section
          v-for="(step, index) in form.definition.nodes"
          :key="index"
          class="workflow-step"
        >
          <Space
            ><strong
              >{{ index + 1 }} ·
              {{
                step.kind === 'approval'
                  ? '人工审批'
                  : step.kind === 'execution' &&
                      form.application_scope !== 'personal'
                    ? '运维执行'
                    : '开发验收'
              }}</strong
            ><Button
              v-if="
                step.kind === 'approval' && form.definition.nodes.length > 3
              "
              type="link"
              danger
              @click="form.definition.nodes.splice(index, 1)"
              >移除</Button
            ></Space
          >
          <div class="form-grid">
            <FormItem label="节点名称"
              ><Input v-model:value="step.name" :maxlength="120" /></FormItem
            ><FormItem
              label="候选组 / 选人策略"
              extra="用户组只决定候选名单，不自动授予角色。成员须启用，具备节点操作和申请读取权限，范围覆盖负责部门；组名不代表资格。"
              ><Select
                v-if="step.kind !== 'acceptance'"
                v-model:value="step.group_id"
                :options="[
                  ...(step.kind === 'execution' &&
                  form.application_scope !== 'personal'
                    ? [
                        {
                          value: 'project_support',
                          label: '项目配置的运维支持组',
                        },
                      ]
                    : []),
                  ...groups.map((g) => ({
                    value: g.id,
                    label: `${g.name}（${g.member_ids.length} 人）`,
                  })),
                ]" /><Input v-else value="申请人验收" disabled /></FormItem
            ><FormItem v-if="step.kind === 'approval'" label="审批规则"
              ><Select
                v-model:value="step.mode"
                :options="[
                  { value: 'any', label: '或签：任意一人同意' },
                  { value: 'all', label: '会签：所有有效参与人同意' },
                ]" /></FormItem
            ><FormItem
              label="超时提醒（小时）"
              :extra="'1–720 小时的整数；超时只提醒，不自动审批。'"
              ><InputNumber
                v-model:value="step.timeout_hours"
                :min="1"
                :max="720"
                :precision="0"
            /></FormItem>
          </div>
        </section>
        <Button
          :disabled="form.definition.nodes.length >= 10"
          @click="addApproval"
          >添加审批节点</Button
        >
        <p class="muted">
          发布、启用和提交前均校验处理人；禁止自审及逐级重复独立审批。运行中人员失效仍会暂停，不会自动跳过。每个候选组最多
          100 人，超时仅提醒。运维执行与申请人验收保持分离，模板不得跳过审批。
        </p>
        <section
          v-if="configuration"
          class="workflow-step"
          aria-label="配置检查结果"
        >
          <Alert
            :type="configuration.valid ? 'success' : 'error'"
            :message="
              configuration.valid
                ? '当前配置检查通过；人员或授权变动后仍会在提交和执行时重新校验。'
                : '配置检查未通过，不能发布。'
            "
            class="form-alert"
          />
          <p
            v-for="warning in configuration.warnings"
            :key="warning"
            class="muted"
          >
            {{ warning }}
          </p>
          <section
            v-for="checked in configuration.nodes"
            :key="checked.index"
            class="workflow-step"
          >
            <strong>{{ checked.index + 1 }} · {{ checked.name }}</strong>
            <p>
              {{ checked.group_name || '未选择有效候选组' }} · 成员
              {{ checked.total_members }} 人 · 当前合格
              {{ checked.qualified_members }} 人
            </p>
            <p v-for="issue in checked.issues" :key="issue" class="field-error">
              {{ issue }}
            </p>
            <p v-for="note in checked.notes" :key="note" class="muted">
              {{ note }}
            </p>
          </section>
        </section>
        <div class="form-actions">
          <Button :disabled="saving || checking" @click="open = false"
            >取消</Button
          ><Button
            :loading="checking"
            :disabled="saving"
            @click="checkConfiguration"
            >检查配置</Button
          ><Button
            type="primary"
            html-type="submit"
            :loading="saving"
            :disabled="checking"
            >发布模板</Button
          >
        </div></Form
      ></Modal
    >
  </section>
</template>
