import { Navigate, Outlet, createBrowserRouter, useLocation } from 'react-router-dom'
import { useUserStore } from '@/stores/user'
import MainLayout from '@/layouts/MainLayout'
import PublicLayout from '@/layouts/PublicLayout'
import LoginPage from '@/pages/auth/LoginPage'
import RegisterPage from '@/pages/auth/RegisterPage'
import ForgotPasswordPage from '@/pages/auth/ForgotPasswordPage'
import ResetPasswordPage from '@/pages/auth/ResetPasswordPage'
import OAuthCallbackPage from '@/pages/auth/OAuthCallbackPage'
import QrApprovePage from '@/pages/auth/QrApprovePage'
import SetupPage from '@/pages/setup/SetupPage'
import DashboardPage from '@/pages/dashboard/DashboardPage'
import ProvidersPage from '@/pages/providers/ProvidersPage'
import McpPage from '@/pages/mcp/McpPage'
import SkillsPage from '@/pages/skills/SkillsPage'
import PromptsPage from '@/pages/prompts/PromptsPage'
import SessionsPage from '@/pages/sessions/SessionsPage'
import ApiKeysPage from '@/pages/api-keys/ApiKeysPage'
import ConnectPage from '@/pages/connect/ConnectPage'
import ModelsPage from '@/pages/models/ModelsPage'
import UsagePage from '@/pages/usage/UsagePage'
import AdminUsersPage from '@/pages/admin/UsersPage'
import AdminPoolPage from '@/pages/admin/PoolPage'
import AdminAlertsPage from '@/pages/admin/AlertsPage'
import AdminPaymentSettingsPage from '@/pages/admin/PaymentSettingsPage'
import AdminSupportSettingsPage from '@/pages/admin/SupportSettingsPage'
import AdminSystemSettingsPage from '@/pages/admin/SystemSettingsPage'
import AdminDictPage from '@/pages/admin/DictPage'
import SupportContextPage from '@/pages/support/SupportContextPage'
import RechargePage from '@/pages/recharge/RechargePage'
import SubscriptionPage from '@/pages/subscription/SubscriptionPage'
import SettingsPage from '@/pages/settings/SettingsPage'
import PlatformsPage from '@/pages/delivery/PlatformsPage'
import SkusPage from '@/pages/delivery/SkusPage'
import OrdersPage from '@/pages/delivery/OrdersPage'
import NotFoundPage from '@/pages/error/NotFoundPage'
import PricingPage from '@/pages/public/PricingPage'
import DocsPage from '@/pages/public/DocsPage'

function RequireAuth({ admin, skipSetup }: { admin?: boolean; skipSetup?: boolean }) {
  const location = useLocation()
  const token = useUserStore((s) => s.token)
  const role = useUserStore((s) => s.userInfo?.role)
  const setupComplete = localStorage.getItem('setupComplete')

  if (!token) {
    // Keep the query string (e.g. /qr-login?code=…) so the user lands back on the same request.
    return <Navigate to="/login" replace state={{ from: `${location.pathname}${location.search}` }} />
  }
  if (!skipSetup && !setupComplete && location.pathname !== '/setup') {
    return <Navigate to="/setup" replace />
  }
  if (admin && role !== 'admin') {
    return <Navigate to="/usage" replace />
  }
  return <Outlet />
}

function GuestOnly() {
  const token = useUserStore((s) => s.token)
  if (token) {
    const setupComplete = localStorage.getItem('setupComplete')
    return <Navigate to={setupComplete ? '/dashboard' : '/setup'} replace />
  }
  return <Outlet />
}

function RootRedirect() {
  const token = useUserStore((s) => s.token)
  if (!token) {
    return <Navigate to="/pricing" replace />
  }
  const setupComplete = localStorage.getItem('setupComplete')
  return <Navigate to={setupComplete ? '/dashboard' : '/setup'} replace />
}

export const router = createBrowserRouter([
  {
    element: <PublicLayout />,
    children: [
      { path: '/pricing', element: <PricingPage /> },
      { path: '/docs', element: <DocsPage /> },
    ],
  },
  {
    element: <GuestOnly />,
    children: [
      { path: '/login', element: <LoginPage /> },
      { path: '/register', element: <RegisterPage /> },
    ],
  },
  // Reachable with or without a session: reset links come from e-mail, the OAuth callback sets the session.
  { path: '/forgot-password', element: <ForgotPasswordPage /> },
  { path: '/reset-password', element: <ResetPasswordPage /> },
  { path: '/login/callback', element: <OAuthCallbackPage /> },
  // Embedded by Chatwoot as a Dashboard App (iframe, no session): gated by the admin-generated key.
  { path: '/support/context', element: <SupportContextPage /> },
  {
    path: '/qr-login',
    element: <RequireAuth skipSetup />,
    children: [{ index: true, element: <QrApprovePage /> }],
  },
  {
    path: '/setup',
    element: <RequireAuth />,
    children: [{ index: true, element: <SetupPage /> }],
  },
  { path: '/', element: <RootRedirect /> },
  {
    element: <RequireAuth />,
    children: [
      {
        element: <MainLayout />,
        children: [
          { path: '/dashboard', element: <DashboardPage /> },
          { path: '/skills', element: <SkillsPage /> },
          { path: '/prompts', element: <PromptsPage /> },
          { path: '/usage', element: <UsagePage /> },
          { path: '/recharge', element: <RechargePage /> },
          { path: '/api-keys', element: <ApiKeysPage /> },
          { path: '/connect', element: <ConnectPage /> },
          { path: '/settings', element: <SettingsPage /> },
          { path: '/settings/:tab', element: <SettingsPage /> },
          {
            element: <RequireAuth admin />,
            children: [
              { path: '/providers', element: <ProvidersPage /> },
              { path: '/models', element: <ModelsPage /> },
              { path: '/mcp', element: <McpPage /> },
              { path: '/sessions', element: <SessionsPage /> },
              { path: '/admin/users', element: <AdminUsersPage /> },
              { path: '/admin/pool', element: <AdminPoolPage /> },
              { path: '/admin/alerts', element: <AdminAlertsPage /> },
              { path: '/admin/payments', element: <AdminPaymentSettingsPage /> },
              { path: '/admin/support', element: <AdminSupportSettingsPage /> },
              { path: '/admin/system', element: <AdminSystemSettingsPage /> },
              { path: '/admin/dict', element: <AdminDictPage /> },
              { path: '/subscription-requests', element: <SubscriptionPage /> },
              { path: '/delivery/platforms', element: <PlatformsPage /> },
              { path: '/delivery/skus', element: <SkusPage /> },
              { path: '/delivery/orders', element: <OrdersPage /> },
            ],
          },
        ],
      },
    ],
  },
  { path: '*', element: <NotFoundPage /> },
])
