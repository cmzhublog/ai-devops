export interface NavigationEntry {
  path: string
  title: string
  permission?: string
}
export interface NavigationGroup {
  id: string
  title: string
  children: NavigationEntry[]
}
export const workbench: NavigationEntry = { path: '/', title: '工作台' }
// Parent groups aggregate child visibility; they do not grant extra permissions.
export const navigationGroups: NavigationGroup[] = [
  {
    id: 'identity',
    title: '用户管理',
    children: [
      { path: '/users', title: '用户管理', permission: 'iam.user.read' },
      {
        path: '/departments',
        title: '部门管理',
        permission: 'iam.department.read',
      },
      { path: '/groups', title: '用户组管理', permission: 'iam.group.read' },
      { path: '/roles', title: '角色权限', permission: 'iam.role.read' },
      {
        path: '/role-bindings',
        title: '授权管理',
        permission: 'iam.binding.read',
      },
    ],
  },
  {
    id: 'assets',
    title: '资产管理',
    children: [
      { path: '/projects', title: '项目管理', permission: 'project.read' },
      { path: '/assets', title: '资产中心', permission: 'cmdb.asset.read' },
      { path: '/asset-types', title: '资产模型', permission: 'cmdb.type.read' },
      {
        path: '/asset-groups',
        title: '资产属组',
        permission: 'cmdb.group.read',
      },
      {
        path: '/asset-relations',
        title: '资产关系',
        permission: 'cmdb.relation.read',
      },
      { path: '/ip-addresses', title: 'IP 地址', permission: 'cmdb.ip.read' },
    ],
  },
  {
    id: 'workflow',
    title: '审批流程',
    children: [
      { path: '/requests', title: '申请与交付', permission: 'request.read' },
      {
        path: '/workflow-templates',
        title: '审批模板',
        permission: 'workflow.template.read',
      },
    ],
  },
  {
    id: 'cloud',
    title: '云资源管理',
    children: [
      {
        path: '/cloud-accounts',
        title: '云账号',
        permission: 'cloud.account.read',
      },
      {
        path: '/cloud-jobs',
        title: '云同步与差异',
        permission: 'cloud.sync.read',
      },
    ],
  },
  {
    id: 'system',
    title: '系统管理',
    children: [
      {
        path: '/notifications',
        title: '站内通知',
        permission: 'notification.read',
      },
      { path: '/audit', title: '操作审计', permission: 'audit.read' },
    ],
  },
]
export function navigationPath(path: string): string {
  return path.replace(/\/+$/, '') || '/'
}
export function findNavigationEntry(path: string): NavigationEntry | undefined {
  const canonical = navigationPath(path)
  return canonical === '/'
    ? workbench
    : navigationGroups
        .flatMap((group) => group.children)
        .find((entry) => entry.path === canonical)
}
export function visibleNavigation(
  capabilities: readonly string[],
): NavigationGroup[] {
  const allowed = new Set(capabilities)
  return navigationGroups
    .map((group) => ({
      ...group,
      children: group.children.filter(
        (entry) => !entry.permission || allowed.has(entry.permission),
      ),
    }))
    .filter((group) => group.children.length > 0)
}
export function canVisitNavigation(
  entry: NavigationEntry | undefined,
  capabilities: readonly string[],
): boolean {
  return (
    !!entry && (!entry.permission || capabilities.includes(entry.permission))
  )
}
