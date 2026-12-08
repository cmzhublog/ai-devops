<script setup lang="ts">
import { computed, onMounted, shallowRef } from 'vue'
import { Alert, Button, Space, Table } from 'ant-design-vue'
import { PlusOutlined, ReloadOutlined } from '@ant-design/icons-vue'
import { deleteGroup, getGroup, listGroups, type Group } from '../api/identity'
import { useRemoteList } from '../composables/useRemoteList'
import { useDetails } from '../composables/useDetails'
import GroupFormDialog from '../components/GroupFormDialog.vue'
import DetailDialog from '../components/DetailDialog.vue'
import { confirmDeletion } from '../components/deletion'
const props = defineProps<{ capabilities: string[] }>()
const can = (action: string) =>
  props.capabilities.includes(`iam.group.${action}`)
const { items, pending, error, reload } = useRemoteList<Group>(
  async (signal) => (await listGroups(signal)).items,
)
const columns = [
  { title: '用户组名称', dataIndex: 'name' },
  { title: '编码', dataIndex: 'code' },
  { title: '成员数量', key: 'members' },
  { title: '操作', key: 'actions', width: 190 },
]
const editorOpen = shallowRef(false)
const editing = shallowRef<Group | null>(null)
const detail = useDetails(getGroup)
const fields = computed(() =>
  detail.record.value
    ? [
        { label: '名称', value: detail.record.value.name },
        { label: '编码', value: detail.record.value.code },
        { label: '成员数量', value: detail.record.value.member_ids.length },
        {
          label: '成员标识',
          value: detail.record.value.member_ids.join('、') || '无',
        },
        { label: '记录版本', value: detail.record.value.version },
      ]
    : [],
)
onMounted(reload)
function edit(record: Group | null) {
  editing.value = record
  editorOpen.value = true
}
function remove(record: Group) {
  confirmDeletion(
    record.name,
    '请先解除该用户组的授权绑定。删除组会解除组内成员关联，不删除用户账号。',
    () => deleteGroup(record),
    reload,
  )
}
</script>
<template>
  <section>
    <div class="page-heading">
      <div>
        <p class="section-context">组织与权限</p>
        <h1>用户组管理</h1>
        <p class="muted">通过跨部门用户组组织协作成员，并集中授予权限。</p>
      </div>
      <Button v-if="can('create')" type="primary" @click="edit(null)"
        ><PlusOutlined />新增用户组</Button
      >
    </div>
    <Alert
      v-if="error"
      :message="error"
      type="error"
      show-icon
      class="form-alert"
    />
    <section class="surface table-surface">
      <div class="table-toolbar">
        <strong
          >用户组 <span class="count-badge">{{ items.length }}</span></strong
        ><Button :loading="pending" @click="reload"
          ><ReloadOutlined />刷新</Button
        >
      </div>
      <Table
        :data-source="items"
        :columns="columns"
        :loading="pending"
        row-key="id"
        :pagination="{ pageSize: 20, showSizeChanger: false }"
        :scroll="{ x: 650 }"
        ><template #bodyCell="{ column, record }"
          ><span v-if="column.key === 'members'"
            >{{ record.member_ids.length }} 人</span
          ><Space v-else-if="column.key === 'actions'"
            ><Button type="link" size="small" @click="detail.show(record.id)"
              >详情</Button
            ><Button
              v-if="can('update')"
              type="link"
              size="small"
              @click="edit(record as Group)"
              >编辑</Button
            ><Button
              v-if="can('delete')"
              type="link"
              size="small"
              danger
              @click="remove(record as Group)"
              >删除</Button
            ></Space
          ></template
        ><template #emptyText
          >暂无用户组，可先创建协作组再添加成员</template
        ></Table
      >
    </section>
    <p class="data-scope-hint">
      成员变更即时影响组授权，系统会撤销受影响成员的旧会话。
    </p>
    <GroupFormDialog
      :open="editorOpen"
      :record="editing"
      @close="editorOpen = false"
      @saved="reload"
    />
    <DetailDialog
      :open="detail.open.value"
      title="用户组详情"
      :pending="detail.pending.value"
      :error="detail.error.value"
      :fields="fields"
      @close="detail.close"
    />
  </section>
</template>
