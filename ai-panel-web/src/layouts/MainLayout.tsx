import { useEffect, useMemo, useState } from 'react'
import { Layout, Menu, Avatar, Dropdown, Tag, Modal, Tooltip, Alert, Button } from 'antd'
import {
  ApiOutlined,
  BellOutlined,
  BulbOutlined,
  CheckOutlined,
  CloudServerOutlined,
  ClusterOutlined,
  CreditCardOutlined,
  BookOutlined,
  CustomerServiceOutlined,
  DashboardOutlined,
  DollarOutlined,
  FileTextOutlined,
  FundOutlined,
  GlobalOutlined,
  KeyOutlined,
  LogoutOutlined,
  MenuFoldOutlined,
  MenuUnfoldOutlined,
  MessageOutlined,
  SafetyCertificateOutlined,
  SettingOutlined,
  ShoppingOutlined,
  TeamOutlined,
  ThunderboltOutlined,
  ToolOutlined,
  UnorderedListOutlined,
  UserOutlined,
  WalletOutlined,
} from '@ant-design/icons'
import { Outlet, useLocation, useNavigate } from 'react-router-dom'
import { useUserStore, type UiTheme } from '@/stores/user'
import { adminApi } from '@/api/admin'
import { billingApi } from '@/api/billing'
import { systemSettingsApi } from '@/api/systemSettings'
import { useI18n } from '@/i18n/useI18n'
import { LANGUAGE_LABELS, SUPPORTED_LANGUAGES, type AppLanguage } from '@/i18n/languages'
import { useResolvedTheme } from '@/theme/useResolvedTheme'
import SupportWidget from '@/components/SupportWidget'
import BrandMark from '@/components/BrandMark'
import DemoBanner from '@/components/DemoBanner'
import UpdateNotice from '@/components/UpdateNotice'
import { displayVersion, useSystemVersion } from '@/stores/systemVersion'
import './MainLayout.scss'

const { Content } = Layout

function normalizeLangMatch(current: string | undefined, code: AppLanguage) {
  const a = (current || '').toLowerCase().replace('_', '-')
  const b = code.toLowerCase()
  if (a === b) return true
  if (b.startsWith('zh') && a.startsWith('zh')) return true
  if (b.startsWith('ja') && a.startsWith('ja')) return true
  if (b === 'en' && a.startsWith('en')) return true
  return false
}

type NavItem = { path: string; titleKey: string; icon: React.ReactNode; admin?: boolean }
type Section = { labelKey: string; admin?: boolean; items: NavItem[] }

const sections: Section[] = [
  {
    labelKey: 'nav.apps',
    items: [
      { path: '/dashboard', titleKey: 'nav.dashboard', icon: <DashboardOutlined /> },
      { path: '/connect', titleKey: 'nav.connect', icon: <ThunderboltOutlined /> },
      { path: '/providers', titleKey: 'nav.providers', icon: <ApiOutlined />, admin: true },
    ],
  },
  {
    labelKey: 'nav.global',
    items: [
      { path: '/skills', titleKey: 'nav.skills', icon: <ToolOutlined /> },
      { path: '/prompts', titleKey: 'nav.prompts', icon: <FileTextOutlined /> },
      { path: '/usage', titleKey: 'nav.usage', icon: <FundOutlined /> },
      { path: '/recharge', titleKey: 'nav.recharge', icon: <WalletOutlined /> },
      { path: '/api-keys', titleKey: 'nav.apiKeys', icon: <KeyOutlined /> },
      { path: '/settings', titleKey: 'nav.account', icon: <UserOutlined /> },
      { path: '/settings/security', titleKey: 'nav.security', icon: <SafetyCertificateOutlined /> },
    ],
  },
  {
    labelKey: 'nav.admin',
    admin: true,
    items: [
      { path: '/admin/users', titleKey: 'nav.users', icon: <TeamOutlined /> },
      { path: '/admin/pool', titleKey: 'nav.pool', icon: <DollarOutlined /> },
      { path: '/mcp', titleKey: 'nav.mcp', icon: <ClusterOutlined />, admin: true },
      { path: '/sessions', titleKey: 'nav.sessions', icon: <MessageOutlined />, admin: true },
      { path: '/admin/alerts', titleKey: 'nav.alerts', icon: <BellOutlined /> },
      { path: '/admin/payments', titleKey: 'nav.payments', icon: <CreditCardOutlined /> },
      { path: '/admin/support', titleKey: 'nav.support', icon: <CustomerServiceOutlined /> },
      { path: '/admin/system', titleKey: 'nav.systemSettings', icon: <SettingOutlined /> },
      { path: '/admin/dict', titleKey: 'nav.dict', icon: <BookOutlined /> },
      { path: '/models', titleKey: 'nav.models', icon: <CloudServerOutlined /> },
      { path: '/subscription-requests', titleKey: 'nav.subscription', icon: <ShoppingOutlined /> },
      { path: '/delivery/platforms', titleKey: 'nav.platforms', icon: <GlobalOutlined /> },
      { path: '/delivery/orders', titleKey: 'nav.delivery', icon: <UnorderedListOutlined /> },
      { path: '/delivery/skus', titleKey: 'nav.skus', icon: <ShoppingOutlined /> },
    ],
  },
]

export default function MainLayout() {
  const navigate = useNavigate()
  const location = useLocation()
  const userInfo = useUserStore((s) => s.userInfo)
  const isAdmin = useUserStore((s) => s.userInfo?.role === 'admin')
  const logout = useUserStore((s) => s.logout)
  const fetchUserInfo = useUserStore((s) => s.fetchUserInfo)
  const theme = useUserStore((s) => s.theme)
  const resolvedMode = useResolvedTheme()
  const setTheme = useUserStore((s) => s.setTheme)
  const language = useUserStore((s) => s.language)
  const { t, setLanguage } = useI18n(['layout', 'nav', 'common', 'settings', 'system'])
  const [collapsed, setCollapsed] = useState(false)
  const [balance, setBalance] = useState<number | null>(null)
  const [poolRemaining, setPoolRemaining] = useState<number | null>(null)
  const [publicUrlMissing, setPublicUrlMissing] = useState(false)
  const versionInfo = useSystemVersion((s) => s.info)
  const refreshVersion = useSystemVersion((s) => s.refresh)

  useEffect(() => {
    void refreshVersion()
  }, [refreshVersion])

  useEffect(() => {
    fetchUserInfo().catch(() => undefined)
    billingApi
      .balance()
      .then((res) => setBalance(res.data.availableBalance ?? res.data.balance))
      .catch(() => setBalance(userInfo?.balance ?? 0))
  }, [fetchUserInfo, userInfo?.balance])

  useEffect(() => {
    if (!isAdmin) {
      setPoolRemaining(null)
      setPublicUrlMissing(false)
      return
    }
    // Admins operate the relay pool — personal wallet is usually $0 and looks broken in the chrome.
    adminApi
      .pool()
      .then((res) => setPoolRemaining(res.data.remaining ?? null))
      .catch(() => setPoolRemaining(null))
    systemSettingsApi
      .get()
      .then((res) => {
        if (res.data.masked) {
          setPublicUrlMissing(false)
          return
        }
        setPublicUrlMissing(!res.data.effective?.publicBaseUrl)
      })
      .catch(() => setPublicUrlMissing(false))
  }, [isAdmin])

  const visibleSections = useMemo(
    () =>
      sections
        .filter((s) => !s.admin || isAdmin)
        .map((s) => ({
          ...s,
          label: t(s.labelKey),
          items: s.items
            .filter((i) => !i.admin || isAdmin)
            .map((i) => ({ ...i, title: t(i.titleKey) })),
        }))
        .filter((s) => s.items.length > 0),
    [isAdmin, t],
  )

  const flatItems = visibleSections.flatMap((s) => s.items)
  // Prefer the longest path match so /settings/security wins over /settings.
  const currentNav = [...flatItems]
    .filter(
      (m) =>
        location.pathname === m.path ||
        (m.path !== '/' && location.pathname.startsWith(m.path + '/')),
    )
    .sort((a, b) => b.path.length - a.path.length)[0]
  const currentTitle = currentNav?.title || ''
  const roleMoney = (() => {
    if (isAdmin) {
      if (poolRemaining == null) return t('layout.admin')
      return `${t('layout.admin')} · ${t('layout.poolRemain')} $${poolRemaining.toFixed(2)}`
    }
    return `${t('layout.employee')} · $${balance == null ? '—' : balance.toFixed(2)}`
  })()

  const menuItems = visibleSections.flatMap((section) => [
    { type: 'group' as const, label: section.label, children: undefined, key: `g-${section.labelKey}` },
    ...section.items.map((item) => ({
      key: item.path,
      icon: item.icon,
      label: item.title,
    })),
  ])

  const selectedKey =
    currentNav?.path ||
    (location.pathname.startsWith('/settings') ? '/settings' : location.pathname)

  const initials = (userInfo?.username || 'U').charAt(0).toUpperCase()

  return (
    <>
    <DemoBanner />
    <div className={`dc-shell ${collapsed ? 'is-collapsed' : ''}`}>
      <aside className="dc-rail" aria-label="AI Gateway">
        <Tooltip title="AI Gateway" placement="right">
          <button type="button" className="dc-rail__guild is-home" onClick={() => navigate('/dashboard')}>
            <BrandMark size={48} className="dc-rail__logo" />
          </button>
        </Tooltip>
        <div className="dc-rail__sep" />
        <Tooltip title={t('nav.apiKeys')} placement="right">
          <button type="button" className="dc-rail__guild" onClick={() => navigate('/api-keys')}>
            <KeyOutlined />
          </button>
        </Tooltip>
        <Tooltip title={t('nav.usage')} placement="right">
          <button type="button" className="dc-rail__guild" onClick={() => navigate('/usage')}>
            <FundOutlined />
          </button>
        </Tooltip>
        {isAdmin && (
          <Tooltip title={t('nav.providers')} placement="right">
            <button type="button" className="dc-rail__guild" onClick={() => navigate('/providers')}>
              <ApiOutlined />
            </button>
          </Tooltip>
        )}
      </aside>

      <aside className="dc-channels">
        <div className="dc-channels__header">
          <div className="dc-channels__title">
            <strong>AI Gateway</strong>
            <span>{isAdmin ? t('layout.adminConsole') : t('layout.employeeConsole')}</span>
          </div>
          <button
            type="button"
            className="dc-icon-btn"
            aria-label={collapsed ? 'Expand' : 'Collapse'}
            onClick={() => setCollapsed((v) => !v)}
          >
            {collapsed ? <MenuUnfoldOutlined /> : <MenuFoldOutlined />}
          </button>
        </div>
        <Menu
          className="dc-menu"
          theme={resolvedMode}
          mode="inline"
          inlineCollapsed={collapsed}
          selectedKeys={[selectedKey]}
          items={menuItems}
          onClick={({ key }) => {
            if (String(key).startsWith('g-')) return
            navigate(String(key))
          }}
        />
        <div className="dc-userbar">
          <Tooltip
            placement="right"
            title={
              versionInfo
                ? t('system.sidebar.tooltip', {
                    version: displayVersion(versionInfo.version),
                    commit:
                      versionInfo.commit && versionInfo.commit !== 'none'
                        ? versionInfo.commit.slice(0, 7)
                        : '-',
                  })
                : undefined
            }
          >
            <Avatar size={32} className="dc-userbar__avatar">
              {initials}
            </Avatar>
          </Tooltip>
          {!collapsed && (
            <div className="dc-userbar__meta">
              <strong>{userInfo?.username || '—'}</strong>
              <span>{roleMoney}</span>
            </div>
          )}
          <Dropdown
            trigger={['click']}
            placement="topRight"
            menu={{
              items: [
                {
                  type: 'group',
                  label: t('layout.theme'),
                  children: (
                    [
                      { key: 'dark', label: t('layout.themeDark') },
                      { key: 'light', label: t('layout.themeLight') },
                      { key: 'system', label: t('layout.themeSystem') },
                    ] as const
                  ).map((opt) => ({
                    key: `theme-${opt.key}`,
                    label: opt.label,
                    icon: theme === opt.key ? <CheckOutlined /> : <span style={{ width: 14 }} />,
                    onClick: () => setTheme(opt.key as UiTheme),
                  })),
                },
                {
                  type: 'group',
                  label: t('layout.language'),
                  children: SUPPORTED_LANGUAGES.map((code) => ({
                    key: `lang-${code}`,
                    label: LANGUAGE_LABELS[code],
                    icon:
                      normalizeLangMatch(language, code) ? (
                        <CheckOutlined />
                      ) : (
                        <span style={{ width: 14 }} />
                      ),
                    onClick: () => void setLanguage(code as AppLanguage),
                  })),
                },
                { type: 'divider' as const },
                {
                  key: 'settings',
                  icon: <SettingOutlined />,
                  label: t('layout.settings'),
                  onClick: () => navigate('/settings'),
                },
                {
                  key: 'logout',
                  icon: <LogoutOutlined />,
                  label: t('layout.logout'),
                  danger: true,
                  onClick: () => {
                    Modal.confirm({
                      title: t('layout.confirm'),
                      content: t('layout.logoutConfirm'),
                      okText: t('layout.logout'),
                      onOk: () => {
                        logout()
                        navigate('/login')
                      },
                    })
                  },
                },
              ],
            }}
          >
            <button type="button" className="dc-icon-btn" aria-label={t('layout.userMenu')}>
              <SettingOutlined />
            </button>
          </Dropdown>
        </div>
      </aside>

      <div className="dc-main">
        <header className="dc-channel-header">
          <div className="dc-channel-header__left">
            <span className="dc-hash" aria-hidden>
              #
            </span>
            <h1>{currentTitle || t('layout.console')}</h1>
            <Tag className="dc-pill">{roleMoney}</Tag>
          </div>
          <div className="dc-channel-header__right">
            <UpdateNotice />
            <Dropdown
              trigger={['click']}
              menu={{
                items: (
                  [
                    { key: 'dark', label: t('layout.themeDark') },
                    { key: 'light', label: t('layout.themeLight') },
                    { key: 'system', label: t('layout.themeSystem') },
                  ] as const
                ).map((opt) => ({
                  key: opt.key,
                  label: opt.label,
                  icon: theme === opt.key ? <CheckOutlined /> : <span style={{ width: 14 }} />,
                  onClick: () => setTheme(opt.key as UiTheme),
                })),
              }}
            >
              <Tooltip title={t('layout.theme')}>
                <button type="button" className="dc-icon-btn" aria-label={t('layout.theme')}>
                  <BulbOutlined />
                </button>
              </Tooltip>
            </Dropdown>
            <Dropdown
              trigger={['click']}
              menu={{
                items: SUPPORTED_LANGUAGES.map((code) => ({
                  key: code,
                  label: LANGUAGE_LABELS[code],
                  icon: normalizeLangMatch(language, code) ? (
                    <CheckOutlined />
                  ) : (
                    <span style={{ width: 14 }} />
                  ),
                  onClick: () => void setLanguage(code as AppLanguage),
                })),
              }}
            >
              <Tooltip title={t('layout.language')}>
                <button type="button" className="dc-icon-btn" aria-label={t('layout.language')}>
                  <GlobalOutlined />
                </button>
              </Tooltip>
            </Dropdown>
          </div>
        </header>
        <Content className="dc-content">
          {userInfo?.mustChangePassword && (
            <Alert
              type="warning"
              showIcon
              banner
              data-testid="must-change-banner"
              style={{ marginBottom: 16 }}
              title={t('layout.mustChangeTitle')}
              description={t('layout.mustChangeDesc')}
              action={
                <Button size="small" type="primary" onClick={() => navigate('/settings/security')}>
                  {t('layout.mustChangeAction')}
                </Button>
              }
            />
          )}
          {isAdmin && publicUrlMissing && location.pathname !== '/admin/system' && (
            <Alert
              type="warning"
              showIcon
              banner
              data-testid="public-url-missing-banner"
              style={{ marginBottom: 16 }}
              message={t('system.settings.publicUrlMissing')}
              action={
                <Button size="small" type="primary" onClick={() => navigate('/admin/system')}>
                  {t('nav.systemSettings')}
                </Button>
              }
            />
          )}
          <Outlet />
          <SupportWidget />
        </Content>
      </div>
    </div>
    </>
  )
}
