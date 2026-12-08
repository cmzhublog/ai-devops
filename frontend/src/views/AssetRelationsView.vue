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
  Modal,
  Select,
  Space,
  Table,
  message,
} from 'ant-design-vue'
import {
  createRelation,
  createRelationType,
  deleteRelation,
  listRelations,
  listRelationTypes,
  listAssetTypes,
  type AssetRelation,
  type RelationType,
  type AssetType,
} from '../api/cmdb'
import AssetSelect from '../components/assets/AssetSelect.vue'
import { useRemoteList } from '../composables/useRemoteList'
import { confirmDeletion } from '../components/deletion'
const props = defineProps<{ capabilities: string[] }>()
const selected = shallowRef<string[]>([]),
  types = shallowRef<RelationType[]>([]),
  models = shallowRef<AssetType[]>([]),
  open = shallowRef(false),
  typeOpen = shallowRef(false),
  saving = shallowRef(false),
  error = shallowRef(''),
  target = shallowRef<string[]>([]),
  typeID = shallowRef('')
const typeForm = reactive<RelationType>({
  code: '',
  name: '',
  source_type_id: '',
  target_type_id: '',
  cardinality: 'many_to_many',
})
const controller = new AbortController()
onScopeDispose(() => controller.abort())
const {
  items,
  pending,
  error: listError,
  reload,
} = useRemoteList<AssetRelation>(async (signal) =>
  selected.value[0]
    ? (await listRelations(selected.value[0], signal)).items
    : [],
)
watch(selected, reload)
const modelOptions = computed(() =>
  models.value
    .filter(
      (row, index, all) =>
        all.findIndex((item) => item.id === row.id) === index,
    )
    .map((row) => ({ value: row.id, label: row.name })),
)
onMounted(async () => {
  try {
    const [r, t] = await Promise.all([
      listRelationTypes(controller.signal),
      props.capabilities.includes('cmdb.type.read')
        ? listAssetTypes(controller.signal)
        : Promise.resolve({ items: [] }),
    ])
    types.value = r.items
    models.value = t.items
  } catch (cause) {
    if (!controller.signal.aborted)
      error.value = cause instanceof Error ? cause.message : '模型加载失败'
  }
})
async function save() {
  if (!selected.value[0] || !target.value[0]) return
  saving.value = true
  error.value = ''
  try {
    await createRelation({
      source_id: selected.value[0],
      target_id: target.value[0],
      type_id: typeID.value,
    })
    message.success('关联已创建')
    open.value = false
    await reload()
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : '创建失败'
  } finally {
    saving.value = false
  }
}
async function saveType() {
  saving.value = true
  error.value = ''
  try {
    await createRelationType({ ...typeForm })
    types.value = (await listRelationTypes(controller.signal)).items
    typeOpen.value = false
    message.success('关系类型已创建')
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : '创建失败'
  } finally {
    saving.value = false
  }
}
function remove(row: AssetRelation) {
  confirmDeletion(
    row.name,
    '仅解除关联，不删除资产。',
    () => deleteRelation(row.id),
    reload,
  )
}
const columns = [
  { title: '源资产', dataIndex: 'source_name' },
  { title: '关系', dataIndex: 'name' },
  { title: '目标资产', dataIndex: 'target_name' },
  { title: '操作', key: 'actions' },
]
function openType() {
  error.value = ''
  typeOpen.value = true
}
function openRelation() {
  error.value = ''
  target.value = []
  typeID.value = ''
  open.value = true
}
</script>
<template>
  <section>
    <div class="page-heading">
      <div>
        <p class="section-context">资源与配置</p>
        <h1>资产关系</h1>
        <p class="muted">
          配置端点类型和关系基数，创建与解除依赖时同时校验两端权限。
        </p>
      </div>
      <Space
        ><Button
          v-if="capabilities.includes('cmdb.type.manage')"
          @click="openType"
          >新增关系类型</Button
        ><Button
          v-if="capabilities.includes('cmdb.relation.manage')"
          type="primary"
          :disabled="!selected.length"
          @click="openRelation"
          >关联资产</Button
        ></Space
      >
    </div>
    <Alert
      v-if="listError || error"
      :message="listError || error"
      type="error"
    />
    <div class="surface table-surface">
      <div class="table-toolbar">
        <div style="width: 400px"><AssetSelect v-model:value="selected" /></div>
        <Button @click="reload">刷新</Button>
      </div>
      <Table
        :columns="columns"
        :data-source="items"
        :loading="pending"
        row-key="id"
        ><template #bodyCell="{ column, record }"
          ><Button
            v-if="
              column.key === 'actions' &&
              capabilities.includes('cmdb.relation.manage')
            "
            type="link"
            danger
            @click="remove(record as AssetRelation)"
            >解除</Button
          ></template
        ></Table
      >
    </div>
    <Modal
      :open="open"
      title="关联资产"
      :confirm-loading="saving"
      :mask-closable="false"
      @cancel="open = false"
      @ok="save"
      ><Alert v-if="error" :message="error" type="error" /><Form
        layout="vertical"
        ><FormItem label="关系类型"
          ><Select
            v-model:value="typeID"
            :options="
              types.map((t) => ({
                value: t.id,
                label: `${t.name} · ${t.cardinality}`,
              }))
            " /></FormItem
        ><FormItem label="目标资产"
          ><AssetSelect v-model:value="target" /></FormItem></Form
    ></Modal>
    <Modal
      :open="typeOpen"
      title="新增关系类型"
      :confirm-loading="saving"
      :mask-closable="false"
      @cancel="typeOpen = false"
      @ok="saveType"
      ><Alert v-if="error" :message="error" type="error" /><Form
        layout="vertical"
        ><FormItem label="编码" :extra="inputHints.code"
          ><Input v-model:value="typeForm.code" :maxlength="64" /></FormItem
        ><FormItem label="名称" :extra="inputHints.name"
          ><Input v-model:value="typeForm.name" :maxlength="80" /></FormItem
        ><FormItem label="源类型"
          ><Select
            v-model:value="typeForm.source_type_id"
            :options="modelOptions" /></FormItem
        ><FormItem label="目标类型"
          ><Select
            v-model:value="typeForm.target_type_id"
            :options="modelOptions" /></FormItem
        ><FormItem label="关系基数"
          ><Select
            v-model:value="typeForm.cardinality"
            :options="[
              { value: 'one_to_one', label: '一对一' },
              { value: 'one_to_many', label: '一对多' },
              { value: 'many_to_many', label: '多对多' },
            ]" /></FormItem></Form
    ></Modal>
  </section>
</template>
