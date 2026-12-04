import { get, post, put, del } from './request'

export interface MCPServer {
  id: number
  name: string
  transport: string
  command?: string
  args?: unknown
  url?: string
  env?: unknown
  description?: string
  enabled: boolean
  createdAt?: string
  updatedAt?: string
}

export type MCPPayload = Partial<Omit<MCPServer, 'id' | 'createdAt' | 'updatedAt'>>

export const mcpApi = {
  list: () => get<MCPServer[]>('/mcp'),
  get: (id: number) => get<MCPServer>(`/mcp/${id}`),
  create: (data: MCPPayload) => post<MCPServer>('/mcp', data),
  update: (id: number, data: MCPPayload) => put<MCPServer>(`/mcp/${id}`, data),
  remove: (id: number) => del(`/mcp/${id}`),
  toggle: (id: number) => post<MCPServer>(`/mcp/${id}/toggle`),
}
