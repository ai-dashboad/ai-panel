import { useCallback, useEffect, useRef, useState } from 'react'
import { Alert, Button, Modal, QRCode, Result, Spin, Typography, message } from 'antd'
import { CopyOutlined, LinkOutlined } from '@ant-design/icons'
import { paymentApi, type PaymentOrder } from '@/api/payment'
import { useI18n } from '@/i18n/useI18n'

const POLL_MS = 3000

interface Props {
  /** Order to show. Null closes the modal. */
  order: PaymentOrder | null
  onClose: () => void
  /** Called whenever the polled status changes (e.g. to refresh balance / lists). */
  onStatus?: (order: PaymentOrder) => void
}

function fmtRemaining(ms: number) {
  const s = Math.max(0, Math.floor(ms / 1000))
  const m = Math.floor(s / 60)
  return `${String(m).padStart(2, '0')}:${String(s % 60).padStart(2, '0')}`
}

export default function PayModal({ order, onClose, onStatus }: Props) {
  const { t } = useI18n(['payment', 'common'])
  const [current, setCurrent] = useState<PaymentOrder | null>(order)
  const [now, setNow] = useState(() => Date.now())
  const onStatusRef = useRef(onStatus)
  onStatusRef.current = onStatus

  useEffect(() => {
    setCurrent(order)
  }, [order])

  const orderNo = current?.orderNo
  const status = current?.status

  // Poll order status while pending.
  useEffect(() => {
    if (!orderNo || status !== 'pending') return
    let stopped = false
    const tick = async () => {
      try {
        const res = await paymentApi.getOrder(orderNo)
        if (stopped) return
        setCurrent((prev) => (prev && prev.orderNo === res.data.orderNo ? { ...prev, ...res.data } : prev))
        if (res.data.status !== 'pending') onStatusRef.current?.(res.data)
      } catch {
        // transient network error: keep polling
      }
    }
    const id = window.setInterval(tick, POLL_MS)
    return () => {
      stopped = true
      window.clearInterval(id)
    }
  }, [orderNo, status])

  // Countdown ticker.
  useEffect(() => {
    if (!orderNo || status !== 'pending') return
    const id = window.setInterval(() => setNow(Date.now()), 1000)
    return () => window.clearInterval(id)
  }, [orderNo, status])

  const copy = useCallback(
    async (text: string) => {
      try {
        await navigator.clipboard.writeText(text)
        message.success(t('payment.copied'))
      } catch {
        message.error(t('payment.copyFail'))
      }
    },
    [t],
  )

  if (!current) return null
  const remaining = new Date(current.expiresAt).getTime() - now
  const isAddress = current.provider === 'usdt' && !!current.payAddress && !current.payUrl
  const providerLabel = t(`payment.provider.${current.provider}`)
  const channelLabel = current.channel ? ` · ${t(`payment.channel.${current.channel}`)}` : ''

  let body: React.ReactNode
  if (current.status === 'paid') {
    body = (
      <Result
        status="success"
        title={t('payment.paidTitle')}
        subTitle={
          current.purpose === 'balance_topup'
            ? t('payment.paidTopup', { usd: current.creditUsd.toFixed(2) })
            : t('payment.paidSku')
        }
        extra={
          <Button type="primary" onClick={onClose}>
            {t('payment.done')}
          </Button>
        }
      />
    )
  } else if (current.status === 'expired' || current.status === 'failed' || current.status === 'refunded') {
    body = (
      <Result
        status={current.status === 'refunded' ? 'info' : 'warning'}
        title={t(`payment.status.${current.status}`)}
        subTitle={current.failReason || t('payment.expiredHint')}
        extra={<Button onClick={onClose}>{t('payment.close')}</Button>}
      />
    )
  } else {
    body = (
      <div className="pay-modal__body" data-testid="pay-modal-pending">
        <div className="pay-modal__amount">
          <span className="pay-modal__amount-num">
            {current.provider === 'usdt'
              ? `${current.payAmount.toFixed(3)} USDT`
              : `${current.currency === 'CNY' ? '¥' : '$'}${current.payAmount.toFixed(2)}`}
          </span>
          <span className="pay-modal__meta">
            {providerLabel}
            {channelLabel}
          </span>
        </div>

        {current.qrCode && !isAddress && (
          <div className="pay-modal__qr">
            <QRCode value={current.qrCode} size={200} bgColor="#ffffff" color="#000000" bordered={false} />
            <p className="pay-modal__hint">{t('payment.scanHint')}</p>
          </div>
        )}

        {isAddress && (
          <div className="pay-modal__crypto">
            <QRCode value={current.payAddress} size={160} bgColor="#ffffff" color="#000000" bordered={false} />
            <Alert type="warning" showIcon message={t('payment.usdtExact')} />
            <div className="pay-modal__field">
              <span className="pay-modal__label">{t('payment.usdtNetwork')}</span>
              <code>TRON (TRC20)</code>
            </div>
            <div className="pay-modal__field">
              <span className="pay-modal__label">{t('payment.usdtAddress')}</span>
              <code className="pay-modal__code">{current.payAddress}</code>
              <Button size="small" icon={<CopyOutlined />} onClick={() => copy(current.payAddress)} />
            </div>
            <div className="pay-modal__field">
              <span className="pay-modal__label">{t('payment.usdtAmount')}</span>
              <code className="pay-modal__code">{current.payAmount.toFixed(3)}</code>
              <Button size="small" icon={<CopyOutlined />} onClick={() => copy(current.payAmount.toFixed(3))} />
            </div>
          </div>
        )}

        {current.payUrl && (
          <Button
            type="primary"
            size="large"
            block
            icon={<LinkOutlined />}
            href={current.payUrl}
            target="_blank"
            rel="noopener noreferrer"
          >
            {t('payment.openPayPage')}
          </Button>
        )}

        <div className="pay-modal__status">
          <Spin size="small" />
          <span>{t('payment.waiting')}</span>
          <span className="pay-modal__timer">
            {remaining > 0 ? t('payment.expiresIn', { time: fmtRemaining(remaining) }) : t('payment.expiring')}
          </span>
        </div>
        <Typography.Text type="secondary" className="pay-modal__order">
          {t('payment.orderNo')}: {current.orderNo}
        </Typography.Text>
      </div>
    )
  }

  return (
    <Modal
      open
      centered
      width={420}
      footer={null}
      maskClosable={false}
      title={t('payment.payTitle')}
      onCancel={onClose}
      className="pay-modal"
    >
      {body}
    </Modal>
  )
}
