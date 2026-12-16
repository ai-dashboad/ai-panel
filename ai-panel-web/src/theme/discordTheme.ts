import type { ThemeConfig } from 'antd'
import { theme } from 'antd'

export type ThemeMode = 'dark' | 'light'

const shared = {
  colorPrimary: '#5865f2',
  colorInfo: '#5865f2',
  colorSuccess: '#23a559',
  colorWarning: '#f0b232',
  colorError: '#f23f43',
  colorLink: '#00a8fc',
  borderRadius: 8,
  borderRadiusLG: 12,
  borderRadiusSM: 4,
  fontFamily: "'Figtree', 'Sora', 'Segoe UI', system-ui, sans-serif",
  fontFamilyCode: "'JetBrains Mono', ui-monospace, monospace",
  fontSize: 14,
  controlHeight: 36,
  controlHeightLG: 40,
  wireframe: false,
} as const

export function getDiscordTheme(mode: ThemeMode): ThemeConfig {
  const dark = mode === 'dark'
  return {
    algorithm: dark ? theme.darkAlgorithm : theme.defaultAlgorithm,
    token: {
      ...shared,
      colorTextBase: dark ? '#dbdee1' : '#313338',
      colorBgBase: dark ? '#313338' : '#ffffff',
      colorBgContainer: dark ? '#2b2d31' : '#ffffff',
      colorBgElevated: dark ? '#232428' : '#ffffff',
      colorBgLayout: dark ? '#1e1f22' : '#f2f3f5',
      colorBorder: dark ? 'rgba(255,255,255,0.08)' : 'rgba(6,6,7,0.1)',
      colorBorderSecondary: dark ? 'rgba(255,255,255,0.06)' : 'rgba(6,6,7,0.08)',
      boxShadow: dark ? '0 8px 16px rgba(0,0,0,0.24)' : '0 8px 16px rgba(0,0,0,0.08)',
      boxShadowSecondary: dark ? '0 4px 8px rgba(0,0,0,0.2)' : '0 4px 8px rgba(0,0,0,0.06)',
    },
    components: {
      Layout: {
        bodyBg: dark ? '#1e1f22' : '#f2f3f5',
        headerBg: dark ? '#313338' : '#ffffff',
        siderBg: dark ? '#2b2d31' : '#f2f3f5',
        triggerBg: dark ? '#232428' : '#e3e5e8',
      },
      Menu: dark
        ? {
            darkItemBg: 'transparent',
            darkSubMenuItemBg: 'transparent',
            darkItemSelectedBg: 'rgba(79, 84, 92, 0.32)',
            darkItemHoverBg: 'rgba(79, 84, 92, 0.16)',
            darkItemColor: '#b5bac1',
            darkItemSelectedColor: '#fff',
            darkItemHoverColor: '#dbdee1',
            darkGroupTitleColor: '#949ba4',
            itemBorderRadius: 8,
            itemMarginInline: 8,
            itemHeight: 34,
            iconSize: 16,
            fontSize: 15,
          }
        : {
            itemBg: 'transparent',
            subMenuItemBg: 'transparent',
            itemSelectedBg: 'rgba(6, 6, 7, 0.08)',
            itemHoverBg: 'rgba(6, 6, 7, 0.04)',
            itemColor: '#4e5058',
            itemSelectedColor: '#060607',
            itemHoverColor: '#060607',
            groupTitleColor: '#5c5e66',
            itemBorderRadius: 8,
            itemMarginInline: 8,
            itemHeight: 34,
            iconSize: 16,
            fontSize: 15,
          },
      Button: {
        primaryShadow: 'none',
        defaultShadow: 'none',
        borderRadius: 8,
        fontWeight: 500,
      },
      Card: {
        colorBgContainer: dark ? '#2b2d31' : '#ffffff',
        colorBorderSecondary: dark ? 'rgba(255,255,255,0.06)' : 'rgba(6,6,7,0.08)',
        borderRadiusLG: 12,
        paddingLG: 20,
      },
      Table: {
        headerBg: dark ? '#232428' : '#f2f3f5',
        headerColor: dark ? '#b5bac1' : '#5c5e66',
        // Must be opaque: sticky action columns sit over scrolled cells; a translucent
        // hover bg lets balance/rate text bleed through the fixed 「操作」 column.
        rowHoverBg: dark ? '#313338' : '#f2f3f5',
        borderColor: dark ? 'rgba(255,255,255,0.06)' : 'rgba(6,6,7,0.08)',
        colorBgContainer: dark ? '#2b2d31' : '#ffffff',
      },
      Input: {
        colorBgContainer: dark ? '#1e1f22' : '#ffffff',
        activeBorderColor: '#5865f2',
        hoverBorderColor: '#5865f2',
      },
      Select: {
        colorBgContainer: dark ? '#1e1f22' : '#ffffff',
        optionSelectedBg: 'rgba(88, 101, 242, 0.24)',
      },
      Modal: {
        contentBg: dark ? '#313338' : '#ffffff',
        headerBg: dark ? '#313338' : '#ffffff',
        footerBg: dark ? '#313338' : '#ffffff',
      },
      Dropdown: {
        colorBgElevated: dark ? '#111214' : '#ffffff',
      },
      Message: {
        contentBg: dark ? '#111214' : '#ffffff',
      },
      Notification: {
        colorBgElevated: dark ? '#111214' : '#ffffff',
      },
      Tag: {
        defaultBg: dark ? 'rgba(79, 84, 92, 0.32)' : 'rgba(6, 6, 7, 0.08)',
        defaultColor: dark ? '#dbdee1' : '#313338',
      },
      Tabs: {
        itemColor: dark ? '#949ba4' : '#5c5e66',
        itemSelectedColor: dark ? '#f2f3f5' : '#060607',
        itemHoverColor: dark ? '#dbdee1' : '#313338',
        inkBarColor: '#5865f2',
      },
      Statistic: {
        contentFontSize: 28,
      },
    },
  }
}

/** @deprecated use getDiscordTheme */
export const discordTheme = getDiscordTheme('dark')
