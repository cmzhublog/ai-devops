<script setup lang="ts">
import { shallowRef, watch } from 'vue'
import {
  Alert,
  Button,
  Form,
  FormItem,
  Input,
  Modal,
  Select,
  Table,
  message,
} from 'ant-design-vue'
import { listGroups, type Group } from '../api/identity'
import {
  releasePersonalAsset,
  grantResource,
  listResourceGrants,
  revokeResource,
  type ResourceGrant,
  type ResourceKind,
} from '../api/resourceAccess'
import UserSelect from './UserSelect.vue'
const props = defineProps<{
  target: {
    kind: ResourceKind
    id: string
    name: string
    ownerId?: string
    version?: number
  } | null
}>()
const releaseReason = shallowRef('')
const emit = defineEmits<{ close: []; changed: [] }>()
const items = shallowRef<ResourceGrant[]>([]),
  groups = shallowRef<Group[]>([]),
  users = shallowRef<string[]>([]),
  group = shallowRef(''),
  subject = shallowRef('user'),
  expires = shallowRef(''),
  error = shallowRef(''),
  saving = shallowRef(false)
let generation = 0
watch(
  () => props.target,
  async (target) => {
    const current = ++generation
    items.value = []
    error.value = ''
    users.value = []
    group.value = ''
    expires.value = ''
    releaseReason.value = ''
    if (!target) return
    try {
      const [grants, options] = await Promise.all([
        listResourceGrants(target.kind, target.id),
        listGroups(),
      ])
      if (current !== generation) return
      items.value = grants.items
      groups.value = options.items
    } catch (cause) {
      if (current === generation)
        error.value = cause instanceof Error ? cause.message : '加载授权失败'
    }
  },
)
async function save() {
  const target = props.target
  if (!target || saving.value) return
  if (
    (subject.value === 'user' && !users.value[0]) ||
    (subject.value === 'group' && !group.value)
  ) {
    error.value = '请选择授权用户或用户组'
    return
  }
  saving.value = true
  error.value = ''
  try {
    await grantResource(target.kind, target.id, {
      user_id: subject.value === 'user' ? users.value[0] : '',
      group_id: subject.value === 'group' ? group.value : '',
      expires_at: expires.value,
    })
    items.value = (await listResourceGrants(target.kind, target.id)).items
    message.success('授权已保存，仍受部门范围及角色操作权限约束')
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : '保存失败'
  } finally {
    saving.value = false
  }
}
async function remove(row: ResourceGrant) {
  const target = props.target
  if (!target || saving.value) return
  saving.value = true
  error.value = ''
  try {
    await revokeResource(target.kind, target.id, row.id)
    items.value = (await listResourceGrants(target.kind, target.id)).items
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : '撤销失败'
  } finally {
    saving.value = false
  }
}
function release() {
  const target = props.target
  if (!target?.ownerId || !target.version || saving.value) return
  if (!releaseReason.value.trim()) {
    error.value = '请填写收回原因'
    return
  }
  Modal.confirm({
    title: '收回个人资源到资源池？',
    content:
      '收回后原使用人和单独资产授权立即失效。服务器本身及云资源不会被删除。',
    onOk: async () => {
      saving.value = true
      try {
        await releasePersonalAsset(target.id, {
          version: target.version!,
          reason: releaseReason.value,
        })
        message.success('个人资源已收回')
        emit('changed')
        emit('close')
      } catch (cause) {
        error.value = cause instanceof Error ? cause.message : '收回失败'
        throw cause
      } finally {
        saving.value = false
      }
    },
  })
}
const columns = [
  { title: '授权对象', key: 'subject' },
  { title: '有效期', dataIndex: 'expires_at' },
  { title: '操作', key: 'actions' },
]
</script>
<template>
  <Modal
    :open="!!target"
    :title="`访问授权 · ${target?.name ?? ''}`"
    :footer="null"
    :width="760"
    :closable="!saving"
    :mask-closable="false"
    @cancel="emit('close')"
  >
    <Alert v-if="error" type="error" :message="error" />
    <p>
      对象授权与部门范围、角色操作权限同时生效。项目授权覆盖该项目资源；个人资源独立授权。运维支持组依项目配置和执行权限履职。
    </p>
    <div v-if="target?.ownerId">
      <p>当前个人授权：{{ target.ownerId }}</p>
      <Input
        v-model:value="releaseReason"
        placeholder="填写收回原因"
        :maxlength="500"
      /><Button danger :disabled="saving" @click="release">收回到资源池</Button>
    </div>
    <Form
      :model="{ subject, users, group, expires }"
      layout="vertical"
      :disabled="saving"
      @finish="save"
    >
      <FormItem label="授权对象类型"
        ><Select
          v-model:value="subject"
          :options="[
            { value: 'user', label: '用户' },
            { value: 'group', label: '用户组' },
          ]"
      /></FormItem>
      <FormItem label="授权对象" required
        ><UserSelect v-if="subject === 'user'" v-model:value="users" /><Select
          v-else
          v-model:value="group"
          :options="groups.map((g) => ({ value: g.id, label: g.name }))"
      /></FormItem>
      <FormItem
        label="有效期（选填）"
        extra="留空长期有效；填写含时区的未来时间，例如 2027-01-01T00:00:00+08:00。"
        ><Input v-model:value="expires" placeholder="RFC3339 时间"
      /></FormItem>
      <Button type="primary" html-type="submit" :loading="saving"
        >添加授权</Button
      >
    </Form>
    <Table :columns="columns" :data-source="items" row-key="id"
      ><template #bodyCell="{ column, record }"
        ><span v-if="column.key === 'subject'">{{
          record.subject_name || record.user_id || record.group_id
        }}</span
        ><Button
          v-if="column.key === 'actions'"
          type="link"
          danger
          :disabled="saving"
          @click="remove(record as ResourceGrant)"
          >撤销</Button
        ></template
      ></Table
    >
  </Modal>
</template>
