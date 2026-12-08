import { createApp } from 'vue'
import { createRouter, createWebHistory, type RouteRecordRaw } from 'vue-router'
import { findNavigationEntry } from './navigation'
import App from './App.vue'
import 'ant-design-vue/dist/reset.css'
import './assets/main.css'

const routes: RouteRecordRaw[] = [
  {
    path: '/',
    component: () => import('./views/OverviewView.vue'),
    meta: { title: '工作台' },
  },
  {
    path: '/users',
    component: () => import('./views/UsersView.vue'),
    meta: { title: '用户管理' },
  },
  {
    path: '/departments',
    component: () => import('./views/DepartmentsView.vue'),
    meta: { title: '部门管理' },
  },
  {
    path: '/roles',
    component: () => import('./views/RolesView.vue'),
    meta: { title: '角色权限' },
  },
  {
    path: '/groups',
    component: () => import('./views/GroupsView.vue'),
    meta: { title: '用户组管理' },
  },
  {
    path: '/role-bindings',
    component: () => import('./views/BindingsView.vue'),
    meta: { title: '授权管理' },
  },
  {
    path: '/assets',
    component: () => import('./views/AssetsView.vue'),
    meta: { title: '资产中心' },
  },
  {
    path: '/asset-types',
    component: () => import('./views/AssetTypesView.vue'),
    meta: { title: '资产模型' },
  },
  {
    path: '/asset-groups',
    component: () => import('./views/AssetGroupsView.vue'),
    meta: { title: '资产属组' },
  },
  {
    path: '/asset-relations',
    component: () => import('./views/AssetRelationsView.vue'),
    meta: { title: '资产关系' },
  },
  {
    path: '/ip-addresses',
    component: () => import('./views/IPAddressesView.vue'),
    meta: { title: 'IP 地址' },
  },
  {
    path: '/projects',
    component: () => import('./views/ProjectsView.vue'),
    meta: { title: '项目管理' },
  },
  {
    path: '/audit',
    component: () => import('./views/AuditView.vue'),
    meta: { title: '操作审计' },
  },
  {
    path: '/requests',
    component: () => import('./views/RequestsView.vue'),
    meta: { title: '申请与交付' },
  },
  {
    path: '/workflow-templates',
    component: () => import('./views/WorkflowTemplatesView.vue'),
    meta: { title: '审批模板' },
  },
  {
    path: '/notifications',
    component: () => import('./views/NotificationsView.vue'),
    meta: { title: '站内通知' },
  },
  {
    path: '/cloud-accounts',
    component: () => import('./views/CloudAccountsView.vue'),
    meta: { title: '云账号' },
  },
  {
    path: '/cloud-jobs',
    component: () => import('./views/CloudJobsView.vue'),
    meta: { title: '云同步与差异' },
  },
  { path: '/:pathMatch(.*)*', redirect: '/' },
]
const router = createRouter({
  history: createWebHistory(),
  routes: routes.map((record) => {
    const entry = findNavigationEntry(record.path)
    return {
      ...record,
      meta: {
        ...record.meta,
        ...(entry ? { title: entry.title, permission: entry.permission } : {}),
      },
    }
  }),
})

createApp(App).use(router).mount('#app')
