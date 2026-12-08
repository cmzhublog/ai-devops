export interface ModelField {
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
