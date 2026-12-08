import { onScopeDispose, shallowRef } from 'vue'

export function useDetails<T>(
  load: (id: string, signal: AbortSignal) => Promise<T>,
) {
  const open = shallowRef(false)
  const record = shallowRef<T | null>(null)
  const pending = shallowRef(false)
  const error = shallowRef('')
  let active: AbortController | undefined
  function close() {
    active?.abort()
    open.value = false
    record.value = null
  }
  async function show(id: string) {
    active?.abort()
    const controller = new AbortController()
    active = controller
    open.value = true
    record.value = null
    pending.value = true
    error.value = ''
    try {
      const result = await load(id, controller.signal)
      if (!controller.signal.aborted) record.value = result
    } catch (cause) {
      if (!controller.signal.aborted)
        error.value = cause instanceof Error ? cause.message : '详情加载失败'
    } finally {
      if (!controller.signal.aborted) pending.value = false
    }
  }
  onScopeDispose(() => active?.abort())
  return { open, record, pending, error, show, close }
}
