import { fireEvent, render, screen, within } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import '@testing-library/jest-dom'
import TraktWidget, {
  episodeCode,
  traktLink,
  watchedTime,
} from '@/components/widgets/renderers/TraktWidget'
import TraktForm from '@/components/widgets/forms/TraktForm'
import { getWidgetDefinition } from '@/components/widgets/registry'
import type { Snapshot, TraktPayload, TraktWidgetConfig } from '@/types'
import { makeWidget } from './fixtures'

const config: TraktWidgetConfig = {
  limit: 6,
  hide_upcoming: false,
  hide_history: false,
  hide_watchlist: false,
  hide_stats: false,
  hide_trending: false,
  hide_posters: false,
}
// The lists of text
const lists: TraktWidgetConfig = { ...config, hide_posters: true }

const report = (overrides: Partial<TraktPayload> = {}): TraktPayload => ({
  user: 'isma',
  name: 'Isma',
  vip: false,
  upcoming: [
    {
      show: 'Slow Horses',
      slug: 'slow-horses',
      season: 6,
      number: 2,
      airs_at: '2026-12-09T08:00:00Z',
    },
    {
      show: 'Severance',
      slug: 'severance',
      season: 3,
      number: 1,
      title: 'Hello, Ms. Cobel',
      airs_at: '2026-12-10T02:00:00Z',
    },
  ],
  history: [
    {
      kind: 'episode',
      title: 'Severance',
      year: 2022,
      slug: 'severance',
      season: 2,
      number: 10,
      episode: 'Cold Harbor',
      watched_at: '2026-12-07T21:30:00Z',
    },
    {
      kind: 'movie',
      title: 'Dune',
      year: 2021,
      slug: 'dune-2021',
      season: 0,
      number: 0,
      watched_at: '2026-12-06T22:00:00Z',
    },
  ],
  watchlist: [
    {
      kind: 'movie',
      title: 'Sinners',
      year: 2025,
      slug: 'sinners-2025',
      listed_at: '2026-12-02T10:00:00Z',
    },
    {
      kind: 'show',
      title: 'Shogun',
      year: 2024,
      slug: 'shogun-2024',
      listed_at: '2026-11-25T10:00:00Z',
    },
  ],
  watchlist_total: 15,
  stats: { movies: 120, episodes: 3400, shows: 85 },
  trending: {
    shows: [{ title: 'The Bear', year: 2022, slug: 'the-bear', watchers: 1300 }],
    movies: [{ title: 'Wicked', year: 2024, slug: 'wicked-2024', watchers: 1 }],
  },
  ...overrides,
})

const show = (payload: TraktPayload | null, openInNewTab = false, shown = lists) =>
  render(
    <TraktWidget
      widget={makeWidget({ type: 'trakt' })}
      config={shown}
      cardSize="2x2"
      openInNewTab={openInNewTab}
      snapshot={
        {
          source_kind: 'widget',
          source_id: 'w1',
          payload,
          fetched_at: '2026-12-08T09:00:00Z',
          stale: false,
        } as Snapshot
      }
    />
  )

const stat = (label: string) => screen.getByText(label, { selector: 'dt' }).parentElement!
const section = (title: string) => screen.getByRole('heading', { name: title }).closest('section')!
const row = (title: string, within_ = document.body) =>
  within(within_).getByText(title).closest('li')!

describe('Trakt helpers', () => {
  it('writes an episode the short way', () => {
    expect(episodeCode(3, 1)).toBe('3x01')
    expect(episodeCode(12, 104)).toBe('12x104')
    // Specials are season 0
    expect(episodeCode(0, 5)).toBe('0x05')
  })

  it('links a title and an episode to their pages on Trakt', () => {
    expect(traktLink('movie', 'dune-2021')).toBe('https://trakt.tv/movies/dune-2021')
    expect(traktLink('show', 'severance')).toBe('https://trakt.tv/shows/severance')
    expect(traktLink('show', 'severance', { season: 2, number: 10 })).toBe(
      'https://trakt.tv/shows/severance/seasons/2/episodes/10'
    )
    // A slug is one path segment, whatever is in it
    expect(traktLink('show', 'a/b?c')).toBe('https://trakt.tv/shows/a%2Fb%3Fc')
  })

  it('turns minutes into days and hours', () => {
    expect(watchedTime(164000)).toEqual({ days: 113, hours: 21 })
    expect(watchedTime(90)).toEqual({ days: 0, hours: 1 })
    expect(watchedTime(-5)).toEqual({ days: 0, hours: 0 })
  })
})

describe('TraktWidget', () => {
  it('shows the profile and its totals', () => {
    show(report())

    expect(screen.getByRole('link', { name: 'Isma' })).toHaveAttribute(
      'href',
      'https://trakt.tv/users/isma'
    )
    expect(screen.getByText('isma on Trakt')).toBeInTheDocument()
    expect(within(stat('Episodes watched')).getByText('3,400')).toBeInTheDocument()
    expect(within(stat('Movies watched')).getByText('120')).toBeInTheDocument()
    expect(within(stat('Shows')).getByText('85')).toBeInTheDocument()
    // The whole watchlist, not the rows listed
    expect(within(stat('On the watchlist')).getByText('15')).toBeInTheDocument()
    // The hours are Trakt VIP's
    expect(screen.queryByText('Time watched')).not.toBeInTheDocument()
    expect(screen.queryByText('VIP')).not.toBeInTheDocument()
  })

  it('lists the episodes to come with their date', () => {
    show(report())

    const coming = section('Coming up')
    const severance = row('Severance', coming)
    expect(severance).toHaveTextContent('Severance 3x01 · Hello, Ms. Cobel')
    // The hour is the viewer's, so it depends on where the test runs
    expect(severance).toHaveTextContent(/Thu, Dec 10 · \d\d:00 [AP]M$/)
    expect(within(severance).getByRole('link')).toHaveAttribute(
      'href',
      'https://trakt.tv/shows/severance/seasons/3/episodes/1'
    )
    // An episode without a title is its number
    expect(row('Slow Horses', coming)).toHaveTextContent(
      /^Slow Horses 6x02Wed, Dec 9 · \d\d:00 [AP]M$/
    )
  })

  it('lists what was watched and what is waiting', () => {
    show(report())

    const watched = section('Watched last')
    expect(row('Severance', watched)).toHaveTextContent('Severance 2x10 · Cold HarborDec 7')
    expect(within(row('Severance', watched)).getByRole('img', { name: 'Show' })).toBeInTheDocument()
    expect(row('Dune', watched)).toHaveTextContent('Dune 2021Dec 6')
    expect(within(row('Dune', watched)).getByRole('img', { name: 'Movie' })).toBeInTheDocument()
    expect(within(row('Dune', watched)).getByRole('link')).toHaveAttribute(
      'href',
      'https://trakt.tv/movies/dune-2021'
    )

    const waiting = section('Watchlist')
    expect(row('Sinners', waiting)).toHaveTextContent('Sinners 2025Dec 2')
    expect(within(row('Shogun', waiting)).getByRole('link')).toHaveAttribute(
      'href',
      'https://trakt.tv/shows/shogun-2024'
    )
    // The rest of the watchlist is a link away
    expect(within(waiting).getByRole('link', { name: 'and 13 more' })).toHaveAttribute(
      'href',
      'https://trakt.tv/users/isma/watchlist'
    )
  })

  it('ranks what is trending', () => {
    show(report())

    const trending = section('Trending on Trakt')
    const list = (title: string) =>
      within(trending).getByRole('heading', { name: title }).parentElement!
    const bear = row('The Bear', list('Shows'))
    expect(bear).toHaveTextContent('1The Bear 20221.3K')
    expect(within(bear).getByTitle('1,300 people watching now')).toBeInTheDocument()
    const wicked = row('Wicked', list('Movies'))
    expect(within(wicked).getByTitle('1 person watching now')).toBeInTheDocument()
    expect(within(wicked).getByRole('link')).toHaveAttribute(
      'href',
      'https://trakt.tv/movies/wicked-2024'
    )
  })

  it('opens the links in a new tab when the dashboard does', () => {
    show(report(), true)
    for (const link of screen.getAllByRole('link')) {
      expect(link).toHaveAttribute('target', '_blank')
      expect(link).toHaveAttribute('rel', 'noopener noreferrer')
    }
  })

  it('keeps the same tab otherwise', () => {
    show(report())
    expect(screen.getByRole('link', { name: 'Isma' })).not.toHaveAttribute('target')
  })

  it('shows the hours of a VIP account', () => {
    show(report({ vip: true, stats: { movies: 120, episodes: 3400, shows: 85, minutes: 164000 } }))
    expect(within(stat('Time watched')).getByText('113 d 21 h')).toBeInTheDocument()
    expect(screen.getByText('VIP')).toBeInTheDocument()
  })

  it('leaves out the parts that were hidden and names the ones that failed', () => {
    show(
      report({
        name: '',
        upcoming: null,
        stats: null,
        trending: null,
        watchlist: null,
        failed: ['trending', 'upcoming'],
      })
    )

    // Without a name the profile goes by its username, once
    expect(screen.getByRole('link', { name: 'isma on Trakt' })).toBeInTheDocument()
    expect(screen.getAllByText(/isma/)).toHaveLength(1)
    expect(screen.queryByRole('heading', { name: 'Coming up' })).not.toBeInTheDocument()
    expect(screen.queryByRole('heading', { name: 'Trending on Trakt' })).not.toBeInTheDocument()
    expect(screen.queryByRole('heading', { name: 'Watchlist' })).not.toBeInTheDocument()
    expect(screen.queryByText('Episodes watched')).not.toBeInTheDocument()
    expect(screen.queryByText('On the watchlist')).not.toBeInTheDocument()
    expect(screen.getByRole('heading', { name: 'Watched last' })).toBeInTheDocument()
    // In the order of the widget, whatever order they failed in
    expect(screen.getByText('Could not read: upcoming episodes, trends')).toHaveClass(
      'text-warning'
    )
  })

  it('says so when a list is empty', () => {
    show(
      report({
        upcoming: [],
        history: [],
        watchlist: [],
        watchlist_total: 0,
        trending: { shows: [], movies: [] },
      })
    )

    expect(section('Coming up')).toHaveTextContent('Nothing scheduled for the shows watched.')
    expect(section('Watched last')).toHaveTextContent('Nothing watched yet.')
    expect(section('Watchlist')).toHaveTextContent('The watchlist is empty.')
    expect(section('Trending on Trakt')).toHaveTextContent(
      'ShowsNothing to show.MoviesNothing to show.'
    )
    expect(screen.queryByText(/more$/)).not.toBeInTheDocument()
    expect(screen.queryByText(/Could not read/)).not.toBeInTheDocument()
  })

  it('shows every title as its poster when posters are on', () => {
    const base = report()
    show(
      report({
        upcoming: [{ ...base.upcoming![1], poster: 'show-1.webp' }],
        history: [
          { ...base.history![0], poster: 'show-1.webp' },
          { ...base.history![1], poster: 'movie-7.jpg' },
        ],
        trending: {
          shows: [{ ...base.trending!.shows[0], poster: 'show-91.webp' }],
          movies: base.trending!.movies,
        },
      }),
      false,
      config
    )

    // The poster comes from Nimbus, never from Trakt
    const coming = row('Severance', section('Coming up'))
    const poster = coming.querySelector('img')!
    expect(poster.getAttribute('src')).toMatch(/\/trakt\/posters\/show-1\.webp$/)
    expect(poster.getAttribute('src')).not.toContain('trakt.tv')
    expect(within(coming).getByRole('link')).toHaveAttribute(
      'href',
      'https://trakt.tv/shows/severance/seasons/3/episodes/1'
    )
    // The episode over the poster, the date under it
    expect(coming).toHaveTextContent(/^3x01Severance.*Dec 10 · \d\d:00 [AP]M$/)
    expect(within(coming).getByRole('link')).toHaveAttribute(
      'title',
      'Severance · 3x01 · Hello, Ms. Cobel'
    )

    const watched = section('Watched last')
    expect(row('Dune', watched).querySelector('img')!.getAttribute('src')).toMatch(
      /\/trakt\/posters\/movie-7\.jpg$/
    )
    expect(row('Dune', watched)).toHaveTextContent(/^DuneDec 6$/)
    expect(row('Severance', watched)).toHaveTextContent(/^2x10SeveranceDec 7$/)

    // A title without a poster keeps its frame, with what it is
    const waiting = section('Watchlist')
    expect(row('Sinners', waiting).querySelector('img')).toBeNull()
    expect(within(row('Sinners', waiting)).getByRole('img', { name: 'Movie' })).toBeInTheDocument()
    expect(within(row('Shogun', waiting)).getByRole('img', { name: 'Show' })).toBeInTheDocument()
    expect(within(waiting).getByRole('link', { name: 'and 13 more' })).toBeInTheDocument()

    // What is trending keeps its rank and how many are watching
    const trending = section('Trending on Trakt')
    expect(row('The Bear', trending)).toHaveTextContent(/^1The Bear1\.3K watching$/)
    expect(
      within(row('The Bear', trending)).getByTitle('1,300 people watching now')
    ).toBeInTheDocument()
    expect(row('Wicked', trending).querySelector('img')).toBeNull()
    // The totals stay
    expect(within(stat('Episodes watched')).getByText('3,400')).toBeInTheDocument()
  })

  it('falls back to the frame when a poster does not load', () => {
    const base = report()
    show(report({ history: [{ ...base.history![1], poster: 'movie-7.jpg' }] }), false, config)

    const dune = row('Dune', section('Watched last'))
    fireEvent.error(dune.querySelector('img')!)
    expect(dune.querySelector('img')).toBeNull()
    expect(within(dune).getByRole('img', { name: 'Movie' })).toBeInTheDocument()
  })

  it('says so when a list of the gallery is empty', () => {
    show(report({ upcoming: [], watchlist: [], watchlist_total: 0 }), false, config)
    expect(section('Coming up')).toHaveTextContent('Nothing scheduled for the shows watched.')
    expect(section('Watchlist')).toHaveTextContent('The watchlist is empty.')
  })

  it('renders nothing before the first report', () => {
    const { container } = show(null)
    expect(container).toBeEmptyDOMElement()
  })

  it('is registered as a polled widget that shows every part', () => {
    const definition = getWidgetDefinition('trakt')!
    expect(definition.polled).toBe(true)
    expect(definition.defaultConfig).toEqual(config)
  })
})

describe('TraktForm', () => {
  it('sets the length of the lists and hides a part', () => {
    const onChange = vi.fn()
    render(<TraktForm config={config} onChange={onChange} />)

    fireEvent.change(screen.getByLabelText('Length of the lists'), { target: { value: '10' } })
    expect(onChange).toHaveBeenLastCalledWith({ ...config, limit: 10 })
    fireEvent.click(screen.getByRole('switch', { name: /Trending/ }))
    expect(onChange).toHaveBeenLastCalledWith({ ...config, hide_trending: true })
    fireEvent.click(screen.getByRole('switch', { name: /Posters/ }))
    expect(onChange).toHaveBeenLastCalledWith({ ...config, hide_posters: true })
    expect(screen.getByText(/It only reads/)).toBeInTheDocument()
  })

  it('keeps a length that is not in the list', () => {
    render(<TraktForm config={{ ...config, limit: 12 }} onChange={vi.fn()} />)
    expect(screen.getByLabelText('Length of the lists')).toHaveValue('12')
    expect(screen.getAllByRole('option').map((option) => option.textContent)).toEqual([
      '4 rows',
      '6 rows',
      '8 rows',
      '10 rows',
      '12 rows',
      '15 rows',
    ])
  })

  it('does not let the last part be hidden', () => {
    const onChange = vi.fn()
    const only: TraktWidgetConfig = {
      ...config,
      hide_upcoming: true,
      hide_watchlist: true,
      hide_stats: true,
      hide_trending: true,
    }
    render(<TraktForm config={only} onChange={onChange} />)

    expect(screen.getByRole('switch', { name: /Watched last/ })).toBeDisabled()
    // The hidden ones can come back
    const totals = screen.getByRole('switch', { name: /Totals/ })
    expect(totals).not.toBeDisabled()
    fireEvent.click(totals)
    expect(onChange).toHaveBeenLastCalledWith({ ...only, hide_stats: false })
  })
})
