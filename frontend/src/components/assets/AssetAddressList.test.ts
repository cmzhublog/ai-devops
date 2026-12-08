/* eslint-disable vue/one-component-per-file -- Two app harnesses verify shared address display behavior. */
import { createApp, h } from 'vue'
import { expect, it } from 'vitest'
import AssetAddressList from './AssetAddressList.vue'
it('shows all public and elastic addresses once, ignoring non-address values', () => {
  const root = document.createElement('div')
  const app = createApp({
    render: () =>
      h(AssetAddressList, {
        attributes: {
          public_ips: ['192.0.2.1', null],
          eip_addresses: ['192.0.2.1', '198.51.100.1'],
        },
        fields: ['public_ips', 'eip_addresses'],
      }),
  })
  app.mount(root)
  expect(
    [...root.querySelectorAll('div')].map((node) => node.textContent),
  ).toEqual(['192.0.2.1', '198.51.100.1'])
  app.unmount()
})
it('shows an explicit placeholder for assets whose IP has not been collected', () => {
  const root = document.createElement('div')
  const app = createApp({
    render: () =>
      h(AssetAddressList, { attributes: {}, fields: ['private_ips'] }),
  })
  app.mount(root)
  expect(root.textContent).toBe('—')
  app.unmount()
})
