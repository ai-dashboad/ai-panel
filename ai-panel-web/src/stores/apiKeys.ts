import { create } from 'zustand'
import type { ApiKey, CreateApiKeyRequest } from '@/types/apiKey'
import { apiKeyApi } from '@/api/apiKey'

interface ApiKeyState {
  keys: ApiKey[]
  loading: boolean
  fetchKeys: (silent?: boolean) => Promise<void>
  createKey: (payload: CreateApiKeyRequest) => Promise<unknown>
  updateKey: (id: string, payload: Partial<CreateApiKeyRequest>) => Promise<void>
  deleteKey: (id: string) => Promise<void>
  regenerateKey: (id: string) => Promise<unknown>
}

export const useApiKeyStore = create<ApiKeyState>((set, get) => ({
  keys: [],
  loading: false,
  // silent = background refresh of live usage: no spinner
  fetchKeys: async (silent = false) => {
    if (!silent) set({ loading: true })
    try {
      const res = await apiKeyApi.listKeys()
      set({ keys: res.data.list || [] })
    } finally {
      if (!silent) set({ loading: false })
    }
  },
  createKey: async (payload) => {
    const res = await apiKeyApi.createKey(payload)
    await get().fetchKeys()
    return res.data
  },
  updateKey: async (id, payload) => {
    await apiKeyApi.updateKey(id, payload)
    await get().fetchKeys(true)
  },
  deleteKey: async (id) => {
    await apiKeyApi.deleteKey(id)
    set({ keys: get().keys.filter((k) => k.id !== id) })
  },
  regenerateKey: async (id) => {
    const res = await apiKeyApi.regenerateKey(id)
    await get().fetchKeys()
    return res.data
  },
}))
