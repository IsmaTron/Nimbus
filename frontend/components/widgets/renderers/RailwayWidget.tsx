'use client'

import { useLocale, useTranslations } from 'next-intl'
import type { RailwayPayload, RailwayServiceInfo, RailwayWidgetConfig } from '@/types'
import type { WidgetRendererProps } from '@/components/widgets/registry'

type Tone = 'ok' | 'bad' | 'busy' | 'idle'

// The names the statuses have in the messages
type StatusLabel =
  | 'success'
  | 'sleeping'
  | 'failed'
  | 'crashed'
  | 'building'
  | 'deploying'
  | 'queued'
  | 'needsApproval'
  | 'removed'
  | 'skipped'
  | 'none'
  | 'unknown'

// Railway's deployment statuses, by what they mean on a dashboard
const STATUS: Record<string, { label: StatusLabel; tone: Tone }> = {
  success: { label: 'success', tone: 'ok' },
  sleeping: { label: 'sleeping', tone: 'idle' },
  failed: { label: 'failed', tone: 'bad' },
  crashed: { label: 'crashed', tone: 'bad' },
  building: { label: 'building', tone: 'busy' },
  deploying: { label: 'deploying', tone: 'busy' },
  initializing: { label: 'queued', tone: 'busy' },
  queued: { label: 'queued', tone: 'busy' },
  waiting: { label: 'queued', tone: 'busy' },
  needs_approval: { label: 'needsApproval', tone: 'busy' },
  removed: { label: 'removed', tone: 'idle' },
  removing: { label: 'removed', tone: 'idle' },
  skipped: { label: 'skipped', tone: 'idle' },
  '': { label: 'none', tone: 'idle' },
}

export function railwayStatus(status: string): { label: StatusLabel; tone: Tone } {
  return STATUS[status] ?? { label: 'unknown', tone: 'idle' }
}

const DOT: Record<Tone, string> = {
  ok: 'bg-success',
  bad: 'bg-error',
  busy: 'bg-warning',
  idle: 'bg-text-muted/50',
}

const RESOURCES = [
  { key: 'cpu', tone: 'bg-primary' },
  { key: 'memory', tone: 'bg-primary/70' },
  { key: 'egress', tone: 'bg-primary/50' },
  { key: 'volume', tone: 'bg-primary/35' },
  { key: 'backup', tone: 'bg-primary/20' },
] as const

function Stat({
  label,
  value,
  alert,
}: {
  label: string
  value: string
  // The figure is a problem to look at
  alert?: boolean
}) {
  return (
    <div className="border-card-border bg-background/40 min-w-0 rounded-md border px-2.5 py-1.5">
      <dt className="text-text-muted truncate text-[11px]">{label}</dt>
      <dd
        className={`truncate text-base font-semibold tabular-nums ${alert ? 'text-error' : 'text-text-primary'}`}
      >
        {value}
      </dd>
    </div>
  )
}

// Personal fork (docs/PERSONAL.md): a Railway workspace at a glance. Every
// project with its services and their newest deployment, and what the
// billing period has cost so far. It lays itself out by the room it gets.
export default function RailwayWidget({ snapshot }: WidgetRendererProps<RailwayWidgetConfig>) {
  const t = useTranslations('widgets.railway')
  const locale = useLocale()
  const railway = snapshot?.payload as RailwayPayload | null | undefined
  if (!railway) return null // WidgetCard shows loading and errors

  const money = new Intl.NumberFormat(locale, {
    style: 'currency',
    currency: 'USD',
    maximumFractionDigits: 2,
  })
  const whole = new Intl.NumberFormat(locale)
  const shortDate = new Intl.DateTimeFormat(locale, { day: 'numeric', month: 'short' })
  const fullDate = new Intl.DateTimeFormat(locale, { dateStyle: 'medium', timeStyle: 'short' })
  const date = (value: string, format: Intl.DateTimeFormat) => {
    const parsed = new Date(value)
    return Number.isNaN(parsed.getTime()) ? value : format.format(parsed)
  }

  const { usage } = railway
  const metered = usage ? RESOURCES.reduce((sum, { key }) => sum + usage.breakdown[key], 0) : 0
  const limit =
    usage && usage.soft_limit !== null
      ? usage.hard_limit !== null
        ? t('limitHard', {
            soft: money.format(usage.soft_limit),
            hard: money.format(usage.hard_limit),
          })
        : t('limit', { soft: money.format(usage.soft_limit) })
      : null

  const service = (item: RailwayServiceInfo, index: number) => {
    const status = railwayStatus(item.status)
    return (
      <li key={index} className="flex items-center gap-2 text-sm">
        <span
          className={`${DOT[status.tone]} h-2 w-2 shrink-0 rounded-full`}
          role="img"
          aria-label={t(`status.${status.label}`)}
        />
        <span className="text-text-primary min-w-0 flex-1 truncate" title={item.name}>
          {item.name}
        </span>
        <span
          className={`shrink-0 text-xs ${status.tone === 'bad' ? 'text-error' : 'text-text-muted'}`}
          title={
            item.deployed_at
              ? t('deployedAt', { date: date(item.deployed_at, fullDate) })
              : undefined
          }
        >
          {t(`status.${status.label}`)}
          {item.deployed_at && ` · ${date(item.deployed_at, shortDate)}`}
        </span>
        {usage && (
          <span className="text-text-muted w-16 shrink-0 text-right text-xs tabular-nums">
            {money.format(item.cost)}
          </span>
        )}
      </li>
    )
  }

  return (
    <div className="@container">
      <div className="space-y-4">
        <p className="text-text-muted flex flex-wrap items-baseline gap-x-2 text-xs">
          {railway.workspace && (
            <span className="text-text-primary font-medium">{railway.workspace}</span>
          )}
          {usage && (
            <span>
              {t('period', {
                start: date(usage.start, shortDate),
                end: date(usage.end, shortDate),
              })}
            </span>
          )}
        </p>

        <dl className="grid grid-cols-2 gap-2 @lg:grid-cols-4">
          {usage ? (
            <>
              <Stat label={t('spend')} value={money.format(usage.current)} />
              <Stat
                label={t('estimated')}
                value={usage.estimated === null ? '–' : money.format(usage.estimated)}
              />
            </>
          ) : (
            <>
              <Stat
                label={t('projects')}
                value={whole.format(railway.projects.filter((p) => !p.deleted).length)}
              />
              <Stat
                label={t('lastDeploy')}
                value={railway.last_deploy ? date(railway.last_deploy, shortDate) : t('never')}
              />
            </>
          )}
          <Stat label={t('services')} value={whole.format(railway.services)} />
          <Stat
            label={t('failed')}
            value={whole.format(railway.failed)}
            alert={railway.failed > 0}
          />
        </dl>

        {usage && (limit || usage.over_limit) && (
          <p className="text-text-muted text-xs">
            {limit}
            {usage.over_limit && <span className="text-error ml-2">{t('overLimit')}</span>}
          </p>
        )}

        {usage && metered > 0 && (
          <section>
            <h4 className="text-text-muted mb-1.5 text-[11px] font-semibold tracking-wide uppercase">
              {t('breakdown')}
            </h4>
            <div className="bg-card-border/60 flex h-2 overflow-hidden rounded-full">
              {RESOURCES.map(({ key, tone }) => (
                <div
                  key={key}
                  className={tone}
                  style={{ width: `${(usage.breakdown[key] / metered) * 100}%` }}
                />
              ))}
            </div>
            <dl className="mt-2 flex flex-wrap gap-x-4 gap-y-1 text-xs">
              {RESOURCES.filter(({ key }) => usage.breakdown[key] > 0).map(({ key, tone }) => (
                <div key={key} className="flex items-center gap-1.5">
                  <span className={`${tone} h-2 w-2 shrink-0 rounded-sm`} />
                  <dt className="text-text-muted">{t(key)}</dt>
                  <dd className="text-text-primary tabular-nums">
                    {money.format(usage.breakdown[key])}
                  </dd>
                </div>
              ))}
            </dl>
          </section>
        )}

        {railway.projects.length === 0 ? (
          <p className="text-text-muted text-sm">{t('noProjects')}</p>
        ) : (
          <div className="grid gap-3 @2xl:grid-cols-2 @7xl:grid-cols-4">
            {railway.projects.map((project, index) => (
              <section
                key={index}
                className="border-card-border bg-background/40 min-w-0 rounded-md border px-3 py-2"
              >
                <h4 className="mb-1.5 flex items-baseline justify-between gap-2">
                  <span
                    className={`truncate text-sm font-semibold ${project.deleted ? 'text-text-muted' : 'text-text-primary'}`}
                  >
                    {project.deleted ? t('deletedProjects') : project.name}
                  </span>
                  {usage && (
                    <span className="text-text-primary shrink-0 text-sm font-medium tabular-nums">
                      {money.format(project.cost)}
                    </span>
                  )}
                </h4>
                {project.services.length > 0 ? (
                  <ul className="space-y-1">{project.services.map(service)}</ul>
                ) : (
                  !project.deleted && <p className="text-text-muted text-xs">{t('noServices')}</p>
                )}
              </section>
            ))}
          </div>
        )}

        <div className="text-text-muted space-y-0.5 text-[11px]">
          {railway.unread?.includes('usage') && <p className="text-warning">{t('unreadUsage')}</p>}
          {usage && <p>{t('prices')}</p>}
        </div>
      </div>
    </div>
  )
}
