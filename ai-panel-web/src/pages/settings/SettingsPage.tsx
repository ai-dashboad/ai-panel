import { useEffect } from 'react'
import { Button, Card, Form, Input, Tabs, message } from 'antd'
import { useUserStore } from '@/stores/user'
import { userApi } from '@/api/user'

export default function SettingsPage() {
  const userInfo = useUserStore((s) => s.userInfo)
  const fetchUserInfo = useUserStore((s) => s.fetchUserInfo)
  const [profileForm] = Form.useForm()
  const [pwdForm] = Form.useForm()

  useEffect(() => {
    profileForm.setFieldsValue({
      displayName: userInfo?.displayName,
      email: userInfo?.email,
    })
  }, [userInfo, profileForm])

  return (
    <Card title="Settings">
      <Tabs
        items={[
          {
            key: 'profile',
            label: 'Profile',
            children: (
              <Form
                form={profileForm}
                layout="vertical"
                style={{ maxWidth: 480 }}
                onFinish={async (values) => {
                  await userApi.updateUserInfo(values)
                  await fetchUserInfo()
                  message.success('Profile updated')
                }}
              >
                <Form.Item label="Username">
                  <Input disabled value={userInfo?.username} />
                </Form.Item>
                <Form.Item name="displayName" label="Display name">
                  <Input />
                </Form.Item>
                <Form.Item name="email" label="Email" rules={[{ type: 'email' }]}>
                  <Input />
                </Form.Item>
                <Button type="primary" htmlType="submit">
                  Save
                </Button>
              </Form>
            ),
          },
          {
            key: 'password',
            label: 'Password',
            children: (
              <Form
                form={pwdForm}
                layout="vertical"
                style={{ maxWidth: 480 }}
                onFinish={async (values) => {
                  await userApi.changePassword({
                    oldPassword: values.oldPassword,
                    newPassword: values.newPassword,
                  })
                  message.success('Password changed')
                  pwdForm.resetFields()
                }}
              >
                <Form.Item name="oldPassword" label="Current password" rules={[{ required: true }]}>
                  <Input.Password />
                </Form.Item>
                <Form.Item name="newPassword" label="New password" rules={[{ required: true, min: 6 }]}>
                  <Input.Password />
                </Form.Item>
                <Button type="primary" htmlType="submit">
                  Change password
                </Button>
              </Form>
            ),
          },
        ]}
      />
    </Card>
  )
}
