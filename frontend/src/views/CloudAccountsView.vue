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
  InputPassword,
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
onScopeDispose(() => {
  controller.abort()
  form.access_key_secret = ''
})
const form = reactive<CloudAccountInput>({
  code: '',
  name: '',
  access_key_id: '',
  access_key_secret: '',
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
      ? { ...row, access_key_secret: '' }
      : {
          code: '',
          name: '',
          access_key_id: '',
          access_key_secret: '',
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
watch(open, (value) => {
  if (!value) form.access_key_secret = ''
})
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
      access_key_id,
      access_key_secret,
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
      access_key_id,
      access_key_secret,
      department_id,
      project_id,
      region,
      environment,
      enabled,
      version,
    })
    form.access_key_secret = ''
    message.success('云账号已保存')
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
  { title: '凭据', key: 'credentials' },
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
          按账号、地域和项目限定只读同步范围。Secret 加密保存，不回显。
        </p>
      </div>
      <Button v-if="can" type="primary" @click="edit(null)">新增云账号</Button>
    </div>
    <Alert
      type="info"
      message="请使用仅有 ECS / RDS 查询权限的 RAM 用户 AK/SK。Secret 仅在录入时传输，保存后不回显；编辑留空保持不变。账号地域和归属固定。"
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
          ><Tag v-if="column.key === 'credentials'">{{
            record.has_access_key ? 'AK/SK 已配置' : '旧文件引用（待升级）'
          }}</Tag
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
      title="云账号"
      :footer="null"
      :closable="!saving"
      :mask-closable="false"
      @cancel="open = false"
      ><Alert v-if="formError" :message="formError" type="error" /><Form
        :model="form"
        :disabled="saving"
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
          label="AccessKey ID（AK）"
          name="access_key_id"
          :rules="[
            {
              required: !editing || !!editing.has_access_key,
              pattern: /^[A-Za-z0-9]{16,128}$/,
              message: '请输入 16–128 位英文字母或数字',
            },
          ]"
          extra="填写 RAM 用户的 AccessKey ID；更换 AK 时须同时填写对应 Secret。"
          ><Input
            v-model:value="form.access_key_id"
            autocomplete="off"
            :maxlength="128"
            placeholder="请输入 AccessKey ID" /></FormItem
        ><FormItem
          label="AccessKey Secret（SK）"
          name="access_key_secret"
          :rules="[
            {
              required:
                !editing ||
                !editing.has_access_key ||
                form.access_key_id !== editing.access_key_id,
              pattern: /^[A-Za-z0-9+/=_-]{16,128}$/,
              message: '请输入对应的 16–128 位 Secret，不含空格或换行',
            },
          ]"
          :extra="
            editing?.has_access_key
              ? '已加密保存，不回显。留空保留原值；填写新值则替换。'
              : '请输入对应 Secret；加密存入数据库，保存后不回显。旧文件引用账号可在此升级为 AK/SK。'
          "
          ><InputPassword
            v-model:value="form.access_key_secret"
            autocomplete="new-password"
            :visibility-toggle="false"
            :maxlength="128"
            :placeholder="
              editing?.has_access_key
                ? '留空保留已保存的 Secret'
                : '请输入 AccessKey Secret'
            " /></FormItem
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
