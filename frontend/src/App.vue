<script setup lang="ts">
import { computed, onMounted } from 'vue'
import { ConfigProvider, Spin, message } from 'ant-design-vue'
import zhCN from 'ant-design-vue/es/locale/zh_CN'
import { useSession } from './composables/useSession'
import LoginView from './views/LoginView.vue'
import WorkspaceLayout from './components/WorkspaceLayout.vue'

const session = useSession()
const { user, capabilities, loading, error } = session
const theme = {
  token: {
    colorPrimary: '#087f8c',
    borderRadius: 6,
    fontFamily: '"PingFang SC", "Microsoft YaHei", sans-serif',
  },
}
const signedIn = computed(() => user.value !== null)
onMounted(session.restore)
async function signOut() {
  try {
    await session.signOut()
  } catch {
    message.error('退出未完成，请重试')
  }
}
</script>

<template>
  <ConfigProvider :locale="zhCN" :theme="theme">
    <div v-if="loading" class="app-loading" role="status">
      <Spin size="large" />正在连接运维管理中心
    </div>
    <WorkspaceLayout
      v-else-if="signedIn && user"
      :user="user"
      :capabilities="capabilities"
      @logout="signOut"
    >
      <RouterView v-slot="{ Component }">
        <component :is="Component" :user="user" :capabilities="capabilities" />
      </RouterView>
    </WorkspaceLayout>
    <LoginView
      v-else
      :connection-error="error"
      :sign-in="session.signIn"
      @retry="session.restore"
    />
  </ConfigProvider>
</template>
