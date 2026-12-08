<script setup lang="ts">
import { inputHints } from '../validation/inputHints'
import { onMounted, shallowRef } from 'vue'
import {
  Alert,
  Button,
  Form,
  FormItem,
  Input,
  Modal,
  Space,
  Table,
  Tag,
  Textarea,
  message,
} from 'ant-design-vue'
import {
  listAssetTypes,
  publishType,
  retireType,
  type AssetType,
} from '../api/cmdb'
import { useRemoteList } from '../composables/useRemoteList'
import { confirmDeletion } from '../components/deletion'
defineProps<{ capabilities: string[] }>()
const { items, pending, error, reload } = useRemoteList<AssetType>(
  async (signal) => (await listAssetTypes(signal)).items,
)
const open = shallowRef(false),
  editing = shallowRef<AssetType | null>(null),
  code = shallowRef(''),
  name = shallowRef(''),
  schema = shallowRef(''),
  saving = shallowRef(false),
  formError = shallowRef('')
onMounted(reload)
function edit(row: AssetType | null) {
  editing.value = row
  code.value = row?.code ?? ''
  name.value = row?.name ?? ''
  schema.value = JSON.stringify(
    row?.schema ?? {
      type: 'object',
      additionalProperties: false,
      properties: {
        endpoint: { type: 'string', title: '连接地址', maxLength: 253 },
        port: { type: 'integer', title: '端口', minimum: 1, maximum: 65535 },
      },
      required: ['endpoint', 'port'],
    },
    null,
    2,
  )
  formError.value = ''
  open.value = true
}
async function save() {
  saving.value = true
  formError.value = ''
  try {
    const parsed: unknown = JSON.parse(schema.value)
    if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed))
      throw new Error('模型必须为 JSON 对象')
    await publishType(editing.value?.id, {
      code: code.value,
      name: name.value,
      schema: parsed as Record<string, unknown>,
      version: editing.value?.version,
    })
    message.success('新类型版本已发布，存量资产保留原版本')
    open.value = false
    await reload()
  } catch (cause) {
    formError.value = cause instanceof Error ? cause.message : '发布失败'
  } finally {
    saving.value = false
  }
}
function remove(row: AssetType) {
  confirmDeletion(
    row.name,
    '停用后不允许新增或恢复该类型资产；在册资产会阻止停用。历史版本保留。',
    () => retireType(row.id),
    reload,
  )
}
const columns = [
  { title: '类型', dataIndex: 'name' },
  { title: '编码', dataIndex: 'code' },
  { title: '版本', dataIndex: 'version' },
  { title: '状态', key: 'status' },
  { title: '操作', key: 'actions' },
]
</script>
<template>
  <section>
    <div class="page-heading">
      <div>
        <p class="section-context">资源与配置</p>
        <h1>资产模型</h1>
        <p class="muted">配置字段即可新增类型，发布新版本不覆盖历史定义。</p>
      </div>
      <Button
        v-if="capabilities.includes('cmdb.type.manage')"
        type="primary"
        @click="edit(null)"
        >新增类型</Button
      >
    </div>
    <Alert v-if="error" :message="error" type="error" />
    <div class="surface table-surface">
      <div class="table-toolbar">
        <span>全部模型版本</span><Button @click="reload">刷新</Button>
      </div>
      <Table
        :columns="columns"
        :data-source="items"
        :loading="pending"
        row-key="version_id"
        ><template #bodyCell="{ column, record }"
          ><Tag v-if="column.key === 'status'">{{
            record.active ? '已发布' : '已停用'
          }}</Tag
          ><Space
            v-if="
              column.key === 'actions' &&
              capabilities.includes('cmdb.type.manage')
            "
            ><Button
              v-if="
                record.active &&
                items.find((r) => r.id === record.id)?.version ===
                  record.version
              "
              type="link"
              @click="edit(record as AssetType)"
              >发布新版本</Button
            ><Button
              v-if="
                record.active &&
                items.find((r) => r.id === record.id)?.version ===
                  record.version
              "
              type="link"
              danger
              @click="remove(record as AssetType)"
              >停用</Button
            >
            <details>
              <summary>查看字段</summary>
              <pre class="json-preview">{{
                JSON.stringify(record.schema, null, 2)
              }}</pre>
            </details></Space
          ></template
        ></Table
      >
    </div>
    <Modal
      :open="open"
      :title="editing ? '发布新模型版本' : '新增资产类型'"
      :width="760"
      :footer="null"
      :mask-closable="false"
      :closable="!saving"
      @cancel="open = false"
      ><Alert v-if="formError" :message="formError" type="error" /><Form
        layout="vertical"
        @finish="save"
        ><FormItem label="编码" :extra="inputHints.code"
          ><Input
            v-model:value="code"
            :disabled="!!editing"
            :maxlength="64" /></FormItem
        ><FormItem label="名称" :extra="inputHints.name"
          ><Input
            v-model:value="name"
            :disabled="!!editing"
            :maxlength="80" /></FormItem
        ><FormItem label="JSON Schema"
          ><Textarea v-model:value="schema" :rows="16"
        /></FormItem>
        <p class="muted">
          支持
          object/string/integer/number/boolean/array、必填、枚举、范围和格式。对象必须
          additionalProperties:false，字符串指定 maxLength≤4096，数组指定
          maxItems≤100。拒绝引用和外部加载；顶层字段 x-unique:true
          启用唯一键。模型最多 100 个字段和 6 层嵌套。
        </p>
        <div class="form-actions">
          <Button :disabled="saving" @click="open = false">取消</Button
          ><Button type="primary" html-type="submit" :loading="saving"
            >发布版本</Button
          >
        </div></Form
      ></Modal
    >
  </section>
</template>
