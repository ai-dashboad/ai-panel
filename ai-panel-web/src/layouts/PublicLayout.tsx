import { Link, NavLink, Outlet } from 'react-router-dom'
import { Button } from 'antd'
import BrandMark from '@/components/BrandMark'
import { useUserStore } from '@/stores/user'
import './PublicLayout.scss'

const nav = [
  { to: '/pricing', label: '模型价格' },
  { to: '/docs', label: '接入文档' },
]

export default function PublicLayout() {
  const token = useUserStore((s) => s.token)

  return (
    <div className="public-shell">
      <header className="public-header">
        <div className="public-header__inner">
          <Link to="/pricing" className="public-brand">
            <BrandMark size={34} className="public-brand__mark" />
            <span className="public-brand__name">AI Gateway</span>
          </Link>
          <nav className="public-nav">
            {nav.map((item) => (
              <NavLink
                key={item.to}
                to={item.to}
                className={({ isActive }) => (isActive ? 'is-active' : undefined)}
              >
                {item.label}
              </NavLink>
            ))}
            <Link to={token ? '/recharge' : '/login'}>Top-up</Link>
          </nav>
          <div className="public-actions">
            {token ? (
              <Link to="/dashboard">
                <Button type="primary">控制台</Button>
              </Link>
            ) : (
              <>
                <Link to="/login">登录</Link>
                <Link to="/register">
                  <Button type="primary">注册</Button>
                </Link>
              </>
            )}
          </div>
        </div>
      </header>
      <main className="public-main">
        <Outlet />
      </main>
      <footer className="public-footer">
        <div className="public-footer__inner">
          <span>AI Gateway · self-hosted OpenAI / Anthropic gateway · BYOK upstream</span>
          <div className="public-footer__links">
            <Link to="/pricing">模型价格</Link>
            <Link to="/docs">接入文档</Link>
            <Link to="/login">登录</Link>
          </div>
        </div>
      </footer>
    </div>
  )
}
