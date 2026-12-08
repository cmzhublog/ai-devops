import { onScopeDispose, shallowRef } from 'vue'

export function useRemoteList<T>(
  fetchItems: (signal: AbortSignal) => Promise<T[]>,
) {
  const items = shallowRef<T[]>([])
  const pending = shallowRef(false)
  const error = shallowRef('')
  let active: AbortController | undefined
  async function reload() {
    active?.abort()
    const controller = new AbortController()
    active = controller
    pending.value = true
    error.value = ''
    try {
      const result = await fetchItems(controller.signal)
      if (!controller.signal.aborted) items.value = result
    } catch (cause) {
      if (!controller.signal.aborted)
        error.value =
          cause instanceof Error ? cause.message : '加载失败，请重试'
    } finally {
      if (!controller.signal.aborted) pending.value = false
    }
  }
  onScopeDispose(() => active?.abort())
  return { items, pending, error, reload }
}
