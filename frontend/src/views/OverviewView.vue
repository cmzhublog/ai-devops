<script setup lang="ts">
import { computed, onMounted, onScopeDispose, shallowRef } from 'vue'
import { Alert, Button } from 'ant-design-vue'
import {
  TeamOutlined,
  ApartmentOutlined,
  SafetyOutlined,
  CheckCircleOutlined,
} from '@ant-design/icons-vue'
import {
  listUsers,
  listDepartments,
  listRoles,
  type User,
} from '../api/identity'

const props = defineProps<{ user: User; capabilities: string[] }>()
const counts = shallowRef<Record<string, number>>({})
const pending = shallowRef(false)
const error = shallowRef('')
const controller = new AbortController()
onScopeDispose(() => controller.abort())
const sections = computed(() =>
  [
    {
      title: '用户',
      key: 'users',
      path: '/users',
      action: 'iam.user.read',
      icon: TeamOutlined,
      description: '管理账号与访问状态',
    },
    {
      title: '部门',
      key: 'departments',
      path: '/departments',
      action: 'iam.department.read',
      icon: ApartmentOutlined,
      description: '维护组织层级与归属',
    },
    {
      title: '角色',
      key: 'roles',
      path: '/roles',
      action: 'iam.role.read',
      icon: SafetyOutlined,
      description: '维护角色及操作权限',
    },
  ].filter((section) => props.capabilities.includes(section.action)),
)
async function load() {
  pending.value = true
  error.value = ''
  const result: Record<string, number> = {}
  try {
    const tasks: Promise<void>[] = []
    if (props.capabilities.includes('iam.user.read'))
      tasks.push(
        listUsers(1, controller.signal).then((page) => {
          result.users = page.total
        }),
      )
    if (props.capabilities.includes('iam.department.read'))
      tasks.push(
        listDepartments(controller.signal).then((page) => {
          result.departments = page.total
        }),
      )
    if (props.capabilities.includes('iam.role.read'))
      tasks.push(
        listRoles(controller.signal).then((page) => {
          result.roles = page.items.length
        }),
      )
    await Promise.all(tasks)
    if (!controller.signal.aborted) counts.value = result
  } catch (cause) {
    if (!controller.signal.aborted)
      error.value = cause instanceof Error ? cause.message : '概览加载失败'
  } finally {
    if (!controller.signal.aborted) pending.value = false
  }
}
onMounted(load)
</script>

<template>
  <section>
    <div class="page-heading">
      <div>
        <p class="section-context">工作台</p>
        <h1>{{ user.display_name }}，欢迎回来</h1>
        <p class="muted">连接团队、资产与审批，追踪资源的完整交付过程。</p>
      </div>
      <span class="date-label">{{
        new Intl.DateTimeFormat('zh-CN', { dateStyle: 'long' }).format(
          new Date(),
        )
      }}</span>
    </div>
    <Alert
      v-if="error"
      type="error"
      :message="error"
      show-icon
      class="form-alert"
      ><template #action
        ><Button size="small" @click="load">重试</Button></template
      ></Alert
    >
    <div v-if="sections.length" class="overview-grid">
      <RouterLink
        v-for="section in sections"
        :key="section.key"
        :to="section.path"
        class="overview-entry"
      >
        <div class="metric-heading">
          <span>{{ section.title }}</span><component :is="section.icon" />
        </div>
        <strong>{{ pending ? '—' : (counts[section.key] ?? '—') }}</strong>
        <p>{{ section.description }}</p>
        <span class="metric-link">进入管理</span>
      </RouterLink>
    </div>
    <div v-else class="surface empty-panel">
      <h2>账号已就绪</h2>
      <p class="muted">
        当前尚未分配管理权限。如需访问团队资源，请联系管理员。
      </p>
    </div>
    <div class="overview-bottom">
      <section class="surface">
        <div class="surface-heading">
          <h2>工作空间状态</h2>
          <span class="subtle-badge">基础能力</span>
        </div>
        <div class="health-line">
          <CheckCircleOutlined />
          <div>
            <strong>账号与组织服务已连接</strong>
            <p class="muted">当前会话有效，数据按你的授权范围显示。</p>
          </div>
        </div>
        <div class="scope-note">
          <h3>访问边界</h3>
          <p>
            新增账号默认不具备管理权限。角色的操作权限和部门范围共同决定实际访问能力。
          </p>
        </div>
      </section>
      <section class="surface roadmap">
        <div class="surface-heading"><h2>能力建设进度</h2></div>
        <ol>
          <li class="current">
            <strong>组织与权限基础</strong
            ><span>用户、部门、角色、属组与授权治理</span>
          </li>
          <li>
            <strong>统一资产管理</strong
            ><span>模型版本、资产、IPAM、关系与回收站</span>
          </li>
          <li>
            <strong>审批与交付</strong><span>逐级审批、运维处理与开发验收</span>
          </li>
        </ol>
      </section>
    </div>
  </section>
</template>
