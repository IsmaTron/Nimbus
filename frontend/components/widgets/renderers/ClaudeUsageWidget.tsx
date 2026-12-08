'use client'

import { useState, type ReactNode } from 'react'
import { useLocale, useTranslations } from 'next-intl'
import type {
  ClaudeLimit,
  ClaudeTokens,
  ClaudeUsagePayload,
  ClaudeUsageWidgetConfig,
} from '@/types'
import type { WidgetRendererProps } from '@/components/widgets/registry'

// "claude-sonnet-5-5-20260101" reads as "Sonnet 5.5": the family, then the
// version; the date of a snapshot is left out
export function claudeModelName(model: string): string {
  const parts = model
    .replace(/^claude-/, '')
    .split('-')
    .filter((part) => part && !/^\d{8}$/.test(part))
  const words = parts.filter((part) => !/^\d+$/.test(part))
  const version = parts.filter((part) => /^\d+$/.test(part)).join('.')
  const name = words.map((word) => word[0].toUpperCase() + word.slice(1)).join(' ')
  return [name, version].filter(Boolean).join(' ') || model
}

export function claudeTokenTotal(tokens: ClaudeTokens): number {
  return tokens.input + tokens.output + tokens.cache_read + tokens.cache_write
}

const BAR_STEP = 10
const BAR_WIDTH = 7
const CHART_HEIGHT = 48

// The columns of the limits table and the limiters each one reads, the first
// that the group has. Anthropic counts input tokens "cache aware" (cache
// reads are left out) on the newer models and plainly on the older ones.
const LIMITERS = [
  ['requests_per_minute'],
  ['input_tokens_per_minute', 'input_tokens_per_minute_cache_aware'],
  ['output_tokens_per_minute'],
] as const

export function claudeLimitValue(limit: ClaudeLimit, names: readonly string[]): number | undefined {
  return names.map((name) => limit.limits[name]).find((value) => value !== undefined)
}

function hasLimiters(limit: ClaudeLimit): boolean {
  return LIMITERS.some((names) => claudeLimitValue(limit, names) !== undefined)
}

function Section({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section className="min-w-0">
      <h4 className="text-text-muted mb-1.5 text-[11px] font-semibold tracking-wide uppercase">
        {title}
      </h4>
      {children}
    </section>
  )
}

function Stat({ label, value, note }: { label: string; value: string; note?: string }) {
  return (
    <div className="border-card-border bg-background/40 min-w-0 rounded-md border px-2.5 py-1.5">
      <dt className="text-text-muted truncate text-[11px]">{label}</dt>
      <dd className="text-text-primary truncate text-base font-semibold tabular-nums">{value}</dd>
      {note && <dd className="text-text-muted truncate text-[11px] tabular-nums">{note}</dd>}
    </div>
  )
}

// Personal fork (docs/PERSONAL.md): what the organization spent on the Claude
// API over the last days: spend and tokens per day, by model and by key, the
// rate limits and Claude Code. It lays itself out by the room it gets.
export default function ClaudeUsageWidget({
  snapshot,
}: WidgetRendererProps<ClaudeUsageWidgetConfig>) {
  const t = useTranslations('widgets.claudeUsage')
  const locale = useLocale()
  // An organization has a dozen rate-limit groups; the ones of the models it
  // used are the ones that matter, the rest are a click away
  const [allLimits, setAllLimits] = useState(false)
  const usage = snapshot?.payload as ClaudeUsagePayload | null | undefined
  if (!usage) return null // WidgetCard shows loading and errors

  const money = new Intl.NumberFormat(locale, {
    style: 'currency',
    currency: 'USD',
    maximumFractionDigits: 2,
  })
  const compact = new Intl.NumberFormat(locale, { notation: 'compact', maximumFractionDigits: 1 })
  const whole = new Intl.NumberFormat(locale)
  const shortDate = new Intl.DateTimeFormat(locale, {
    day: 'numeric',
    month: 'short',
    timeZone: 'UTC',
  })
  const day = (date: string) => {
    const parsed = new Date(`${date}T00:00:00Z`)
    return Number.isNaN(parsed.getTime()) ? date : shortDate.format(parsed)
  }

  const { totals, daily } = usage
  const tokens = claudeTokenTotal(totals)
  const last = daily[daily.length - 1]
  // Bars show spend; an organization on credits that cost nothing shows tokens
  const byCost = totals.cost > 0
  const barValue = (entry: (typeof daily)[number]) =>
    byCost ? entry.cost : claudeTokenTotal(entry)
  const peak = Math.max(...daily.map(barValue), 0)
  const empty = totals.cost === 0 && tokens === 0

  // Keys, limits and Claude Code show with or without use in the period
  const kinds = [
    { key: 'input', value: totals.input, tone: 'bg-primary' },
    { key: 'output', value: totals.output, tone: 'bg-primary/65' },
    { key: 'cacheRead', value: totals.cache_read, tone: 'bg-primary/45' },
    { key: 'cacheWrite', value: totals.cache_write, tone: 'bg-primary/25' },
  ] as const
  const modelPeak = Math.max(
    ...usage.models.map((model) => (byCost ? model.cost : claudeTokenTotal(model))),
    0
  )
  const everyLimit = (usage.limits ?? []).filter(hasLimiters)
  const used = new Set(usage.models.map((model) => model.model))
  const usedLimits = everyLimit.filter((limit) => limit.models?.some((model) => used.has(model)))
  // Without a match (no use yet, or names that differ) all of them show
  const canNarrow = usedLimits.length > 0 && usedLimits.length < everyLimit.length
  const limits = canNarrow && !allLimits ? usedLimits : everyLimit
  const failed = (usage.failed ?? []).map((section) =>
    section === 'keys' ? t('keys') : section === 'limits' ? t('limits') : t('codeShort')
  )

  return (
    <div className="@container">
      <div className="space-y-4">
        <p className="text-text-muted flex flex-wrap items-baseline gap-x-2 text-xs">
          {usage.organization && (
            <span className="text-text-primary font-medium">{usage.organization}</span>
          )}
          <span>{t('period', { days: usage.days, date: day(usage.until) })}</span>
        </p>

        <dl className="grid grid-cols-2 gap-2 @lg:grid-cols-4">
          <Stat label={t('spend')} value={money.format(totals.cost)} />
          <Stat
            label={t('lastDay')}
            value={money.format(last?.cost ?? 0)}
            note={last ? day(last.date) : undefined}
          />
          <Stat
            label={t('average')}
            value={money.format(usage.days > 0 ? totals.cost / usage.days : 0)}
          />
          <Stat
            label={t('tokens')}
            value={compact.format(tokens)}
            note={t('tokensSplit', {
              input: compact.format(totals.input + totals.cache_read + totals.cache_write),
              output: compact.format(totals.output),
            })}
          />
        </dl>

        {empty ? (
          <p className="text-text-muted text-sm">{t('noUsage', { days: usage.days })}</p>
        ) : (
          <div>
            <svg
              viewBox={`0 0 ${daily.length * BAR_STEP} ${CHART_HEIGHT}`}
              preserveAspectRatio="none"
              className="text-primary h-16 w-full @xl:h-24"
              role="img"
              aria-label={t(byCost ? 'chartCost' : 'chartTokens', { days: usage.days })}
            >
              {daily.map((entry, index) => {
                const value = barValue(entry)
                // A day with use always shows, however small next to the peak
                const height =
                  peak > 0 && value > 0 ? Math.max((value / peak) * (CHART_HEIGHT - 2), 1.5) : 0
                return (
                  <g key={entry.date}>
                    <title>
                      {t('bar', {
                        date: day(entry.date),
                        cost: money.format(entry.cost),
                        tokens: compact.format(claudeTokenTotal(entry)),
                      })}
                    </title>
                    {/* The whole column answers the pointer, not only the bar */}
                    <rect
                      x={index * BAR_STEP}
                      y={0}
                      width={BAR_STEP}
                      height={CHART_HEIGHT}
                      fill="transparent"
                    />
                    <rect
                      x={index * BAR_STEP + (BAR_STEP - BAR_WIDTH) / 2}
                      y={CHART_HEIGHT - height}
                      width={BAR_WIDTH}
                      height={height}
                      rx={1}
                      fill="currentColor"
                    />
                  </g>
                )
              })}
            </svg>
            <div className="text-text-muted mt-1 flex justify-between text-[11px] tabular-nums">
              <span>{daily[0] ? day(daily[0].date) : ''}</span>
              <span>{last ? day(last.date) : ''}</span>
            </div>
          </div>
        )}

        <div className="grid gap-4 @2xl:grid-cols-2">
          {usage.models.length > 0 && (
            <Section title={t('models')}>
              <ul className="space-y-1.5">
                {usage.models.map((model) => {
                  const value = byCost ? model.cost : claudeTokenTotal(model)
                  return (
                    <li key={model.model}>
                      <div className="flex items-baseline justify-between gap-2 text-sm">
                        <span className="text-text-primary truncate" title={model.model}>
                          {claudeModelName(model.model)}
                        </span>
                        <span className="text-text-muted shrink-0 text-xs tabular-nums">
                          <span className="text-text-primary font-medium">
                            {money.format(model.cost)}
                          </span>
                          {' · '}
                          {compact.format(claudeTokenTotal(model))}
                        </span>
                      </div>
                      <div className="bg-card-border/60 mt-0.5 h-1 overflow-hidden rounded-full">
                        <div
                          className="bg-primary h-full rounded-full"
                          style={{ width: `${modelPeak > 0 ? (value / modelPeak) * 100 : 0}%` }}
                        />
                      </div>
                    </li>
                  )
                })}
              </ul>
            </Section>
          )}

          {tokens > 0 && (
            <Section title={t('tokenKinds')}>
              <div className="bg-card-border/60 flex h-2 overflow-hidden rounded-full">
                {kinds.map((kind) => (
                  <div
                    key={kind.key}
                    className={kind.tone}
                    style={{ width: `${(kind.value / tokens) * 100}%` }}
                  />
                ))}
              </div>
              <dl className="mt-2 grid grid-cols-2 gap-x-4 gap-y-1 text-xs">
                {kinds.map((kind) => (
                  <div key={kind.key} className="flex items-center gap-1.5">
                    <span className={`${kind.tone} h-2 w-2 shrink-0 rounded-sm`} />
                    <dt className="text-text-muted truncate">{t(kind.key)}</dt>
                    <dd className="text-text-primary ml-auto tabular-nums">
                      {compact.format(kind.value)}
                    </dd>
                  </div>
                ))}
              </dl>
            </Section>
          )}

          {usage.keys && usage.keys.length > 0 && (
            <Section title={t('keys')}>
              <ul className="space-y-1 text-sm">
                {usage.keys.map((key, index) => (
                  <li key={index} className="flex items-baseline justify-between gap-2">
                    <span className="text-text-primary min-w-0 truncate">
                      {key.console
                        ? t('console')
                        : key.status === 'deleted'
                          ? t('deletedKeys')
                          : key.name}
                      {key.status && key.status !== 'active' && key.status !== 'deleted' && (
                        <span className="text-text-muted ml-1.5 text-xs">{t('inactive')}</span>
                      )}
                    </span>
                    <span className="text-text-muted shrink-0 text-xs tabular-nums">
                      {compact.format(key.tokens)}
                    </span>
                  </li>
                ))}
              </ul>
            </Section>
          )}

          {limits.length > 0 && (
            <Section title={t('limits')}>
              <div className="overflow-x-auto">
                <table className="w-full text-xs">
                  <thead>
                    <tr className="text-text-muted text-left">
                      <th className="pr-2 pb-1 font-normal">{t('limitGroup')}</th>
                      <th className="px-2 pb-1 text-right font-normal whitespace-nowrap">
                        {t('limitRequests')}
                      </th>
                      <th className="px-2 pb-1 text-right font-normal whitespace-nowrap">
                        {t('limitInput')}
                      </th>
                      <th className="pb-1 pl-2 text-right font-normal whitespace-nowrap">
                        {t('limitOutput')}
                      </th>
                    </tr>
                  </thead>
                  <tbody>
                    {limits.map((limit) => (
                      <tr key={`${limit.kind}:${limit.name}`}>
                        <th className="text-text-primary py-0.5 pr-2 text-left font-normal">
                          {limit.name}
                        </th>
                        {LIMITERS.map((names, index) => {
                          const value = claudeLimitValue(limit, names)
                          return (
                            <td
                              key={names[0]}
                              className={`text-text-primary py-0.5 text-right whitespace-nowrap tabular-nums ${index === LIMITERS.length - 1 ? 'pl-2' : 'px-2'}`}
                            >
                              {value === undefined ? '–' : compact.format(value)}
                            </td>
                          )
                        })}
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
              {canNarrow && (
                <button
                  type="button"
                  onClick={() => setAllLimits(!allLimits)}
                  className="text-primary hover:text-primary-hover mt-1 text-xs"
                >
                  {allLimits ? t('limitsMine') : t('limitsAll', { count: everyLimit.length })}
                </button>
              )}
            </Section>
          )}

          {usage.code && (
            <Section title={t('code', { days: usage.code.days })}>
              <dl className="grid grid-cols-2 gap-x-4 gap-y-1 text-xs">
                {(
                  [
                    ['sessions', whole.format(usage.code.sessions)],
                    ['codeCost', money.format(usage.code.cost)],
                    ['linesAdded', `+${whole.format(usage.code.lines_added)}`],
                    ['linesRemoved', `−${whole.format(usage.code.lines_removed)}`],
                    ['commits', whole.format(usage.code.commits)],
                    ['pullRequests', whole.format(usage.code.pull_requests)],
                  ] as const
                ).map(([key, value]) => (
                  <div key={key} className="flex items-baseline justify-between gap-2">
                    <dt className="text-text-muted truncate">{t(key)}</dt>
                    <dd className="text-text-primary tabular-nums">{value}</dd>
                  </div>
                ))}
              </dl>
            </Section>
          )}
        </div>

        <div className="text-text-muted space-y-0.5 text-[11px]">
          {totals.other_cost > 0 && (
            <p>{t('otherCost', { cost: money.format(totals.other_cost) })}</p>
          )}
          {totals.web_searches > 0 && (
            <p>{t('webSearches', { count: whole.format(totals.web_searches) })}</p>
          )}
          {failed.length > 0 && (
            <p className="text-warning">{t('failed', { sections: failed.join(', ') })}</p>
          )}
          <p>{t('scope')}</p>
        </div>
      </div>
    </div>
  )
}
