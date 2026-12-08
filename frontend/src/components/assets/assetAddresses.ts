export function assetAddresses(
  attributes: Record<string, unknown>,
  ...fields: string[]
): string[] {
  const values = fields.flatMap((field) =>
    Array.isArray(attributes[field])
      ? (attributes[field] as unknown[]).filter(
          (value): value is string =>
            typeof value === 'string' && value.length > 0,
        )
      : [],
  )
  return [...new Set(values)].sort()
}
