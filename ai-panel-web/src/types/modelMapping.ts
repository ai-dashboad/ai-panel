export interface ModelMapping {
  id: number
  /** exact public model name, or a prefix with one trailing wildcard, e.g. `claude-*` */
  publicModel: string
  /** upstream model name; may end in `*` when publicModel is a wildcard (suffix is carried over) */
  upstreamModel: string
  /** optional provider-code restriction ('' = every provider) */
  providerCode: string
  /** optional visibility groups (user role today); empty = everyone */
  groupCodes: string[]
  enabled: boolean
  description: string
  wildcard: boolean
  createdAt: string
  updatedAt: string
}

export interface ModelMappingInput {
  publicModel: string
  upstreamModel: string
  providerCode?: string
  groupCodes?: string[]
  enabled?: boolean
  description?: string
}
