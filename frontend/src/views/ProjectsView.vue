<script setup lang="ts">
import { onMounted, onScopeDispose, shallowRef } from 'vue'
import { Alert, Button, Space, Table, Tag, message } from 'ant-design-vue'
import { listProjects, deleteProject, type Project } from '../api/cmdb'
import {
  listDepartments,
  listGroups,
  type Department,
  type Group,
} from '../api/identity'
import { useRemoteList } from '../composables/useRemoteList'
import { confirmDeletion } from '../components/deletion'
import ProjectFormDialog from '../components/ProjectFormDialog.vue'
import ResourceGrantDialog from '../components/ResourceGrantDialog.vue'
const grantTarget = shallowRef<{
  kind: 'projects' | 'assets'
  id: string
  name: string
} | null>(null)
const props = defineProps<{ capabilities: string[] }>()
const can = (action: string) => props.capabilities.includes(`project.${action}`)
const { items, pending, error, reload } = useRemoteList<Project>(
  async (signal) => (await listProjects(signal)).items,
)
const departments = shallowRef<Department[]>([]),
  groups = shallowRef<Group[]>([]),
  open = shallowRef(false),
  editing = shallowRef<Project | null>(null)
const controller = new AbortController()
onScopeDispose(() => controller.abort())
onMounted(async () => {
  await reload()
  if (!can('create') && !can('update')) return
  try {
    const [d, g] = await Promise.all([
      listDepartments(controller.signal),
      listGroups(controller.signal),
    ])
    departments.value = d.items
    groups.value = g.items
  } catch (cause) {
    if (!controller.signal.aborted)
      message.error(cause instanceof Error ? cause.message : '项目选项加载失败')
  }
})
function edit(row: Project | null) {
  editing.value = row
  open.value = true
}
function remove(row: Project) {
  confirmDeletion(
    row.name,
    '已有资产或申请引用的项目不能删除，可以改为归档。',
    () => deleteProject(row),
    reload,
  )
}
const columns = [
  { title: '名称', dataIndex: 'name' },
  { title: '编码', dataIndex: 'code' },
  { title: '环境', dataIndex: 'environment' },
  { title: '状态', key: 'status' },
  { title: '操作', key: 'actions' },
]
</script>
<template>
  <section>
    <div class="page-heading">
      <div>
        <p class="section-context">业务归属</p>
        <h1>项目管理</h1>
        <p class="muted">明确负责部门、业务负责人、环境与业务运维支持组。</p>
      </div>
      <Button v-if="can('create')" type="primary" @click="edit(null)"
        >新增项目</Button
      >
    </div>
    <Alert v-if="error" :message="error" type="error" />
    <div class="surface table-surface">
      <div class="table-toolbar">
        <span>当前最多展示 500 个项目</span
        ><Button @click="reload">刷新</Button>
      </div>
      <Table
        :columns="columns"
        :data-source="items"
        :loading="pending"
        row-key="id"
        ><template #bodyCell="{ column, record }"
          ><Tag v-if="column.key === 'status'">{{
            record.archived ? '已归档' : '进行中'
          }}</Tag
          ><Space v-if="column.key === 'actions'"
            ><Button
              v-if="capabilities.includes('resource.access.manage')"
              type="link"
              @click="
                grantTarget = {
                  kind: 'projects',
                  id: record.id,
                  name: record.name,
                }
              "
              >访问授权</Button
            ><Button
              v-if="can('update')"
              type="link"
              @click="edit(record as Project)"
              >编辑</Button
            ><Button
              v-if="can('delete')"
              type="link"
              danger
              @click="remove(record as Project)"
              >删除</Button
            ></Space
          ></template
        ></Table
      >
    </div>
    <ProjectFormDialog
      :open="open"
      :record="editing"
      :departments="departments"
      :groups="groups"
      @close="open = false"
      @saved="reload"
    />
    <ResourceGrantDialog :target="grantTarget" @close="grantTarget = null" />
  </section>
</template>
