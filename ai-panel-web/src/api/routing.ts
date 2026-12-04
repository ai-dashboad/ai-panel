import { get, put } from './request'

export type RoutingMode = 'direct' | 'routing' | 'aggregation'

export interface RoutingConfig {
  mode: RoutingMode
  defaultProvider: string
  defaultGroupCode: string
  failover: string[]
  updatedAt?: string
}

export const routingApi = {
  getMode: () => get<RoutingConfig>('/routing/mode'),
  setMode: (data: Partial<RoutingConfig>) => put<RoutingConfig>('/routing/mode', data),
}
