import { App as AntApp, ConfigProvider } from 'antd'
import { RouterProvider } from 'react-router-dom'
import enUS from 'antd/locale/en_US'
import zhCN from 'antd/locale/zh_CN'
import { router } from './router'
import { useUserStore } from './stores/user'
import { normalizeLang } from './i18n/messages'
import { discordTheme } from './theme/discordTheme'
import './theme/tokens.css'

export default function App() {
  const language = useUserStore((s) => s.language)
  const lang = normalizeLang(language)

  return (
    <ConfigProvider locale={lang === 'zh-cn' ? zhCN : enUS} theme={discordTheme}>
      <AntApp>
        <RouterProvider router={router} />
      </AntApp>
    </ConfigProvider>
  )
}
