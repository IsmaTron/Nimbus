'use client'

import { useTranslations } from 'next-intl'
import { inputClass, labelClass } from '@/components/widgets/forms/fieldStyles'

// What the server uses for a widget whose type names no pace, and the
// shortest it takes
export const DEFAULT_WIDGET_REFRESH = 300
const SHORTEST_WIDGET_REFRESH = 10

// The paces on offer; a widget keeps one that is not among them
const PACES = [60, 300, 900, 3600, 21600, 86400]

// The paces a widget can pick: the ones its type allows, and its own
export function refreshPaces(current: number, min: number): number[] {
  const paces = PACES.filter((pace) => pace >= min)
  if (!paces.includes(current)) paces.push(current)
  return paces.sort((a, b) => a - b)
}

interface WidgetRefreshFieldProps {
  // The widget's pace, or its type's for a new one
  current?: number
  // The shortest pace the type takes
  min?: number
  // The pace picked here; null when the user left it alone
  value: number | null
  onChange: (seconds: number) => void
  disabled?: boolean
}

// Personal fork (docs/PERSONAL.md): how often the server reads a polled
// widget again, in its dialog. Some data closes once a day; some is worth a
// look every few minutes.
export default function WidgetRefreshField({
  current = DEFAULT_WIDGET_REFRESH,
  min = SHORTEST_WIDGET_REFRESH,
  value,
  onChange,
  disabled,
}: WidgetRefreshFieldProps) {
  const t = useTranslations('personal.widgetRefresh')
  const label = (seconds: number) => {
    if (seconds === 86400) return t('day')
    if (seconds % 3600 === 0) return t('hours', { count: seconds / 3600 })
    if (seconds % 60 === 0) return t('minutes', { count: seconds / 60 })
    return t('seconds', { count: seconds })
  }

  return (
    <div>
      <label htmlFor="widget-refresh" className={labelClass}>
        {t('label')}
      </label>
      <select
        id="widget-refresh"
        value={value ?? current}
        onChange={(e) => onChange(Number(e.target.value))}
        disabled={disabled}
        className={inputClass}
      >
        {refreshPaces(current, min).map((pace) => (
          <option key={pace} value={pace}>
            {label(pace)}
          </option>
        ))}
      </select>
      <p className="text-text-muted mt-1 text-xs">{t('hint')}</p>
    </div>
  )
}
