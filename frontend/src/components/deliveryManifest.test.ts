import { expect, it } from 'vitest'
import { deliveryManifestErrors } from './deliveryManifest'
it('validates UTF-8 bytes and optional known issues consistently with the server', () => {
  const manifest = {
    asset_ids: ['asset'],
    summary: '中'.repeat(1000),
    runbook: '步骤',
    monitoring: '监控',
    backup: '备份',
    responsibility: '维护',
    known_issues: '',
  }
  expect(deliveryManifestErrors(manifest)).toEqual({})
  manifest.summary += '中'
  expect(deliveryManifestErrors(manifest)['manifest.summary']).toContain(
    '3000 UTF-8 字节',
  )
  manifest.summary = ' \n '
  manifest.known_issues = '中'.repeat(1001)
  expect(Object.keys(deliveryManifestErrors(manifest))).toEqual([
    'manifest.summary',
    'manifest.known_issues',
  ])
})
