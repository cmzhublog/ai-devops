<script setup lang="ts">
import { onMounted } from 'vue'
import {
  Alert,
  Button,
  List,
  ListItem,
  Space,
  Tag,
  message,
} from 'ant-design-vue'
import {
  listNotifications,
  readNotification,
  type Notification,
} from '../api/workflow'
import { useRemoteList } from '../composables/useRemoteList'
const { items, pending, error, reload } = useRemoteList<Notification>(
  async (signal) => (await listNotifications(signal)).items,
)
onMounted(reload)
async function mark(row: Notification) {
  try {
    await readNotification(row.id)
    await reload()
  } catch (cause) {
    message.error(cause instanceof Error ? cause.message : '标记失败')
  }
}
</script>
<template>
  <section>
    <div class="page-heading">
      <div>
        <p class="section-context">协作消息</p>
        <h1>站内通知</h1>
        <p class="muted">
          展示最近 100 条待办、超时和流程状态通知，详情访问仍按当前权限校验。
        </p>
      </div>
      <Button @click="reload">刷新</Button>
    </div>
    <Alert v-if="error" :message="error" type="error" />
    <div class="surface">
      <List :data-source="items" :loading="pending"
        ><template #renderItem="{ item }"
          ><ListItem
            ><div>
              <Tag v-if="!item.read_at" color="cyan">未读</Tag
              ><strong>{{ item.message }}</strong>
              <p class="muted">
                {{ new Date(item.created_at).toLocaleString() }}
              </p>
            </div>
            <Space
              ><RouterLink
                :to="{ path: '/requests', query: { id: item.object_id } }"
                >查看申请</RouterLink
              ><Button v-if="!item.read_at" type="link" @click="mark(item)"
                >标为已读</Button
              ></Space
            ></ListItem
          ></template
        ></List
      >
    </div>
  </section>
</template>
