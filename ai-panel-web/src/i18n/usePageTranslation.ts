import { useEffect } from 'react'
import { useTranslation } from 'react-i18next'
import { ensureNamespaces, type I18nNamespace } from './config'

/**
 * Route-level lazy i18n: loads namespace JSON when the page mounts.
 * Example: const { t } = usePageTranslation('orders')
 * Then t('title') reads orders:title (or use useI18n(['orders']) for t('orders.title')).
 */
export function usePageTranslation(ns: I18nNamespace | I18nNamespace[]) {
  const list = Array.isArray(ns) ? ns : [ns]
  useEffect(() => {
    void ensureNamespaces(list)
  }, [list.join(',')])
  return useTranslation(list)
}
