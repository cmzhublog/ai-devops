/* eslint-disable vue/one-component-per-file -- Modal and app fixtures keep real template form behavior. */
import { createApp, h, nextTick, type App } from 'vue'
import { afterEach, beforeEach, expect, it, vi } from 'vitest'
import WorkflowTemplatesView from './WorkflowTemplatesView.vue'
const mocks = vi.hoisted(() => ({ check: vi.fn(), publish: vi.fn() }))
const record = {
  id: 'template',
  version_id: 'version',
  code: 'flow-test',
  name: '有效模板',
  kind: 'resource',
  department_id: 'department',
  project_id: 'project',
  environment: 'development',
  priority: 100,
  enabled: true,
  version: 1,
  definition: {
    nodes: [
      {
        name: '组长审批',
        kind: 'approval',
        mode: 'any',
        group_id: 'group',
        timeout_hours: 24,
      },
      {
        name: '运维执行',
        kind: 'execution',
        mode: 'any',
        group_id: 'project_support',
        timeout_hours: 24,
      },
      {
        name: '申请人验收',
        kind: 'acceptance',
        mode: 'any',
        group_id: 'applicant',
        timeout_hours: 24,
      },
    ],
  },
}
vi.mock('../api/workflow', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../api/workflow')>()),
  listTemplates: vi.fn(async () => ({ items: [record] })),
  validateWorkflowConfiguration: mocks.check,
  publishTemplate: mocks.publish,
}))
vi.mock('../api/identity', () => ({
  listGroups: vi.fn(async () => ({
    items: [
      {
        id: 'group',
        code: 'group',
        name: '候选组',
        member_ids: ['user'],
        version: 1,
      },
    ],
  })),
  listDepartments: vi.fn(async () => ({
    items: [{ id: 'department', name: '研发', parent_id: '', version: 1 }],
  })),
}))
vi.mock('../api/cmdb', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../api/cmdb')>()),
  listProjects: vi.fn(async () => ({
    items: [
      {
        id: 'project',
        code: 'project',
        name: '项目',
        department_id: 'department',
        environment: 'development',
        archived: false,
      },
    ],
  })),
}))
vi.mock('ant-design-vue', async (importOriginal) => {
  const actual = await importOriginal<typeof import('ant-design-vue')>()
  const { defineComponent, h } = await import('vue')
  return {
    ...actual,
    message: { ...actual.message, success: vi.fn() },
    Modal: defineComponent({
      props: { open: Boolean },
      setup:
        (props, { slots }) =>
        () =>
          props.open ? h('div', slots.default?.()) : null,
    }),
  }
})
let app: App, root: HTMLDivElement
beforeEach(() => {
  mocks.check.mockReset()
  mocks.publish.mockReset().mockResolvedValue({ id: 'template' })
  vi.stubGlobal(
    'matchMedia',
    vi.fn(() => ({
      matches: false,
      addListener: vi.fn(),
      removeListener: vi.fn(),
      addEventListener: vi.fn(),
      removeEventListener: vi.fn(),
    })),
  )
  root = document.createElement('div')
  document.body.appendChild(root)
  app = createApp({
    render: () =>
      h(WorkflowTemplatesView, {
        capabilities: ['workflow.template.manage', 'workflow.template.read'],
      }),
  })
  app.mount(root)
})
afterEach(() => {
  app.unmount()
  root.remove()
  vi.unstubAllGlobals()
})
async function edit() {
  await vi.waitFor(() =>
    expect(
      [...root.querySelectorAll('button')].some((button) =>
        button.textContent?.includes('发布新版本'),
      ),
    ).toBe(true),
  )
  ;[...root.querySelectorAll('button')]
    .find((button) => button.textContent?.includes('发布新版本'))!
    .click()
  await nextTick()
  await nextTick()
}
function submit() {
  root
    .querySelector('form')!
    .dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }))
}
it('shows actionable node diagnostics and prevents publishing an invalid configuration', async () => {
  mocks.check.mockResolvedValue({
    valid: false,
    warnings: [],
    nodes: [
      {
        index: 0,
        name: '组长审批',
        group_name: '候选组',
        total_members: 1,
        qualified_members: 0,
        issues: ['没有合格处理人'],
        notes: ['缺少节点操作权限：1 人'],
      },
    ],
  })
  await edit()
  submit()
  await vi.waitFor(() => expect(root.textContent).toContain('配置检查未通过'))
  expect(root.textContent).toContain('缺少节点操作权限：1 人')
  expect(root.textContent).toContain('组名不代表资格')
  expect(mocks.publish).not.toHaveBeenCalled()
})
it('checks current configuration before publishing a new template version', async () => {
  mocks.check.mockResolvedValue({ valid: true, warnings: [], nodes: [] })
  await edit()
  submit()
  await vi.waitFor(() => expect(mocks.publish).toHaveBeenCalledOnce())
  expect(mocks.check).toHaveBeenCalledOnce()
  expect(mocks.publish).toHaveBeenCalledWith(
    'template',
    expect.objectContaining({ version: 1, project_id: 'project' }),
  )
})
