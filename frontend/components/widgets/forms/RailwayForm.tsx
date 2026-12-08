'use client'

import { useTranslations } from 'next-intl'
import type { RailwayWidgetConfig } from '@/types'
import type { WidgetFormProps } from '@/components/widgets/registry'
import { Toggle } from '@/components/ui/Toggle'

// Personal fork (docs/PERSONAL.md): whether the Railway widget carries the
// cost of the period, which is three requests more and needs billing access
export default function RailwayForm({
  config,
  onChange,
  disabled,
}: WidgetFormProps<RailwayWidgetConfig>) {
  const t = useTranslations('widgets.railway.form')
  return (
    <div className="space-y-4">
      <Toggle
        id="railway-usage"
        enabled={!config.hide_usage}
        onChange={(show) => onChange({ ...config, hide_usage: !show })}
        label={t('showUsage')}
        description={t('showUsageHint')}
        disabled={disabled}
      />
      <p className="text-text-muted text-xs">{t('hint')}</p>
    </div>
  )
}
