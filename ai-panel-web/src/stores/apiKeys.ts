import { create } from 'zustand'
import type { ApiKey, CreateApiKeyRequest } from '@/types/apiKey'
import { apiKeyApi } from '@/api/apiKey'

interface ApiKeyState {
  keys: ApiKey[]
  loading: boolean
  fetchKeys: () => Promise<void>
  createKey: (payload: CreateApiKeyRequest) => Promise<unknown>
  deleteKey: (id: string) => Promise<void>
  regenerateKey: (id: string) => Promise<unknown>
}

export const useApiKeyStore = create<ApiKeyState>((set, get) => ({
  keys: [],
  loading: false,
  fetchKeys: async () => {
    set({ loading: true })
    try {
      const res = await apiKeyApi.listKeys()
      set({ keys: res.data.list || [] })
    } finally {
      set({ loading: false })
    }
  },
  createKey: async (payload) => {
    const res = await apiKeyApi.createKey(payload)
    await get().fetchKeys()
    return res.data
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
