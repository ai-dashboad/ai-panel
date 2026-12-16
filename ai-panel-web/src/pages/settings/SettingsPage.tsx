import { useEffect, useState } from 'react'
import { Button, Card, Form, Input, Select, Tabs, message } from 'antd'
import { BgColorsOutlined, LockOutlined, UserOutlined } from '@ant-design/icons'
import { useNavigate, useParams } from 'react-router-dom'
import { useUserStore, type UiTheme } from '@/stores/user'
import { userApi } from '@/api/user'
import ChannelCardHead from '@/components/ChannelCardHead'
import { useI18n } from '@/i18n/useI18n'
import VersionCard from '@/components/VersionCard'
import SecurityPanel from './security/SecurityPanel'
import NotificationsPanel from './NotificationsPanel'
import { LANGUAGE_LABELS, SUPPORTED_LANGUAGES, type AppLanguage } from '@/i18n/languages'
import type { Rule } from 'antd/es/form'
import './SettingsPage.scss'

const TAB_KEYS = ['profile', 'security', 'notifications', 'preferences', 'about']

export default function SettingsPage() {
  const navigate = useNavigate()
  const { tab } = useParams<{ tab?: string }>()
  const activeTab = tab && TAB_KEYS.includes(tab) ? tab : 'profile'
  const userInfo = useUserStore((s) => s.userInfo)
  const fetchUserInfo = useUserStore((s) => s.fetchUserInfo)
  const language = useUserStore((s) => s.language)
  const theme = useUserStore((s) => s.theme)
  const setTheme = useUserStore((s) => s.setTheme)
  const { t, setLanguage } = useI18n(['settings', 'common', 'system', 'support'])
  const [profileForm] = Form.useForm()
  const [pwdForm] = Form.useForm()
  const [preferences, setPreferences] = useState({
    language: language || 'en',
    theme: theme || 'dark',
  })

  useEffect(() => {
    setPreferences((p) => ({
      ...p,
      language: language || 'en',
      theme: theme || 'dark',
    }))
  }, [language, theme])

  useEffect(() => {
    profileForm.setFieldsValue({
      displayName: userInfo?.displayName,
      email: userInfo?.email,
    })
  }, [userInfo, profileForm])

  const passwordRules: Record<string, Rule[]> = {
    oldPassword: [{ required: true, message: t('settings.currentPassword') }],
    newPassword: [
      { required: true, message: t('settings.newPassword') },
      { min: 8, message: t('settings.passwordMin') },
    ],
    confirmPassword: [
      { required: true, message: t('settings.confirmPassword') },
      ({ getFieldValue }) => ({
        validator(_, value) {
          if (!value || getFieldValue('newPassword') === value) {
            return Promise.resolve()
          }
          return Promise.reject(new Error(t('settings.passwordMismatch')))
        },
      }),
    ],
  }

  return (
    <div className="settings-page" data-testid="settings-page">
      <Card title={t('settings.title')}>
        <Tabs
          activeKey={activeTab}
          onChange={(key) => navigate(key === 'profile' ? '/settings' : `/settings/${key}`)}
          items={[
            {
              key: 'profile',
              label: t('settings.profile'),
              children: (
                <Card className="settings-card" size="small">
                  <ChannelCardHead
                    title={t('settings.profileInfo')}
                    icon={<UserOutlined aria-hidden />}
                    accent="#5865f2"
                  />
                  <div className="settings-card__body">
                    <Form
                      form={profileForm}
                      layout="vertical"
                      onFinish={async (values) => {
                        await userApi.updateUserInfo(values)
                        await fetchUserInfo()
                        message.success(t('settings.profileUpdated'))
                      }}
                    >
                      <Form.Item label={t('settings.username')}>
                        <Input disabled value={userInfo?.username} />
                      </Form.Item>
                      <Form.Item name="email" label={t('settings.email')} rules={[{ type: 'email' }]}>
                        <Input />
                      </Form.Item>
                      <Form.Item name="displayName" label={t('settings.nickname')}>
                        <Input placeholder={t('settings.displayName')} />
                      </Form.Item>
                      <Form.Item>
                        <Button type="primary" htmlType="submit">
                          {t('settings.saveChanges')}
                        </Button>
                      </Form.Item>
                    </Form>
                  </div>
                </Card>
              ),
            },
            {
              key: 'security',
              label: t('settings.security'),
              children: (
                <div className="settings-stack">
                  <Card className="settings-card" size="small">
                    <ChannelCardHead
                      title={t('settings.changePassword')}
                      icon={<LockOutlined aria-hidden />}
                      accent="#f23f43"
                    />
                    <div className="settings-card__body">
                      <Form
                        form={pwdForm}
                        layout="vertical"
                        onFinish={async (values) => {
                          const res = await userApi.changePassword({
                            oldPassword: values.oldPassword,
                            newPassword: values.newPassword,
                          })
                          if (res.data?.token) {
                            useUserStore.setState({ token: res.data.token })
                          }
                          message.success(t('settings.passwordChanged'))
                          pwdForm.resetFields()
                          void fetchUserInfo().catch(() => undefined)
                        }}
                      >
                        <Form.Item
                          name="oldPassword"
                          label={t('settings.currentPassword')}
                          rules={passwordRules.oldPassword}
                        >
                          <Input.Password />
                        </Form.Item>
                        <Form.Item
                          name="newPassword"
                          label={t('settings.newPassword')}
                          rules={passwordRules.newPassword}
                        >
                          <Input.Password />
                        </Form.Item>
                        <Form.Item
                          name="confirmPassword"
                          label={t('settings.confirmPassword')}
                          rules={passwordRules.confirmPassword}
                        >
                          <Input.Password />
                        </Form.Item>
                        <Form.Item>
                          <Button type="primary" htmlType="submit">
                            {t('settings.updatePassword')}
                          </Button>
                        </Form.Item>
                      </Form>
                    </div>
                  </Card>
                  <SecurityPanel />
                </div>
              ),
            },
            {
              key: 'notifications',
              label: t('support.me.tab'),
              children: <NotificationsPanel />,
            },
            {
              key: 'preferences',
              label: t('settings.preferences'),
              children: (
                <Card className="settings-card" size="small">
                  <ChannelCardHead
                    title={t('settings.displayPrefs')}
                    icon={<BgColorsOutlined aria-hidden />}
                    accent="#23a559"
                  />
                  <div className="settings-card__body">
                    <Form layout="vertical">
                      <Form.Item label={t('settings.language')}>
                        <Select
                          value={preferences.language as AppLanguage}
                          onChange={async (value: AppLanguage) => {
                            setPreferences({ ...preferences, language: value })
                            await setLanguage(value, { persistRemote: true })
                            message.success(t('settings.languageUpdated'))
                          }}
                        >
                          {SUPPORTED_LANGUAGES.map((code) => (
                            <Select.Option key={code} value={code}>
                              {LANGUAGE_LABELS[code]}
                            </Select.Option>
                          ))}
                        </Select>
                      </Form.Item>
                      <Form.Item label={t('settings.theme')}>
                        <Select
                          value={preferences.theme}
                          onChange={(value: UiTheme) => {
                            setPreferences({ ...preferences, theme: value })
                            setTheme(value)
                            message.success(t('settings.themeUpdated'))
                          }}
                        >
                          <Select.Option value="light">{t('settings.themeLight')}</Select.Option>
                          <Select.Option value="dark">{t('settings.themeDark')}</Select.Option>
                          <Select.Option value="system">{t('settings.themeSystem')}</Select.Option>
                        </Select>
                      </Form.Item>
                    </Form>
                  </div>
                </Card>
              ),
            },
            {
              key: 'about',
              label: t('system.about.title'),
              children: <VersionCard />,
            },
          ]}
        />
      </Card>
    </div>
  )
}
