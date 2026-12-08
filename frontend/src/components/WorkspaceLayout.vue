<script setup lang="ts">
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import { Button } from 'ant-design-vue'
import { LogoutOutlined } from '@ant-design/icons-vue'
import SidebarNavigation from './SidebarNavigation.vue'
import { navigationGroups, navigationPath } from '../navigation'
import type { User } from '../api/identity'

defineProps<{ user: User; capabilities: string[] }>()
defineEmits<{ logout: [] }>()
const route = useRoute()
const currentGroup = computed(() =>
  navigationGroups.find((group) =>
    group.children.some((entry) => entry.path === navigationPath(route.path)),
  ),
)
const breadcrumbTitle = computed(() =>
  ['工作空间', currentGroup.value?.title, route.meta.title]
    .filter(Boolean)
    .join(' / '),
)
</script>

<template>
  <div class="workspace">
    <aside class="sidebar">
      <RouterLink to="/" class="brand"
        ><span class="brand-symbol">O</span
        ><span>运维管理中心<small>团队协作工作空间</small></span></RouterLink
      >
      <SidebarNavigation :capabilities="capabilities" />
      <div class="sidebar-note">
        <span class="status-dot"></span>已建立加密连接<small
          >仅展示当前授权范围内的信息</small
        >
      </div>
    </aside>
    <div class="workspace-main">
      <header class="topbar">
        <span class="workspace-breadcrumb" :title="breadcrumbTitle"
          >工作空间 <span class="breadcrumb-separator">/</span>
          <template v-if="currentGroup"
            >{{ currentGroup.title
            }}<span class="breadcrumb-separator">/</span></template
          >
          {{ route.meta.title }}</span
        >
        <div class="account">
          <span class="avatar">{{
            user.display_name.slice(0, 1)
          }}</span><span>{{ user.display_name }}</span
          ><Button
            type="text"
            aria-label="退出登录"
            title="退出登录"
            @click="$emit('logout')"
            ><LogoutOutlined
          /></Button>
        </div>
      </header>
      <main id="main-content" class="content"><slot /></main>
      <footer class="workspace-footer">
        运维管理中心 <span>组织有边界，协作有依据。</span>
      </footer>
    </div>
  </div>
</template>
