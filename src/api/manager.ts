import { getUrlFromBackend } from '@/helper/utils'
import { activeBackend } from '@/store/setup'
import { ref, watch } from 'vue'

export type ManagedObject = Record<string, unknown>
export type ManagedRule = { type: string; value: string; target: string; enabled: boolean }
export type ManagedCategory = {
  name: string
  provider: string
  target: string
  enabled: boolean
}
export type ManagedModel = {
  providers: Record<string, ManagedObject>
  groups: ManagedObject[]
  ruleProviders: Record<string, ManagedObject>
  rules: ManagedRule[]
  categories: ManagedCategory[]
}
export type ManagerState = {
  revision: string
  model: ManagedModel
  conflict: boolean
  dirty: boolean
  canRollback: boolean
}

export const managerAvailable = ref(false)

export const managerRequest = async <T>(action: string, body?: unknown): Promise<T> => {
  const backend = activeBackend.value
  if (!backend || backend.type === 'dae') throw new Error('Mihomo manager is not connected')
  const response = await fetch(`${getUrlFromBackend(backend)}/manager/${action}`, {
    method: body === undefined ? 'GET' : 'POST',
    headers: {
      Authorization: `Bearer ${backend.password}`,
      ...(body === undefined ? {} : { 'Content-Type': 'application/json' }),
    },
    body: body === undefined ? undefined : JSON.stringify(body),
    credentials: 'omit',
    signal: AbortSignal.timeout(90000),
  })
  const data = await response.json().catch(() => null)
  if (!response.ok) throw new Error(data?.message || `HTTP ${response.status}`)
  return data as T
}

let generation = 0
watch(
  activeBackend,
  async (backend) => {
    const current = ++generation
    managerAvailable.value = false
    if (!backend || backend.type === 'dae') return
    try {
      const state = await managerRequest<ManagerState>('state')
      if (current === generation) managerAvailable.value = !!state.revision && !!state.model
    } catch {}
  },
  { immediate: true, deep: true },
)
