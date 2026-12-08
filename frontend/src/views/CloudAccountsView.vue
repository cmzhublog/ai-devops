<script setup lang="ts">
import { inputHints } from '../validation/inputHints'
import { computed, onMounted, onScopeDispose, reactive, shallowRef } from 'vue'
import {
  Alert,
  Button,
  Form,
  FormItem,
  Input,
  Modal,
  Select,
  Switch,
  Table,
  Tag,
  message,
} from 'ant-design-vue'
import {
  listCloudAccounts,
  saveCloudAccount,
  type CloudAccount,
  type CloudAccountInput,
} from '../api/cloud'
import { listProjects, type Project } from '../api/cmdb'
import { useRemoteList } from '../composables/useRemoteList'
const props = defineProps<{ capabilities: string[] }>()
const can = computed(() => props.capabilities.includes('cloud.account.manage'))
const { items, pending, error, reload } = useRemoteList<CloudAccount>(
  async (signal) => (await listCloudAccounts(signal)).items,
)
const open = shallowRef(false),
  editing = shallowRef<CloudAccount | null>(null),
  saving = shallowRef(false),
  formError = shallowRef(''),
  projects = shallowRef<Project[]>([])
const controller = new AbortController()
onScopeDispose(() => controller.abort())
const form = reactive<CloudAccountInput>({
  code: '',
  name: '',
  credential_reference: '',
  department_id: '',
  project_id: '',
  region: 'cn-hangzhou',
  environment: 'development',
  enabled: true,
})
onMounted(async () => {
  await reload()
  if (!can.value) return
  try {
    projects.value = (await listProjects(controller.signal)).items
  } catch (cause) {
    if (!controller.signal.aborted)
      message.error(cause instanceof Error ? cause.message : '项目加载失败')
  }
})
function edit(row: CloudAccount | null) {
  editing.value = row
  Object.assign(
    form,
    row
      ? { ...row }
      : {
          code: '',
          name: '',
          credential_reference: '',
          department_id: '',
          project_id: '',
          region: 'cn-hangzhou',
          environment: 'development',
          enabled: true,
          version: undefined,
        },
  )
  formError.value = ''
  open.value = true
}
function projectChanged() {
  const project = projects.value.find((p) => p.id === form.project_id)
  if (project) {
    form.department_id = project.department_id
    form.environment = project.environment
  }
}
async function save() {
  saving.value = true
  formError.value = ''
  try {
    const {
      code,
      name,
      credential_reference,
      department_id,
      project_id,
      region,
      environment,
      enabled,
      version,
    } = form
    await saveCloudAccount(editing.value?.id, {
      code,
      name,
      credential_reference,
      department_id,
      project_id,
      region,
      environment,
      enabled,
      version,
    })
    message.success('云账号引用已保存')
    open.value = false
    await reload()
  } catch (cause) {
    formError.value = cause instanceof Error ? cause.message : '保存失败'
  } finally {
    saving.value = false
  }
}
const columns = [
  { title: '名称', dataIndex: 'name' },
  { title: '编码', dataIndex: 'code' },
  { title: '地域', dataIndex: 'region' },
  { title: '凭据引用', dataIndex: 'credential_reference' },
  { title: '状态', key: 'status' },
  { title: '操作', key: 'actions' },
]
</script>
<template>
  <section>
    <div class="page-heading">
      <div>
        <p class="section-context">阿里云集成</p>
        <h1>云账号</h1>
        <p class="muted">
          按账号、地域和项目限定只读同步范围，不在浏览器保存云密钥。
        </p>
      </div>
      <Button v-if="can" type="primary" @click="edit(null)"
        >新增账号引用</Button
      >
    </div>
    <Alert
      type="info"
      message="凭据由部署管理员以文件引用提供给 worker；未配置时同步明确失败，不会创建示例资源。账号地域和归属固定，停用保留历史。"
      class="form-alert"
    /><Alert v-if="error" :message="error" type="error" />
    <div class="surface table-surface">
      <div class="table-toolbar">
        <span>阿里云 ECS / RDS（最多 100 个账号范围）</span
        ><Button @click="reload">刷新</Button>
      </div>
      <Table
        :columns="columns"
        :data-source="items"
        :loading="pending"
        row-key="id"
        ><template #bodyCell="{ column, record }"
          ><Tag v-if="column.key === 'status'">{{
            record.enabled ? '启用' : '停用'
          }}</Tag
          ><Button
            v-if="column.key === 'actions' && can"
            type="link"
            @click="edit(record as CloudAccount)"
            >编辑 / 停用</Button
          ></template
        ></Table
      >
    </div>
    <Modal
      :open="open"
      title="云账号引用"
      :footer="null"
      :closable="!saving"
      :mask-closable="false"
      @cancel="open = false"
      ><Alert v-if="formError" :message="formError" type="error" /><Form
        :model="form"
        layout="vertical"
        @finish="save"
        ><FormItem
          label="编码"
          name="code"
          :rules="[{ required: true, pattern: /^[a-zA-Z0-9_.-]{3,64}$/ }]"
          :extra="inputHints.code"
          ><Input v-model:value="form.code" :disabled="!!editing" /></FormItem
        ><FormItem
          label="名称"
          name="name"
          :rules="[{ required: true, whitespace: true }]"
          :extra="inputHints.name"
          ><Input v-model:value="form.name" :maxlength="80" /></FormItem
        ><FormItem
          label="凭据引用（文件名称，不含 .json）"
          name="credential_reference"
          :rules="[{ required: true, pattern: /^[a-zA-Z0-9_.-]{3,64}$/ }]"
          :extra="inputHints.credentialReference"
          ><Input
            v-model:value="form.credential_reference"
            placeholder="aliyun-production-readonly" /></FormItem
        ><FormItem
          label="归属项目"
          name="project_id"
          :rules="[{ required: true }]"
          ><Select
            v-model:value="form.project_id"
            :disabled="!!editing"
            :options="
              projects
                .filter((p) => !p.archived)
                .map((p) => ({
                  value: p.id,
                  label: `${p.name} · ${p.environment}`,
                }))
            "
            @change="projectChanged" /></FormItem
        ><FormItem
          label="地域"
          name="region"
          :rules="[{ required: true }]"
          :extra="inputHints.region"
          ><Input
            v-model:value="form.region"
            :disabled="!!editing"
            placeholder="cn-hangzhou" /></FormItem
        ><FormItem label="启用"
          ><Switch v-model:checked="form.enabled"
        /></FormItem>
        <div class="form-actions">
          <Button :disabled="saving" @click="open = false">取消</Button
          ><Button type="primary" html-type="submit" :loading="saving"
            >保存</Button
          >
        </div></Form
      ></Modal
    >
  </section>
</template>
