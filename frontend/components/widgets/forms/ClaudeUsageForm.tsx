'use client'

import { useTranslations } from 'next-intl'
import type { ClaudeUsageWidgetConfig } from '@/types'
import type { WidgetFormProps } from '@/components/widgets/registry'
import { Toggle } from '@/components/ui/Toggle'
import { inputClass, labelClass } from '@/components/widgets/forms/fieldStyles'

export const CLAUDE_USAGE_DAYS = [7, 14, 30]

// Personal fork (docs/PERSONAL.md): the period of the report and which
// extras it carries. Each extra hidden is a request less to Anthropic.
export default function ClaudeUsageForm({
  config,
  onChange,
  disabled,
}: WidgetFormProps<ClaudeUsageWidgetConfig>) {
  const t = useTranslations('widgets.claudeUsage.form')
  // A period set over the API keeps its place in the list
  const days = CLAUDE_USAGE_DAYS.includes(config.days)
    ? CLAUDE_USAGE_DAYS
    : [...CLAUDE_USAGE_DAYS, config.days].sort((a, b) => a - b)

  return (
    <div className="space-y-4">
      <div>
        <label htmlFor="claude-usage-days" className={labelClass}>
          {t('days')}
        </label>
        <select
          id="claude-usage-days"
          value={config.days}
          onChange={(e) => onChange({ ...config, days: Number(e.target.value) })}
          disabled={disabled}
          className={inputClass}
        >
          {days.map((count) => (
            <option key={count} value={count}>
              {t('daysOption', { count })}
            </option>
          ))}
        </select>
      </div>

      <Toggle
        id="claude-usage-keys"
        enabled={!config.hide_keys}
        onChange={(show) => onChange({ ...config, hide_keys: !show })}
        label={t('showKeys')}
        description={t('showKeysHint')}
        disabled={disabled}
      />
      <Toggle
        id="claude-usage-limits"
        enabled={!config.hide_limits}
        onChange={(show) => onChange({ ...config, hide_limits: !show })}
        label={t('showLimits')}
        description={t('showLimitsHint')}
        disabled={disabled}
      />
      <Toggle
        id="claude-usage-code"
        enabled={!config.hide_code}
        onChange={(show) => onChange({ ...config, hide_code: !show })}
        label={t('showCode')}
        description={t('showCodeHint')}
        disabled={disabled}
      />

      <p className="text-text-muted text-xs">{t('hint')}</p>
    </div>
  )
}
