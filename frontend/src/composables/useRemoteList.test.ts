import { effectScope } from 'vue'
import { describe, expect, it } from 'vitest'
import { useRemoteList } from './useRemoteList'

describe('remote list request ownership', () => {
  it('does not let an obsolete response replace the current list', async () => {
    const pending: {
      signal: AbortSignal
      resolve: (items: string[]) => void
    }[] = []
    const scope = effectScope()
    const list = scope.run(() =>
      useRemoteList<string>(
        (signal) => new Promise((resolve) => pending.push({ signal, resolve })),
      ),
    )
    if (!list) throw new Error('missing scope')
    const oldRequest = list.reload()
    const currentRequest = list.reload()
    expect(pending[0]?.signal.aborted).toBe(true)
    pending[1]?.resolve(['current'])
    await currentRequest
    pending[0]?.resolve(['obsolete'])
    await oldRequest
    expect(list.items.value).toEqual(['current'])
    scope.stop()
    expect(pending[1]?.signal.aborted).toBe(true)
  })
})
