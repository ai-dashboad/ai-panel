import { useEffect, useState } from 'react'
import { Button, Card, Form, Input, Select, Tabs, message } from 'antd'
import { useUserStore } from '@/stores/user'
import { userApi } from '@/api/user'
import type { Rule } from 'antd/es/form'

export default function SettingsPage() {
  const userInfo = useUserStore((s) => s.userInfo)
  const fetchUserInfo = useUserStore((s) => s.fetchUserInfo)
  const language = useUserStore((s) => s.language)
  const setLanguage = useUserStore((s) => s.setLanguage)
  const [profileForm] = Form.useForm()
  const [pwdForm] = Form.useForm()
  const [preferences, setPreferences] = useState({
    language: language || 'en',
    theme: 'light',
  })

  useEffect(() => {
    setPreferences((p) => ({ ...p, language: language || 'en' }))
  }, [language])

  useEffect(() => {
    profileForm.setFieldsValue({
      displayName: userInfo?.displayName,
      email: userInfo?.email,
    })
  }, [userInfo, profileForm])

  const passwordRules: Record<string, Rule[]> = {
    oldPassword: [{ required: true, message: 'Please enter current password' }],
    newPassword: [
      { required: true, message: 'Please enter new password' },
      { min: 8, message: 'Password must be at least 8 characters' },
    ],
    confirmPassword: [
      { required: true, message: 'Please confirm password' },
      ({ getFieldValue }) => ({
        validator(_, value) {
          if (!value || getFieldValue('newPassword') === value) {
            return Promise.resolve()
          }
          return Promise.reject(new Error('Passwords do not match'))
        },
      }),
    ],
  }

  return (
    <Card title={language?.startsWith('zh') ? '设置' : 'Settings'}>
      <Tabs
        items={[
          {
            key: 'profile',
            label: language?.startsWith('zh') ? '资料' : 'Profile',
            children: (
              <div style={{ maxWidth: 500 }}>
                <h3 style={{ fontSize: 16, fontWeight: 600, marginBottom: 20 }}>
                  Profile Information
                </h3>
                <Form
                  form={profileForm}
                  layout="vertical"
                  onFinish={async (values) => {
                    await userApi.updateUserInfo(values)
                    await fetchUserInfo()
                    message.success('Profile updated')
                  }}
                >
                  <Form.Item label="Username">
                    <Input disabled value={userInfo?.username} />
                  </Form.Item>
                  <Form.Item name="email" label="Email" rules={[{ type: 'email' }]}>
                    <Input />
                  </Form.Item>
                  <Form.Item name="displayName" label="Nickname">
                    <Input placeholder="Display name" />
                  </Form.Item>
                  <Form.Item>
                    <Button type="primary" htmlType="submit">
                      Save Changes
                    </Button>
                  </Form.Item>
                </Form>
              </div>
            ),
          },
          {
            key: 'security',
            label: language?.startsWith('zh') ? '安全' : 'Security',
            children: (
              <div style={{ maxWidth: 500 }}>
                <h3 style={{ fontSize: 16, fontWeight: 600, marginBottom: 20 }}>
                  Change Password
                </h3>
                <Form
                  form={pwdForm}
                  layout="vertical"
                  onFinish={async (values) => {
                    await userApi.changePassword({
                      oldPassword: values.oldPassword,
                      newPassword: values.newPassword,
                    })
                    message.success('Password changed')
                    pwdForm.resetFields()
                  }}
                >
                  <Form.Item
                    name="oldPassword"
                    label="Current Password"
                    rules={passwordRules.oldPassword}
                  >
                    <Input.Password />
                  </Form.Item>
                  <Form.Item
                    name="newPassword"
                    label="New Password"
                    rules={passwordRules.newPassword}
                  >
                    <Input.Password />
                  </Form.Item>
                  <Form.Item
                    name="confirmPassword"
                    label="Confirm New Password"
                    rules={passwordRules.confirmPassword}
                  >
                    <Input.Password />
                  </Form.Item>
                  <Form.Item>
                    <Button type="primary" htmlType="submit">
                      Update Password
                    </Button>
                  </Form.Item>
                </Form>
              </div>
            ),
          },
          {
            key: 'preferences',
            label: language?.startsWith('zh') ? '偏好' : 'Preferences',
            children: (
              <div style={{ maxWidth: 400 }}>
                <h3 style={{ fontSize: 16, fontWeight: 600, marginBottom: 20 }}>
                  {language?.startsWith('zh') ? '显示偏好' : 'Display Preferences'}
                </h3>
                <Form layout="vertical">
                  <Form.Item label={language?.startsWith('zh') ? '语言' : 'Language'}>
                    <Select
                      value={preferences.language}
                      onChange={(value) => {
                        setPreferences({ ...preferences, language: value })
                        setLanguage(value)
                        message.success(
                          value.startsWith('zh') ? '语言已更新' : 'Language updated',
                        )
                      }}
                    >
                      <Select.Option value="en">English</Select.Option>
                      <Select.Option value="zh-cn">中文</Select.Option>
                    </Select>
                  </Form.Item>
                  <Form.Item label={language?.startsWith('zh') ? '主题' : 'Theme'}>
                    <Select
                      value={preferences.theme}
                      onChange={(value) => {
                        setPreferences({ ...preferences, theme: value })
                        message.info(
                          language?.startsWith('zh') ? '主题已保存（本地）' : 'Theme preference saved (local only)',
                        )
                      }}
                    >
                      <Select.Option value="light">Light</Select.Option>
                      <Select.Option value="dark">Dark</Select.Option>
                      <Select.Option value="system">System</Select.Option>
                    </Select>
                  </Form.Item>
                </Form>
              </div>
            ),
          },
        ]}
      />
    </Card>
  )
}
