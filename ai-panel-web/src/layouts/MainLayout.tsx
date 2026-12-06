import { useEffect, useMemo, useState } from 'react'
import { Layout, Menu, Avatar, Dropdown, Tag, theme, Modal } from 'antd'
import {
  DashboardOutlined,
  ApiOutlined,
  KeyOutlined,
  SettingOutlined,
  LogoutOutlined,
  MenuFoldOutlined,
  MenuUnfoldOutlined,
  ClusterOutlined,
  ToolOutlined,
  FileTextOutlined,
  MessageOutlined,
  FundOutlined,
  WalletOutlined,
  UserOutlined,
  TeamOutlined,
  DollarOutlined,
  BellOutlined,
  CloudServerOutlined,
  ShoppingOutlined,
  UnorderedListOutlined,
} from '@ant-design/icons'
import { Outlet, useLocation, useNavigate } from 'react-router-dom'
import { useUserStore } from '@/stores/user'
import { billingApi } from '@/api/billing'
import { useI18n } from '@/i18n/useI18n'
import type { MsgKey } from '@/i18n/messages'
import './MainLayout.scss'

const { Header, Sider, Content } = Layout

type NavItem = { path: string; titleKey: MsgKey; icon: React.ReactNode; admin?: boolean }
type Section = { labelKey: MsgKey; admin?: boolean; items: NavItem[] }

const sections: Section[] = [
  {
    labelKey: 'nav.apps',
    items: [
      { path: '/dashboard', titleKey: 'nav.dashboard', icon: <DashboardOutlined /> },
      { path: '/providers', titleKey: 'nav.providers', icon: <ApiOutlined />, admin: true },
    ],
  },
  {
    labelKey: 'nav.global',
    items: [
      { path: '/mcp', titleKey: 'nav.mcp', icon: <ClusterOutlined /> },
      { path: '/skills', titleKey: 'nav.skills', icon: <ToolOutlined /> },
      { path: '/prompts', titleKey: 'nav.prompts', icon: <FileTextOutlined /> },
      { path: '/sessions', titleKey: 'nav.sessions', icon: <MessageOutlined /> },
      { path: '/usage', titleKey: 'nav.usage', icon: <FundOutlined /> },
      { path: '/recharge', titleKey: 'nav.recharge', icon: <WalletOutlined /> },
      { path: '/api-keys', titleKey: 'nav.apiKeys', icon: <KeyOutlined /> },
      { path: '/settings', titleKey: 'nav.account', icon: <UserOutlined /> },
    ],
  },
  {
    labelKey: 'nav.admin',
    admin: true,
    items: [
      { path: '/admin/users', titleKey: 'nav.users', icon: <TeamOutlined /> },
      { path: '/admin/pool', titleKey: 'nav.pool', icon: <DollarOutlined /> },
      { path: '/admin/alerts', titleKey: 'nav.alerts', icon: <BellOutlined /> },
      { path: '/models', titleKey: 'nav.models', icon: <CloudServerOutlined /> },
      { path: '/subscription-requests', titleKey: 'nav.subscription', icon: <ShoppingOutlined /> },
      { path: '/delivery/orders', titleKey: 'nav.delivery', icon: <UnorderedListOutlined /> },
      { path: '/delivery/skus', titleKey: 'nav.skus', icon: <ShoppingOutlined /> },
      { path: '/settings', titleKey: 'nav.settings', icon: <SettingOutlined /> },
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
  const { t } = useI18n()
  const [collapsed, setCollapsed] = useState(false)
  const [balance, setBalance] = useState<number | null>(null)
  const { token: themeToken } = theme.useToken()

  useEffect(() => {
    fetchUserInfo().catch(() => undefined)
    billingApi
      .balance()
      .then((res) => setBalance(res.data.balance))
      .catch(() => setBalance(userInfo?.balance ?? 0))
  }, [fetchUserInfo, userInfo?.balance])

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
  const currentTitle =
    flatItems.find((m) => location.pathname === m.path || location.pathname.startsWith(m.path + '/'))
      ?.title || ''

  const menuItems = visibleSections.flatMap((section) => [
    { type: 'group' as const, label: section.label, children: undefined, key: `g-${section.labelKey}` },
    ...section.items.map((item) => ({
      key: item.path,
      icon: item.icon,
      label: item.title,
    })),
  ])

  const selectedKey =
    flatItems.find(
      (m) =>
        location.pathname === m.path ||
        (m.path !== '/settings' && location.pathname.startsWith(m.path + '/')),
    )?.path || location.pathname

  return (
    <Layout className="main-layout" style={{ minHeight: '100vh' }}>
      <Sider collapsible collapsed={collapsed} trigger={null} width={248} className="main-sider">
        <div className={`logo ${collapsed ? 'collapsed' : ''}`}>
          <div className="mark">AI</div>
          {!collapsed && (
            <div className="brand">
              <strong>AI Panel</strong>
              <span>{isAdmin ? t('layout.adminConsole') : t('layout.employeeConsole')}</span>
            </div>
          )}
        </div>
        <Menu
          theme="dark"
          mode="inline"
          selectedKeys={[selectedKey]}
          items={menuItems}
          onClick={({ key }) => {
            if (String(key).startsWith('g-')) return
            navigate(String(key))
          }}
        />
      </Sider>
      <Layout>
        <Header className="main-header" style={{ background: themeToken.colorBgContainer }}>
          <div className="header-left">
            <button type="button" className="collapse-btn" onClick={() => setCollapsed((v) => !v)}>
              {collapsed ? <MenuUnfoldOutlined /> : <MenuFoldOutlined />}
            </button>
            <div className="crumb">
              <span className="muted">{t('layout.console')}</span>
              <span className="sep">/</span>
              <span>{currentTitle}</span>
            </div>
          </div>
          <div className="header-right">
            <Tag>
              {isAdmin ? t('layout.admin') : t('layout.employee')} · $
              {balance == null ? '—' : balance.toFixed(2)}
            </Tag>
            <Dropdown
              menu={{
                items: [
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
              <div className="user-info">
                <Avatar size={32}>{(userInfo?.username || 'U').charAt(0).toUpperCase()}</Avatar>
                <span className="username">{userInfo?.username}</span>
              </div>
            </Dropdown>
          </div>
        </Header>
        <Content className="main-content">
          <Outlet />
        </Content>
      </Layout>
    </Layout>
  )
}
