'use client'

import type { ReactNode } from 'react'
import { useLocale, useTranslations } from 'next-intl'
import type { ProxmoxGuest, ProxmoxPayload, ProxmoxWidgetConfig } from '@/types'
import type { WidgetRendererProps } from '@/components/widgets/registry'

const UNITS = ['B', 'KiB', 'MiB', 'GiB', 'TiB', 'PiB']

// The unit a size reads best in: the largest that leaves it at 1 or more
export function byteUnit(bytes: number): number {
  let unit = 0
  for (let value = bytes; value >= 1024 && unit < UNITS.length - 1; value /= 1024) unit++
  return unit
}

// "16 GiB", or "8 / 16 GiB" for a part of a whole, both in the unit of the whole
export function formatBytes(format: Intl.NumberFormat, total: number, used?: number): string {
  const unit = byteUnit(total)
  const scale = 1024 ** unit
  const whole = `${format.format(total / scale)} ${UNITS[unit]}`
  return used === undefined ? whole : `${format.format(used / scale)} / ${whole}`
}

// How full something is, 0 to 100; 0 when its size is unknown
export function fullness(used: number, total: number): number {
  return total > 0 ? Math.min(100, Math.max(0, (used / total) * 100)) : 0
}

// Nearly full is worth a colour of its own
function meterTone(percent: number): string {
  return percent >= 90 ? 'bg-error' : percent >= 75 ? 'bg-warning' : 'bg-primary'
}

function Meter({ label, text, percent }: { label: string; text: string; percent: number }) {
  return (
    <div className="min-w-0">
      <div className="flex items-baseline justify-between gap-2 text-xs">
        <span className="text-text-muted truncate">{label}</span>
        <span className="text-text-primary shrink-0 tabular-nums">{text}</span>
      </div>
      <div
        className="bg-card-border/60 mt-1 h-1.5 overflow-hidden rounded-full"
        role="meter"
        aria-label={label}
        aria-valuemin={0}
        aria-valuemax={100}
        aria-valuenow={Math.round(percent)}
      >
        <div
          className={`${meterTone(percent)} h-full rounded-full`}
          style={{ width: `${percent}%` }}
        />
      </div>
    </div>
  )
}

function Stat({ label, value }: { label: string; value: string }) {
  return (
    <div className="border-card-border bg-background/40 min-w-0 rounded-md border px-2.5 py-1.5">
      <dt className="text-text-muted truncate text-[11px]">{label}</dt>
      <dd className="text-text-primary truncate text-base font-semibold tabular-nums">{value}</dd>
    </div>
  )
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

// Personal fork (docs/PERSONAL.md): a Proxmox node or cluster at a glance.
// What each node uses, every virtual machine and container with its state,
// and how full the storage is. It lays itself out by the room it gets.
export default function ProxmoxWidget({ snapshot }: WidgetRendererProps<ProxmoxWidgetConfig>) {
  const t = useTranslations('widgets.proxmox')
  const locale = useLocale()
  const proxmox = snapshot?.payload as ProxmoxPayload | null | undefined
  if (!proxmox) return null // WidgetCard shows loading and errors

  const size = new Intl.NumberFormat(locale, { maximumFractionDigits: 1 })
  const share = new Intl.NumberFormat(locale, { style: 'percent', maximumFractionDigits: 0 })
  const uptime = (seconds: number) => {
    const minutes = Math.floor(seconds / 60)
    const hours = Math.floor(minutes / 60)
    const days = Math.floor(hours / 24)
    if (days > 0) return t('days', { days, hours: hours % 24 })
    if (hours > 0) return t('hours', { hours, minutes: minutes % 60 })
    return t('minutes', { minutes })
  }

  const online = proxmox.nodes.filter((node) => node.online)
  const several = proxmox.nodes.length > 1

  const guests = (kind: ProxmoxGuest['kind']) => {
    const list = proxmox.guests.filter((guest) => guest.kind === kind)
    if (list.length === 0) return <p className="text-text-muted text-xs">{t('none')}</p>
    return (
      <ul className="space-y-1">
        {list.map((guest) => {
          const running = guest.status === 'running'
          const stopped = guest.status === 'stopped'
          const state = running
            ? t('running')
            : stopped
              ? t(kind === 'vm' ? 'stopped' : 'stoppedLxc')
              : t('paused')
          return (
            <li key={`${guest.node}:${guest.id}`} className="flex items-center gap-2 text-sm">
              <span
                className={`${running ? 'bg-success' : stopped ? 'bg-text-muted/50' : 'bg-warning'} h-2 w-2 shrink-0 rounded-full`}
                role="img"
                aria-label={state}
              />
              <span className="text-text-muted w-9 shrink-0 text-xs tabular-nums">{guest.id}</span>
              <span
                className={`min-w-0 flex-1 truncate ${running ? 'text-text-primary' : 'text-text-muted'}`}
                title={[guest.name, several ? guest.node : '', ...(guest.tags ?? [])]
                  .filter(Boolean)
                  .join(' · ')}
              >
                {guest.name}
              </span>
              {guest.lock && (
                <span
                  className="bg-warning/15 text-warning shrink-0 rounded px-1 text-[10px]"
                  title={t('locked', { lock: guest.lock })}
                >
                  {guest.lock}
                </span>
              )}
              {/* A narrow card keeps the CPU and drops the memory */}
              {running ? (
                <>
                  <span
                    className="text-text-muted w-10 shrink-0 text-right text-xs tabular-nums"
                    title={t('cpuOf', {
                      percent: share.format(guest.cpu / 100),
                      cores: guest.cores,
                    })}
                  >
                    {share.format(guest.cpu / 100)}
                  </span>
                  <span className="text-text-muted hidden w-28 shrink-0 text-right text-xs tabular-nums @sm:block">
                    {formatBytes(size, guest.max_mem, guest.mem)}
                  </span>
                </>
              ) : (
                <span className="text-text-muted shrink-0 text-xs">{state}</span>
              )}
            </li>
          )
        })}
      </ul>
    )
  }

  return (
    <div className="@container">
      <div className="space-y-4">
        {proxmox.version && (
          <p className="text-text-muted text-xs">{t('version', { version: proxmox.version })}</p>
        )}

        <dl className="grid grid-cols-2 gap-2 @lg:grid-cols-3">
          <Stat label={t('vms')} value={`${proxmox.vms.running} / ${proxmox.vms.total}`} />
          <Stat
            label={t('containers')}
            value={`${proxmox.containers.running} / ${proxmox.containers.total}`}
          />
          {several ? (
            <Stat label={t('nodes')} value={`${online.length} / ${proxmox.nodes.length}`} />
          ) : (
            proxmox.nodes[0] && (
              <Stat
                label={t('uptime')}
                value={proxmox.nodes[0].online ? uptime(proxmox.nodes[0].uptime) : t('offline')}
              />
            )
          )}
        </dl>

        {proxmox.nodes.map((node) => (
          <section key={node.name} className="min-w-0">
            <h4 className="mb-1.5 flex items-baseline gap-2 text-sm">
              <span
                className={`${node.online ? 'bg-success' : 'bg-error'} h-2 w-2 shrink-0 self-center rounded-full`}
                role="img"
                aria-label={node.online ? t('online') : t('offline')}
              />
              <span className="text-text-primary font-semibold">{node.name}</span>
              <span className="text-text-muted text-xs">
                {!node.online
                  ? t('offline')
                  : several
                    ? uptime(node.uptime)
                    : t('cores', { cores: node.cores })}
              </span>
            </h4>
            {node.online && (
              <div className="grid gap-3 @md:grid-cols-3">
                <Meter
                  label={t('cpu')}
                  text={
                    several
                      ? t('cpuOf', { percent: share.format(node.cpu / 100), cores: node.cores })
                      : share.format(node.cpu / 100)
                  }
                  percent={Math.min(100, node.cpu)}
                />
                <Meter
                  label={t('memory')}
                  text={formatBytes(size, node.max_mem, node.mem)}
                  percent={fullness(node.mem, node.max_mem)}
                />
                <Meter
                  label={t('disk')}
                  text={formatBytes(size, node.max_disk, node.disk)}
                  percent={fullness(node.disk, node.max_disk)}
                />
              </div>
            )}
          </section>
        ))}

        <div className="grid gap-4 @2xl:grid-cols-2">
          <Section title={t('vms')}>{guests('vm')}</Section>
          <Section title={t('containers')}>{guests('lxc')}</Section>
        </div>

        {proxmox.storages.length > 0 && (
          <Section title={t('storage')}>
            <div className="grid gap-x-6 gap-y-2 @2xl:grid-cols-2">
              {proxmox.storages.map((storage) => (
                <Meter
                  key={`${storage.node ?? ''}:${storage.name}`}
                  label={[
                    storage.name,
                    several && storage.node ? storage.node : '',
                    storage.shared ? t('shared') : '',
                    storage.active ? '' : t('inactive'),
                  ]
                    .filter(Boolean)
                    .join(' · ')}
                  text={storage.total > 0 ? formatBytes(size, storage.total, storage.used) : '–'}
                  percent={fullness(storage.used, storage.total)}
                />
              ))}
            </div>
          </Section>
        )}
      </div>
    </div>
  )
}
