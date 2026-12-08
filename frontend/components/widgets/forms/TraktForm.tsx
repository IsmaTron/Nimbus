'use client'

import { useTranslations } from 'next-intl'
import type { TraktWidgetConfig } from '@/types'
import type { WidgetFormProps } from '@/components/widgets/registry'
import { Toggle } from '@/components/ui/Toggle'
import { inputClass, labelClass } from '@/components/widgets/forms/fieldStyles'

export const TRAKT_LIMITS = [4, 6, 8, 10, 15]

const PARTS = [
  { key: 'hide_upcoming', id: 'trakt-upcoming', label: 'showUpcoming', hint: 'showUpcomingHint' },
  { key: 'hide_history', id: 'trakt-history', label: 'showHistory', hint: 'showHistoryHint' },
  {
    key: 'hide_watchlist',
    id: 'trakt-watchlist',
    label: 'showWatchlist',
    hint: 'showWatchlistHint',
  },
  { key: 'hide_stats', id: 'trakt-stats', label: 'showStats', hint: 'showStatsHint' },
  { key: 'hide_trending', id: 'trakt-trending', label: 'showTrending', hint: 'showTrendingHint' },
] as const

// Personal fork (docs/PERSONAL.md): how long the lists of the Trakt widget
// are and which parts it shows. Each part hidden is fewer requests to Trakt.
export default function TraktForm({
  config,
  onChange,
  disabled,
}: WidgetFormProps<TraktWidgetConfig>) {
  const t = useTranslations('widgets.trakt.form')
  // A length set over the API keeps its place in the list
  const limits = TRAKT_LIMITS.includes(config.limit)
    ? TRAKT_LIMITS
    : [...TRAKT_LIMITS, config.limit].sort((a, b) => a - b)
  const shown = PARTS.filter((part) => !config[part.key]).length

  return (
    <div className="space-y-4">
      <div>
        <label htmlFor="trakt-limit" className={labelClass}>
          {t('limit')}
        </label>
        <select
          id="trakt-limit"
          value={config.limit}
          onChange={(e) => onChange({ ...config, limit: Number(e.target.value) })}
          disabled={disabled}
          className={inputClass}
        >
          {limits.map((count) => (
            <option key={count} value={count}>
              {t('limitOption', { count })}
            </option>
          ))}
        </select>
      </div>

      {PARTS.map((part) => (
        <Toggle
          key={part.key}
          id={part.id}
          enabled={!config[part.key]}
          onChange={(show) => onChange({ ...config, [part.key]: !show })}
          label={t(part.label)}
          description={t(part.hint)}
          // A widget with every part hidden shows nothing
          disabled={disabled || (shown === 1 && !config[part.key])}
        />
      ))}
      <Toggle
        id="trakt-posters"
        enabled={!config.hide_posters}
        onChange={(show) => onChange({ ...config, hide_posters: !show })}
        label={t('showPosters')}
        description={t('showPostersHint')}
        disabled={disabled}
      />
      <p className="text-text-muted text-xs">{t('hint')}</p>
    </div>
  )
}
