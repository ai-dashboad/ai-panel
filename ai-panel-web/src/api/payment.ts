import { get, post, put } from './request'

export type PaymentProvider = 'stripe' | 'epay' | 'alipay' | 'wechat' | 'usdt'
export type PaymentPurpose = 'balance_topup' | 'sku_order'
export type PaymentStatus = 'pending' | 'paid' | 'failed' | 'expired' | 'refunded'

export interface PaymentMethod {
  provider: PaymentProvider
  /** redirect | qr | address */
  kind: 'redirect' | 'qr' | 'address'
  channels: string[]
}

export interface PaymentMethods {
  methods: PaymentMethod[]
  cnyPerUsd: number
  minAmountCny: number
  maxAmountCny: number
  orderTtlMinutes: number
}

export interface PaymentOrder {
  id: number
  orderNo: string
  userId: number
  provider: PaymentProvider
  channel: string
  purpose: PaymentPurpose
  sku: string
  quantity: number
  skuOrderId: number | null
  amountCny: number
  amountUsd: number
  currency: string
  payAmount: number
  creditUsd: number
  status: PaymentStatus
  providerTradeNo: string
  payUrl: string
  qrCode: string
  payAddress: string
  failReason: string
  paidAt: string | null
  createdAt: string
  expiresAt: string
}

export interface AdminPaymentOrder extends PaymentOrder {
  username: string
  rawNotify: string
}

export interface CreatePaymentRequest {
  provider: PaymentProvider
  channel?: string
  purpose: PaymentPurpose
  amount?: number
  sku?: string
  quantity?: number
  buyerPhone?: string
  buyerMessage?: string
}

export interface PaymentFieldSpec {
  key: string
  secret: boolean
  required: boolean
  multiline: boolean
  default?: string
  options?: string[]
  value: string
}

export interface PaymentProviderSettings {
  code: PaymentProvider
  enabled: boolean
  configured: boolean
  kind: string
  fields: PaymentFieldSpec[]
}

export interface PaymentGlobalSettings {
  cnyPerUsd: number
  minAmountCny: number
  maxAmountCny: number
  orderTtlMinutes: number
  publicBaseUrl: string
}

export interface PaymentSettings {
  global: PaymentGlobalSettings
  providers: PaymentProviderSettings[]
  baseUrl: string
  maskedValue: string
}

export interface PaymentSettingsUpdate {
  global?: PaymentGlobalSettings
  providers?: Record<string, { enabled: boolean; fields: Record<string, string> }>
}

export interface Paged<T> {
  total: number
  pageNum: number
  pageSize: number
  list: T[]
}

export const paymentApi = {
  methods: () => get<PaymentMethods>('/payment/methods'),
  createOrder: (data: CreatePaymentRequest) => post<PaymentOrder>('/payment/orders', data),
  getOrder: (orderNo: string) =>
    get<PaymentOrder>(`/payment/orders/${encodeURIComponent(orderNo)}`, { skipErrorToast: true }),
  myOrders: () => get<PaymentOrder[]>('/payment/orders/mine'),

  adminGetSettings: () => get<PaymentSettings>('/admin/payment/settings'),
  adminPutSettings: (data: PaymentSettingsUpdate) => put<PaymentSettings>('/admin/payment/settings', data),
  adminListOrders: (params: {
    pageNum?: number
    pageSize?: number
    status?: string
    provider?: string
    keyword?: string
  }) => get<Paged<AdminPaymentOrder>>('/admin/payment/orders', { params }),
  adminMarkPaid: (orderNo: string) =>
    post<{ credited: boolean; order: PaymentOrder }>(
      `/admin/payment/orders/${encodeURIComponent(orderNo)}/mark-paid`,
    ),
}
