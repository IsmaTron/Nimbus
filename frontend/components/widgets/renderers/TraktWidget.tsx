'use client'

import { useState, type ReactNode } from 'react'
import Image from 'next/image'
import { FilmIcon, TvIcon } from '@heroicons/react/24/outline'
import { useLocale, useTranslations } from 'next-intl'
import type { TraktPayload, TraktWidgetConfig } from '@/types'
import type { WidgetRendererProps } from '@/components/widgets/registry'
import { getApiUrl } from '@/lib/utils/api-url'

const SITE = 'https://trakt.tv'

// The parts of a report, in the order they are shown
export const TRAKT_PARTS = ['upcoming', 'history', 'watchlist', 'stats', 'trending'] as const
type Part = (typeof TRAKT_PARTS)[number]

// "3x01": the season and the episode, the short way
export function episodeCode(season: number, number: number): string {
  return `${season}x${String(number).padStart(2, '0')}`
}

// Where a title, or one of its episodes, lives on trakt.tv
export function traktLink(
  kind: 'movie' | 'show',
  slug: string,
  episode?: { season: number; number: number }
): string {
  const title = `${SITE}/${kind === 'movie' ? 'movies' : 'shows'}/${encodeURIComponent(slug)}`
  return episode ? `${title}/seasons/${episode.season}/episodes/${episode.number}` : title
}

// Minutes as whole days and hours: 164,000 minutes are 113 days and 21 hours
export function watchedTime(minutes: number): { days: number; hours: number } {
  const hours = Math.floor(Math.max(0, minutes) / 60)
  return { days: Math.floor(hours / 24), hours: hours % 24 }
}

function Stat({ label, value, hint }: { label: string; value: string; hint?: string }) {
  return (
    <div
      className="border-card-border bg-background/40 min-w-0 flex-[1_1_6.5rem] rounded-md border px-2.5 py-1.5"
      title={hint}
    >
      <dt className="text-text-muted truncate text-[11px]">{label}</dt>
      <dd className="text-text-primary truncate text-base font-semibold tabular-nums">{value}</dd>
    </div>
  )
}

// A section of lists takes a column of the row it is in and grows into the
// room left; a wide one takes two. A section of posters is as wide as its
// posters, so short ones share a row.
function Section({
  title,
  wide,
  gallery,
  children,
}: {
  title: string
  wide?: boolean
  gallery?: boolean
  children: ReactNode
}) {
  const shape = gallery
    ? 'max-w-full'
    : `border-card-border bg-background/40 rounded-md border px-3 py-2 ${wide ? 'flex-[2_1_34rem]' : 'flex-[1_1_17rem]'}`
  return (
    <section className={`min-w-0 ${shape}`}>
      <h4 className="text-text-muted mb-1.5 text-[11px] font-semibold tracking-wide uppercase">
        {title}
      </h4>
      {children}
    </section>
  )
}

// Where Nimbus serves the posters it keeps
export function traktPoster(file: string): string {
  return `${getApiUrl()}/trakt/posters/${encodeURIComponent(file)}`
}

// A title as its poster, with its name under it. Without a poster, or with
// one that does not load, the frame shows what kind of title it is.
function PosterCard({
  href,
  target,
  poster,
  kind,
  title,
  hint,
  corner,
  badge,
  caption,
  captionHint,
  kindLabel,
}: {
  href: string
  target: { target?: string; rel?: string }
  poster?: string
  kind: 'movie' | 'show'
  title: string
  hint: string
  corner?: string // over the top corner: a rank
  badge?: string // over the bottom corner: an episode
  caption?: string
  captionHint?: string
  kindLabel: string
}) {
  const [broken, setBroken] = useState(false)
  const Icon = kind === 'movie' ? FilmIcon : TvIcon
  return (
    <li className="w-[5.5rem] shrink-0">
      <a href={href} {...target} className="group block" title={hint}>
        <div className="border-card-border bg-background/60 group-hover:border-primary relative aspect-[2/3] overflow-hidden rounded-md border transition-colors">
          {poster && !broken ? (
            <Image
              src={traktPoster(poster)}
              alt=""
              width={208}
              height={312}
              className="h-full w-full object-cover"
              onError={() => setBroken(true)}
              unoptimized
            />
          ) : (
            <span
              className="text-text-muted flex h-full items-center justify-center"
              role="img"
              aria-label={kindLabel}
            >
              <Icon className="h-7 w-7" aria-hidden="true" />
            </span>
          )}
          {corner && (
            <span className="absolute top-1 left-1 rounded bg-black/70 px-1.5 text-[11px] font-semibold text-white tabular-nums">
              {corner}
            </span>
          )}
          {badge && (
            <span className="absolute right-1 bottom-1 rounded bg-black/70 px-1 text-[11px] font-medium text-white tabular-nums">
              {badge}
            </span>
          )}
        </div>
        <p className="text-text-primary group-hover:text-primary mt-1 truncate text-xs font-medium">
          {title}
        </p>
      </a>
      {caption && (
        <p className="text-text-muted truncate text-[11px] tabular-nums" title={captionHint}>
          {caption}
        </p>
      )}
    </li>
  )
}

// Personal fork (docs/PERSONAL.md): a public Trakt profile at a glance. The
// next episodes of the shows watched last, what was watched, the watchlist,
// the totals and what is trending, every title a link to its page on Trakt.
// As a gallery of posters, which Nimbus keeps its own copy of because Trakt
// does not let another site load them from its servers, or as lists of text.
export default function TraktWidget({
  config,
  snapshot,
  openInNewTab,
}: WidgetRendererProps<TraktWidgetConfig>) {
  const t = useTranslations('widgets.trakt')
  const locale = useLocale()
  const trakt = snapshot?.payload as TraktPayload | null | undefined
  if (!trakt) return null // WidgetCard shows loading and errors

  const whole = new Intl.NumberFormat(locale)
  const compact = new Intl.NumberFormat(locale, { notation: 'compact', maximumFractionDigits: 1 })
  const day = new Intl.DateTimeFormat(locale, { day: 'numeric', month: 'short' })
  const weekday = new Intl.DateTimeFormat(locale, {
    weekday: 'short',
    day: 'numeric',
    month: 'short',
  })
  const time = new Intl.DateTimeFormat(locale, { hour: '2-digit', minute: '2-digit' })
  const full = new Intl.DateTimeFormat(locale, { dateStyle: 'full', timeStyle: 'short' })
  const date = (value: string, format: Intl.DateTimeFormat) => {
    const parsed = new Date(value)
    return Number.isNaN(parsed.getTime()) ? value : format.format(parsed)
  }
  const target = openInNewTab ? { target: '_blank', rel: 'noopener noreferrer' } : {}
  const profile = `${SITE}/users/${encodeURIComponent(trakt.user)}`
  const gallery = !config.hide_posters

  const row = (item: {
    key: string | number
    href: string
    icon?: 'movie' | 'show'
    lead?: string
    title: string
    detail?: string
    aside: string
    asideHint?: string
    // For the gallery: the poster, what kind of title it is when there is
    // none, and what goes over its corner
    poster?: string
    kind: 'movie' | 'show'
    badge?: string
  }) =>
    gallery ? (
      <PosterCard
        key={item.key}
        href={item.href}
        target={target}
        poster={item.poster}
        kind={item.kind}
        kindLabel={t(item.kind)}
        title={item.title}
        hint={[item.title, item.detail].filter(Boolean).join(' · ')}
        corner={item.lead}
        badge={item.badge}
        caption={item.aside}
        captionHint={item.asideHint}
      />
    ) : (
      <li key={item.key} className="flex items-center gap-2 text-sm">
        {item.icon && (
          <span
            className="text-text-muted shrink-0"
            role="img"
            aria-label={t(item.icon === 'movie' ? 'movie' : 'show')}
          >
            {item.icon === 'movie' ? (
              <FilmIcon className="h-4 w-4" aria-hidden="true" />
            ) : (
              <TvIcon className="h-4 w-4" aria-hidden="true" />
            )}
          </span>
        )}
        {item.lead && (
          <span className="text-text-muted w-4 shrink-0 text-right text-xs tabular-nums">
            {item.lead}
          </span>
        )}
        <a
          href={item.href}
          {...target}
          className="group min-w-0 flex-1 truncate"
          title={[item.title, item.detail].filter(Boolean).join(' · ')}
        >
          <span className="text-text-primary group-hover:text-primary group-hover:underline">
            {item.title}
          </span>
          {item.detail && <span className="text-text-muted text-xs"> {item.detail}</span>}
        </a>
        <span className="text-text-muted shrink-0 text-xs tabular-nums" title={item.asideHint}>
          {item.aside}
        </span>
      </li>
    )
  const list = (rows: ReactNode[], empty: string) =>
    rows.length > 0 ? (
      <ul className={gallery ? 'flex gap-2 overflow-x-auto pb-1' : 'space-y-1'}>{rows}</ul>
    ) : (
      <p className="text-text-muted text-xs">{empty}</p>
    )

  const { stats } = trakt
  const watched = stats?.minutes ? watchedTime(stats.minutes) : null
  const beyond = trakt.watchlist ? trakt.watchlist_total - trakt.watchlist.length : 0
  const failed = TRAKT_PARTS.filter((part: Part) => trakt.failed?.includes(part)).map((part) =>
    t(`parts.${part}`)
  )

  return (
    <div className="space-y-4">
      <p className="text-text-muted flex flex-wrap items-baseline gap-x-2 text-xs">
        <a
          href={profile}
          {...target}
          className="text-text-primary hover:text-primary font-medium hover:underline"
          title={t('profile')}
        >
          {trakt.name || t('onTrakt', { user: trakt.user })}
        </a>
        {trakt.name && <span>{t('onTrakt', { user: trakt.user })}</span>}
        {trakt.vip && <span className="bg-primary/15 text-primary rounded px-1">VIP</span>}
      </p>

      {(stats || trakt.watchlist) && (
        <dl className="flex flex-wrap gap-2">
          {stats && (
            <>
              <Stat
                label={t('episodes')}
                value={whole.format(stats.episodes)}
                hint={t('playsHint')}
              />
              <Stat label={t('movies')} value={whole.format(stats.movies)} hint={t('playsHint')} />
              <Stat label={t('shows')} value={whole.format(stats.shows)} />
            </>
          )}
          {trakt.watchlist && (
            <Stat label={t('listed')} value={whole.format(trakt.watchlist_total)} />
          )}
          {watched && (
            <Stat
              label={t('time')}
              value={
                watched.days > 0
                  ? t('timeDays', { days: whole.format(watched.days), hours: watched.hours })
                  : t('timeHours', { hours: watched.hours })
              }
            />
          )}
        </dl>
      )}

      <div className={`flex flex-wrap ${gallery ? 'gap-x-6 gap-y-4' : 'gap-3'}`}>
        {trakt.upcoming && (
          <Section title={t('upcoming')} gallery={gallery}>
            {list(
              trakt.upcoming.map((episode, index) =>
                row({
                  key: index,
                  href: traktLink('show', episode.slug, episode),
                  title: episode.show,
                  kind: 'show',
                  poster: episode.poster,
                  badge: episodeCode(episode.season, episode.number),
                  detail: [episodeCode(episode.season, episode.number), episode.title]
                    .filter(Boolean)
                    .join(' · '),
                  // Under a poster there is no room for the day of the week
                  aside: `${date(episode.airs_at, gallery ? day : weekday)} · ${date(episode.airs_at, time)}`,
                  asideHint: date(episode.airs_at, full),
                })
              ),
              t('noUpcoming')
            )}
          </Section>
        )}

        {trakt.history && (
          <Section title={t('history')} gallery={gallery}>
            {list(
              trakt.history.map((play, index) =>
                row({
                  key: index,
                  href:
                    play.kind === 'movie'
                      ? traktLink('movie', play.slug)
                      : traktLink('show', play.slug, play),
                  icon: play.kind === 'movie' ? 'movie' : 'show',
                  kind: play.kind === 'movie' ? 'movie' : 'show',
                  poster: play.poster,
                  badge: play.kind === 'movie' ? undefined : episodeCode(play.season, play.number),
                  title: play.title,
                  detail:
                    play.kind === 'movie'
                      ? play.year
                        ? String(play.year)
                        : undefined
                      : [episodeCode(play.season, play.number), play.episode]
                          .filter(Boolean)
                          .join(' · '),
                  aside: date(play.watched_at, day),
                  asideHint: date(play.watched_at, full),
                })
              ),
              t('noHistory')
            )}
          </Section>
        )}

        {trakt.watchlist && (
          <Section title={t('watchlist')} gallery={gallery}>
            {list(
              trakt.watchlist.map((item, index) =>
                row({
                  key: index,
                  href: traktLink(item.kind, item.slug),
                  icon: item.kind,
                  kind: item.kind,
                  poster: item.poster,
                  title: item.title,
                  detail: item.year ? String(item.year) : undefined,
                  aside: date(item.listed_at, day),
                  asideHint: t('listedOn', { date: date(item.listed_at, full) }),
                })
              ),
              t('noWatchlist')
            )}
            {beyond > 0 && (
              <p className="mt-1.5 text-xs">
                <a
                  href={`${profile}/watchlist`}
                  {...target}
                  className="text-text-muted hover:text-primary hover:underline"
                >
                  {t('more', { count: beyond })}
                </a>
              </p>
            )}
          </Section>
        )}

        {trakt.trending && (
          <Section title={t('trending')} wide gallery={gallery}>
            <div
              className={
                gallery
                  ? 'flex flex-wrap gap-x-6 gap-y-3'
                  : 'grid grid-cols-[repeat(auto-fit,minmax(min(13rem,100%),1fr))] gap-x-6 gap-y-3'
              }
            >
              {(['shows', 'movies'] as const).map((kind) => (
                <div key={kind} className="max-w-full min-w-0">
                  <h5 className="text-text-muted mb-1 text-xs font-medium">
                    {t(kind === 'shows' ? 'trendingShows' : 'trendingMovies')}
                  </h5>
                  {list(
                    trakt.trending![kind].map((item, index) =>
                      row({
                        key: index,
                        href: traktLink(kind === 'shows' ? 'show' : 'movie', item.slug),
                        lead: String(index + 1),
                        kind: kind === 'shows' ? 'show' : 'movie',
                        poster: item.poster,
                        title: item.title,
                        detail: item.year ? String(item.year) : undefined,
                        aside: gallery
                          ? t('watching', { count: compact.format(item.watchers) })
                          : compact.format(item.watchers),
                        asideHint: t('watchers', { count: item.watchers }),
                      })
                    ),
                    t('noTrending')
                  )}
                </div>
              ))}
            </div>
          </Section>
        )}
      </div>

      {failed.length > 0 && (
        <p className="text-warning text-[11px]">{t('failed', { parts: failed.join(', ') })}</p>
      )}
    </div>
  )
}
