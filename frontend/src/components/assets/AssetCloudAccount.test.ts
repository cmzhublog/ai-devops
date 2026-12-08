/* eslint-disable vue/one-component-per-file -- App fixtures exercise the shared provenance label. */
import { createApp, h } from 'vue'
import { expect, it } from 'vitest'
import AssetCloudAccount from './AssetCloudAccount.vue'
it('shows the cloud account name and distinguishing code as text', () => {
  const root = document.createElement('div')
  const app = createApp({
    render: () =>
      h(AssetCloudAccount, {
        name: '<b>泰国阿里云账户</b>',
        code: 'th_aliyun_project',
      }),
  })
  app.mount(root)
  expect(root.textContent).toContain('<b>泰国阿里云账户</b>')
  expect(root.querySelector('small')?.textContent).toBe('th_aliyun_project')
  expect(root.querySelector('b')).toBeNull()
  app.unmount()
})
it('shows an empty placeholder for assets without a trusted cloud association', () => {
  const root = document.createElement('div')
  const app = createApp({
    render: () => h(AssetCloudAccount, { name: '', code: '' }),
  })
  app.mount(root)
  expect(root.textContent).toBe('—')
  app.unmount()
})
