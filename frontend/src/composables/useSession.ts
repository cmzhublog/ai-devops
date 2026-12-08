import { shallowRef } from 'vue'
import { configureSession } from '../api/client'
import * as identity from '../api/identity'

export function useSession() {
  const user = shallowRef<identity.User | null>(null)
  const capabilities = shallowRef<string[]>([])
  const loading = shallowRef(true)
  const error = shallowRef('')

  function clear() {
    user.value = null
    capabilities.value = []
    configureSession('')
  }
  async function establish(session: identity.Session) {
    configureSession(session.csrf_token, clear)
    const allowed = await identity.getCapabilities()
    capabilities.value = allowed.items
    user.value = session.user
  }
  async function restore() {
    loading.value = true
    try {
      await establish(await identity.getMe())
    } catch (cause) {
      clear()
      if (!(
        cause instanceof Error &&
        'code' in cause &&
        cause.code === 'UNAUTHORIZED'
      ))
        error.value = '暂时无法连接服务，请稍后重试'
    } finally {
      loading.value = false
    }
  }
  async function signIn(input: identity.LoginInput) {
    error.value = ''
    try {
      await establish(await identity.login(input))
    } catch (cause) {
      clear()
      throw cause
    }
  }
  async function signOut() {
    await identity.logout()
    clear()
  }
  return { user, capabilities, loading, error, restore, signIn, signOut }
}
