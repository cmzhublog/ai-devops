import { createApp } from 'vue'
import { createRouter, createWebHistory } from 'vue-router'
import App from './App.vue'
import 'ant-design-vue/dist/reset.css'
import './assets/main.css'

const router = createRouter({
  history: createWebHistory(),
  routes: [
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
    { path: '/:pathMatch(.*)*', redirect: '/' },
  ],
})

createApp(App).use(router).mount('#app')
