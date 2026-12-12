import axios from 'axios'
import type { AxiosInstance, AxiosRequestConfig, InternalAxiosRequestConfig } from 'axios'
import { message } from 'antd'
import { useUserStore } from '@/stores/user'
import { captureApiError } from '@/observability'
import i18n from '@/i18n/config'

export interface ApiResponse<T = unknown> {
  code: number
  message: string
  data: T
}

const request: AxiosInstance = axios.create({
  baseURL: '/api/v1',
  timeout: 30000,
  headers: { 'Content-Type': 'application/json' },
})

request.interceptors.request.use((config: InternalAxiosRequestConfig) => {
  const token = useUserStore.getState().token
  if (token) {
    config.headers.Authorization = `Bearer ${token}`
    if (!config.headers['X-User-ID']) {
      config.headers['X-User-ID'] = String(useUserStore.getState().userInfo?.id || 1)
    }
  }
  return config
})

declare module 'axios' {
  export interface AxiosRequestConfig {
    /** When true, HTTP/business errors do not show a global toast. */
    skipErrorToast?: boolean
  }
}

request.interceptors.response.use(
  (response) => {
    const { code, message: msg } = response.data as ApiResponse
    if (code === 0 || code === 200) {
      return response.data
    }
    const silent = Boolean(response.config?.skipErrorToast)
    if (code === 401) {
      useUserStore.getState().logout()
      window.location.href = `/login?redirect=${encodeURIComponent(window.location.pathname)}`
      if (!silent) message.error('Session expired, please login again')
    } else if (!silent) {
      if (code === 403) message.error('Permission denied')
      else if (code === 429) message.error('Rate limit exceeded, please try again later')
      else message.error(msg || 'Request failed')
    }
    const err = new Error(msg || 'Request failed')
    if (code >= 500 || code === 404) {
      captureApiError(err, {
        url: response.config?.url,
        method: response.config?.method,
        businessCode: code,
      })
    }
    return Promise.reject(err)
  },
  (error) => {
    const silent = Boolean(error.config?.skipErrorToast)
    if (error.response) {
      const { status, data } = error.response
      if (status === 401) {
        useUserStore.getState().logout()
        window.location.href = '/login'
      }
      // Public demo: the backend answers every mutation with HTTP 403 "Demo is read-only…".
      // It is NOT an auth failure (no logout); show a friendly localized toast.
      const demoReadOnly =
        status === 403 && typeof data?.message === 'string' && data.message.startsWith('Demo is read-only')
      if (!silent) {
        message.error(
          demoReadOnly
            ? i18n.t('readOnly.toast', { ns: 'demo', defaultValue: data.message })
            : data?.message || `Request failed: ${status}`,
        )
      }
      if (status >= 500 || status === 404) {
        captureApiError(error, {
          url: error.config?.url,
          method: error.config?.method,
          httpStatus: status,
        })
      }
    } else if (!silent) {
      if (error.request) message.error('Network error, please check your connection')
      else message.error(error.message || 'Request failed')
      captureApiError(error, { url: error.config?.url, network: true })
    }
    return Promise.reject(error)
  },
)

export default request

export const get = <T = unknown>(url: string, config?: AxiosRequestConfig): Promise<ApiResponse<T>> =>
  request.get(url, config) as Promise<ApiResponse<T>>

export const post = <T = unknown>(url: string, data?: unknown, config?: AxiosRequestConfig): Promise<ApiResponse<T>> =>
  request.post(url, data, config) as Promise<ApiResponse<T>>

export const put = <T = unknown>(url: string, data?: unknown, config?: AxiosRequestConfig): Promise<ApiResponse<T>> =>
  request.put(url, data, config) as Promise<ApiResponse<T>>

export const del = <T = unknown>(url: string, config?: AxiosRequestConfig): Promise<ApiResponse<T>> =>
  request.delete(url, config) as Promise<ApiResponse<T>>
