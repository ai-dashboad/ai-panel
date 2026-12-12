import { Tag, Typography, message } from 'antd'
import { CopyOutlined } from '@ant-design/icons'
import type { CatalogModel, PriceUnit } from '@/types/model'
import { PROVIDER_META } from '@/data/catalogFallback'
import { useI18n } from '@/i18n/useI18n'
import './ModelCard.scss'

export default function ModelCard({ model, priceUnit }: { model: CatalogModel; priceUnit: PriceUnit }) {
  const { t } = useI18n(['models', 'common'])
  const color = PROVIDER_META[model.provider]?.color || '#64748b'
  const unitLabel = priceUnit === '1M' ? '1M' : '1K'
  const currency = model.currency === 'CNY' ? '¥' : '$'

  const formatSell = (perMillion?: number, perThousand?: number) => {
    if (priceUnit === '1M') {
      const v = perMillion ?? (perThousand ?? 0) * 1000
      return v >= 10 ? v.toFixed(1) : v.toFixed(2)
    }
    const v = perThousand ?? (perMillion ?? 0) / 1000
    return v.toFixed(4)
  }

  const copyId = async () => {
    await navigator.clipboard.writeText(model.id)
    message.success(t('models.idCopied'))
  }

  return (
    <article className="model-card" data-testid="model-card">
      <header className="card-head">
        <div className="title-row">
          <span className="model-id" title={model.id}>
            {model.id}
          </span>
          <button type="button" className="icon-btn" aria-label={t('models.copyId')} onClick={copyId}>
            <CopyOutlined />
          </button>
        </div>
        <span className="provider-badge" style={{ background: color }}>
          {(model.provider || '?').charAt(0).toUpperCase()}
        </span>
      </header>
      <Typography.Paragraph type="secondary" className="desc">
        {model.description || t('models.noDescription')}
      </Typography.Paragraph>
      <div className="pricing">
        <div className="price-label">
          {currency} · {model.peakEnabled ? t('models.peakPrice') : t('models.dynamicPricing')}
        </div>
        <div>
          {t('models.input')} <strong>{currency}{formatSell(model.sellInputPricePerMillion, model.inputPrice)}</strong> / {unitLabel}
        </div>
        <div>
          {t('models.output')} <strong>{currency}{formatSell(model.sellOutputPricePerMillion, model.outputPrice)}</strong> / {unitLabel}
        </div>
        {model.peakEnabled && (model.offPeakInputPrice || model.sellOffPeakInputPricePerMillion) ? (
          <div>
            {t('models.offPeak')} {t('models.input')} <strong>{currency}{formatSell(model.sellOffPeakInputPricePerMillion, model.offPeakInputPrice)}</strong>
            {' · '}
            {t('models.output')} <strong>{currency}{formatSell(model.sellOffPeakOutputPricePerMillion, model.offPeakOutputPrice)}</strong>
          </div>
        ) : null}
      </div>
      <div className="tags">
        {model.groupName ? <Tag color="purple">{model.groupName}</Tag> : null}
        {model.peakEnabled ? <Tag color="orange">{t('models.peakOffPeak')}</Tag> : null}
        {(model.protocols || []).map((p) => (
          <Tag color="green" key={p}>
            {p}
          </Tag>
        ))}
      </div>
    </article>
  )
}
