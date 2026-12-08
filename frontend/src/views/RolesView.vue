<script setup lang="ts">
import { onMounted } from 'vue'
import { Alert, Button, Table, Tag } from 'ant-design-vue'
import { ReloadOutlined } from '@ant-design/icons-vue'
import { listRoles, type Role } from '../api/identity'
import { useRemoteList } from '../composables/useRemoteList'

const { items, pending, error, reload } = useRemoteList<Role>(
  async (signal) => (await listRoles(signal)).items,
)
const columns = [
  { title: '角色名称', dataIndex: 'name' },
  { title: '角色编码', dataIndex: 'code' },
  { title: '操作权限', key: 'permissions' },
]
onMounted(reload)
</script>

<template>
  <section>
    <div class="page-heading">
      <div>
        <p class="section-context">组织与权限</p>
        <h1>角色权限</h1>
        <p class="muted">角色定义允许的操作，授权绑定进一步限定数据范围。</p>
      </div>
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
          >角色定义 <span class="count-badge">{{ items.length }}</span></strong
        ><Button :loading="pending" @click="reload"
          ><ReloadOutlined />刷新</Button
        >
      </div>
      <Table
        :data-source="items"
        :columns="columns"
        :loading="pending"
        row-key="id"
        :pagination="false"
        :scroll="{ x: 700 }"
        ><template #bodyCell="{ column, record }"
          ><div v-if="column.key === 'permissions'" class="permission-tags">
            <Tag v-for="permission in record.permissions" :key="permission">{{
              permission
            }}</Tag>
          </div></template
        ><template #emptyText>暂无可查看的角色定义</template></Table
      >
    </section>
    <p class="data-scope-hint">
      当前版本提供角色定义查询。授权配置、用户组及项目范围将在后续阶段开放。
    </p>
  </section>
</template>
