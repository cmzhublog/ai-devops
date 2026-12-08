<script setup lang="ts">
import { computed } from 'vue'
import { useRoute } from 'vue-router'
import { Button } from 'ant-design-vue'
import {
  DashboardOutlined,
  TeamOutlined,
  ApartmentOutlined,
  SafetyOutlined,
  LogoutOutlined,
  DatabaseOutlined,
  NodeIndexOutlined,
} from '@ant-design/icons-vue'
import type { User } from '../api/identity'

const props = defineProps<{ user: User; capabilities: string[] }>()
defineEmits<{ logout: [] }>()
const route = useRoute()
const entries = computed(() =>
  [
    { path: '/', title: '工作台', icon: DashboardOutlined, visible: true },
    {
      path: '/users',
      title: '用户管理',
      icon: TeamOutlined,
      visible: props.capabilities.includes('iam.user.read'),
    },
    {
      path: '/departments',
      title: '部门管理',
      icon: ApartmentOutlined,
      visible: props.capabilities.includes('iam.department.read'),
    },
    {
      path: '/groups',
      title: '用户组管理',
      icon: TeamOutlined,
      visible: props.capabilities.includes('iam.group.read'),
    },
    {
      path: '/role-bindings',
      title: '授权管理',
      icon: SafetyOutlined,
      visible: props.capabilities.includes('iam.binding.read'),
    },
    {
      path: '/roles',
      title: '角色权限',
      icon: SafetyOutlined,
      visible: props.capabilities.includes('iam.role.read'),
    },
    {
      path: '/projects',
      title: '项目管理',
      icon: ApartmentOutlined,
      visible: props.capabilities.includes('project.read'),
    },
    {
      path: '/assets',
      title: '资产中心',
      icon: DatabaseOutlined,
      visible: props.capabilities.includes('cmdb.asset.read'),
    },
    {
      path: '/asset-types',
      title: '资产模型',
      icon: DatabaseOutlined,
      visible: props.capabilities.includes('cmdb.type.read'),
    },
    {
      path: '/asset-groups',
      title: '资产属组',
      icon: DatabaseOutlined,
      visible: props.capabilities.includes('cmdb.group.read'),
    },
    {
      path: '/asset-relations',
      title: '资产关系',
      icon: NodeIndexOutlined,
      visible: props.capabilities.includes('cmdb.relation.read'),
    },
    {
      path: '/ip-addresses',
      title: 'IP 地址',
      icon: DatabaseOutlined,
      visible: props.capabilities.includes('cmdb.ip.read'),
    },
    {
      path: '/requests',
      title: '申请与交付',
      icon: NodeIndexOutlined,
      visible: props.capabilities.includes('request.read'),
    },
    {
      path: '/workflow-templates',
      title: '审批模板',
      icon: NodeIndexOutlined,
      visible: props.capabilities.includes('workflow.template.read'),
    },
    {
      path: '/notifications',
      title: '站内通知',
      icon: TeamOutlined,
      visible: props.capabilities.includes('notification.read'),
    },
    {
      path: '/audit',
      title: '操作审计',
      icon: SafetyOutlined,
      visible: props.capabilities.includes('audit.read'),
    },
    {
      path: '/cloud-accounts',
      title: '云账号',
      icon: DatabaseOutlined,
      visible: props.capabilities.includes('cloud.account.read'),
    },
    {
      path: '/cloud-jobs',
      title: '云同步与差异',
      icon: DatabaseOutlined,
      visible: props.capabilities.includes('cloud.sync.read'),
    },
  ].filter((item) => item.visible),
)
</script>

<template>
  <div class="workspace">
    <aside class="sidebar">
      <RouterLink to="/" class="brand"
        ><span class="brand-symbol">O</span
        ><span>运维管理中心<small>团队协作工作空间</small></span></RouterLink
      >
      <nav aria-label="主导航">
        <p class="nav-caption">工作空间</p>
        <RouterLink
          v-for="entry in entries"
          :key="entry.path"
          :to="entry.path"
          :class="['nav-entry', { selected: route.path === entry.path }]"
        >
          <component :is="entry.icon" /><span>{{ entry.title }}</span>
        </RouterLink>
      </nav>
      <div class="sidebar-note">
        <span class="status-dot"></span>已建立加密连接<small
          >仅展示当前授权范围内的信息</small
        >
      </div>
    </aside>
    <div class="workspace-main">
      <header class="topbar">
        <span
          >工作空间 <span class="breadcrumb-separator">/</span>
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
