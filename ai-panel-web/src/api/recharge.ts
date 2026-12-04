import { get, post } from './request'

export interface RechargeSKU {
  id: number
  platform: string
  sku: string
  name: string
  description?: string
  category: string
  priceCny: number
  officialUsd?: number
  badge?: string
  sortOrder?: number
  validityDays?: number
  quotaType?: string
}

export interface RechargeOrder {
  id: number
  externalOrderId: string
  sku: string
  skuName?: string
  category?: string
  badge?: string
  quantity: number
  amount: number
  currency?: string
  status: string
  buyerMessage?: string
  deliveryContent?: string
  deliveryTime?: string
  createdAt: string
}

export const rechargeApi = {
  listSkus: (category?: string) =>
    get<RechargeSKU[]>('/recharge/skus', { params: category ? { category } : {} }),

  createOrder: (data: {
    sku: string
    quantity?: number
    buyerNick?: string
    buyerPhone?: string
    buyerEmail?: string
    buyerMessage?: string
  }) => post<RechargeOrder>('/recharge/orders', data),

  listMine: () => get<RechargeOrder[]>('/recharge/orders/mine'),

  getMine: (id: number) => get<RechargeOrder>(`/recharge/orders/${id}`),
}
