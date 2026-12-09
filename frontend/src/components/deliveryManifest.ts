import type { DeliveryManifest } from '../api/workflow'

type TextField = Exclude<keyof DeliveryManifest, 'asset_ids'>
export const deliveryFields: {
  key: TextField
  label: string
  required: boolean
  hint: string
}[] = [
  {
    key: 'summary',
    label: '配置与交付摘要',
    required: true,
    hint: '说明交付资源、规格及配置变更。',
  },
  {
    key: 'runbook',
    label: 'Runbook 引用',
    required: true,
    hint: '填写受控操作文档链接或启停、排障步骤。',
  },
  {
    key: 'monitoring',
    label: '监控说明',
    required: true,
    hint: '说明监控入口、告警项和接收人；未配置时如实说明。',
  },
  {
    key: 'backup',
    label: '备份说明',
    required: true,
    hint: '说明备份策略、保留周期和恢复方法；未配置时如实说明。',
  },
  {
    key: 'responsibility',
    label: '使用与维护责任',
    required: true,
    hint: '明确使用人、维护人及故障联系或责任边界。',
  },
  {
    key: 'known_issues',
    label: '已知问题（选填）',
    required: false,
    hint: '记录已知风险、限制或后续事项。',
  },
]

export function deliveryManifestErrors(
  manifest: DeliveryManifest,
): Record<string, string> {
  const errors: Record<string, string> = {}
  if (manifest.asset_ids.length < 1 || manifest.asset_ids.length > 20)
    errors['manifest.asset_ids'] = '请选择 1–20 个交付资产'
  for (const field of deliveryFields) {
    const value = manifest[field.key]
    if (field.required && !value.trim())
      errors['manifest.' + field.key] = '请填写' + field.label
    else if (new TextEncoder().encode(value).length > 3000)
      errors['manifest.' + field.key] =
        field.label + '不能超过 3000 UTF-8 字节（中文通常占 3 字节）'
  }
  return errors
}
