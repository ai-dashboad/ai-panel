import { useEffect, useState } from 'react'
import { Card, Col, Row, Statistic, Typography } from 'antd'
import { billingApi, type BillingMe } from '@/api/billing'
import { useUserStore } from '@/stores/user'

export default function DashboardPage() {
  const user = useUserStore((s) => s.userInfo)
  const [me, setMe] = useState<BillingMe | null>(null)

  useEffect(() => {
    billingApi.me().then((res) => setMe(res.data)).catch(() => undefined)
  }, [])

  return (
    <div>
      <Typography.Title level={3} style={{ marginTop: 0 }}>
        Welcome, {user?.username || 'user'}
      </Typography.Title>
      <Row gutter={[16, 16]}>
        <Col xs={24} sm={12} lg={6}>
          <Card>
            <Statistic title="Balance" prefix="$" value={me?.balance ?? user?.balance ?? 0} precision={4} />
          </Card>
        </Col>
        <Col xs={24} sm={12} lg={6}>
          <Card>
            <Statistic title="Requests" value={me?.summary?.totalRequests ?? 0} />
          </Card>
        </Col>
        <Col xs={24} sm={12} lg={6}>
          <Card>
            <Statistic title="Tokens" value={me?.summary?.totalTokens ?? 0} />
          </Card>
        </Col>
        <Col xs={24} sm={12} lg={6}>
          <Card>
            <Statistic
              title="Spend"
              prefix="$"
              value={me?.summary?.totalCost ?? me?.totalSpent ?? 0}
              precision={6}
            />
          </Card>
        </Col>
      </Row>
    </div>
  )
}
