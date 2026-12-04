import type { CatalogModel } from '@/types/model'

interface Envelope<T> {
  code: number
  message: string
  data: T
}

/** Unauthenticated catalog fetch for public pricing/docs (avoids axios auth side-effects). */
export async function fetchPublicModels(): Promise<CatalogModel[]> {
  const res = await fetch('/api/v1/models', {
    headers: { Accept: 'application/json' },
  })
  if (!res.ok) {
    throw new Error(`HTTP ${res.status}`)
  }
  const json = (await res.json()) as Envelope<CatalogModel[]>
  if (json.code !== 0 && json.code !== 200) {
    throw new Error(json.message || 'catalog error')
  }
  return Array.isArray(json.data) ? json.data : []
}
