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
import './MainLayout.scss'

const { Header, Sider, Content } = Layout

type NavItem = { path: string; title: string; icon: React.ReactNode; admin?: boolean }
type Section = { label: string; admin?: boolean; items: NavItem[] }

const sections: Section[] = [
  {
    label: 'Apps / Connect',
    items: [
      { path: '/dashboard', title: 'Dashboard', icon: <DashboardOutlined /> },
      { path: '/providers', title: 'Providers', icon: <ApiOutlined />, admin: true },
    ],
  },
  {
    label: 'Global',
    items: [
      { path: '/mcp', title: 'MCP', icon: <ClusterOutlined /> },
      { path: '/skills', title: 'Skills', icon: <ToolOutlined /> },
      { path: '/prompts', title: 'Prompts', icon: <FileTextOutlined /> },
      { path: '/sessions', title: 'Sessions', icon: <MessageOutlined /> },
      { path: '/usage', title: 'My Quota', icon: <FundOutlined /> },
      { path: '/recharge', title: 'Top-up', icon: <WalletOutlined /> },
      { path: '/api-keys', title: 'API Keys', icon: <KeyOutlined /> },
      { path: '/settings', title: 'Account', icon: <UserOutlined /> },
    ],
  },
  {
    label: 'Admin',
    admin: true,
    items: [
      { path: '/admin/users', title: 'Users & Quota', icon: <TeamOutlined /> },
      { path: '/admin/pool', title: 'Model Pool', icon: <DollarOutlined /> },
      { path: '/admin/alerts', title: 'Alerts', icon: <BellOutlined /> },
      { path: '/models', title: 'Models', icon: <CloudServerOutlined /> },
      { path: '/subscription-requests', title: 'Subscription', icon: <ShoppingOutlined /> },
      { path: '/delivery/orders', title: 'Delivery', icon: <UnorderedListOutlined /> },
      { path: '/delivery/skus', title: 'Product SKUs', icon: <ShoppingOutlined /> },
      { path: '/settings', title: 'Settings', icon: <SettingOutlined /> },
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
          items: s.items.filter((i) => !i.admin || isAdmin),
        }))
        .filter((s) => s.items.length > 0),
    [isAdmin],
  )

  const flatItems = visibleSections.flatMap((s) => s.items)
  const currentTitle =
    flatItems.find((m) => location.pathname === m.path || location.pathname.startsWith(m.path + '/'))
      ?.title || ''

  const menuItems = visibleSections.flatMap((section) => [
    { type: 'group' as const, label: section.label, children: undefined, key: `g-${section.label}` },
    ...section.items.map((item) => ({
      key: item.path,
      icon: item.icon,
      label: item.title,
    })),
  ])

  const selectedKey =
    flatItems.find((m) => location.pathname === m.path || (m.path !== '/settings' && location.pathname.startsWith(m.path + '/')))
      ?.path || location.pathname

  return (
    <Layout className="main-layout" style={{ minHeight: '100vh' }}>
      <Sider collapsible collapsed={collapsed} trigger={null} width={248} className="main-sider">
        <div className={`logo ${collapsed ? 'collapsed' : ''}`}>
          <div className="mark">AI</div>
          {!collapsed && (
            <div className="brand">
              <strong>AI Panel</strong>
              <span>{isAdmin ? 'Admin Console' : 'Employee Console'}</span>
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
              <span className="muted">Console</span>
              <span className="sep">/</span>
              <span>{currentTitle}</span>
            </div>
          </div>
          <div className="header-right">
            <Tag>
              {isAdmin ? 'Admin' : 'Employee'} · ${balance == null ? '—' : balance.toFixed(2)}
            </Tag>
            <Dropdown
              menu={{
                items: [
                  {
                    key: 'settings',
                    icon: <SettingOutlined />,
                    label: 'Settings',
                    onClick: () => navigate('/settings'),
                  },
                  {
                    key: 'logout',
                    icon: <LogoutOutlined />,
                    label: 'Logout',
                    danger: true,
                    onClick: () => {
                      Modal.confirm({
                        title: 'Confirm',
                        content: 'Are you sure you want to logout?',
                        okText: 'Logout',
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
