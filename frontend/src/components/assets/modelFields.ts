export interface ModelField {
  hint: string
  key: string
  title: string
  type: string
  required: boolean
  options: { label: string; value: string }[]
  maximum?: number
  minimum?: number
  maxLength?: number
}
export function modelFields(schema: Record<string, unknown>): ModelField[] {
  const properties = schema.properties
  if (
    !properties ||
    typeof properties !== 'object' ||
    Array.isArray(properties)
  )
    return []
  return Object.entries(properties).flatMap(([key, raw]) => {
    if (!raw || typeof raw !== 'object' || Array.isArray(raw)) return []
    const field = raw as Record<string, unknown>
    return [
      {
        hint: fieldHint(field),
        key,
        title: typeof field.title === 'string' ? field.title : key,
        type: typeof field.type === 'string' ? field.type : 'string',
        required:
          Array.isArray(schema.required) && schema.required.includes(key),
        options: Array.isArray(field.enum)
          ? field.enum
              .filter((v): v is string => typeof v === 'string')
              .map((value) => ({ label: value, value }))
          : [],
        minimum: typeof field.minimum === 'number' ? field.minimum : undefined,
        maximum: typeof field.maximum === 'number' ? field.maximum : undefined,
        maxLength:
          typeof field.maxLength === 'number' ? field.maxLength : undefined,
      },
    ]
  })
}

function fieldHint(field: Record<string, unknown>): string {
  const descriptions: Record<string, string> = {
    string: '文本',
    integer: '整数（不支持小数）',
    number: '数字',
    boolean: '是 / 否',
    array: 'JSON 数组',
    object: 'JSON 对象（不允许额外字段）',
  }
  const parts = [descriptions[String(field.type)] ?? '请按模型类型填写']
  if (typeof field.maxLength === 'number')
    parts.push(`最多 ${field.maxLength} 个字符`)
  if (typeof field.minimum === 'number') parts.push(`最小值 ${field.minimum}`)
  if (typeof field.maximum === 'number') parts.push(`最大值 ${field.maximum}`)
  if (typeof field.maxItems === 'number')
    parts.push(`最多 ${field.maxItems} 项`)
  if (Array.isArray(field.enum))
    parts.push(
      `可选值：${field.enum.map((value) => JSON.stringify(value)).join('、')}`,
    )
  if (typeof field.format === 'string') parts.push(`格式：${field.format}`)
  if (typeof field.pattern === 'string')
    parts.push(`匹配规则：${field.pattern}`)
  return parts.join('；') + '。'
}
