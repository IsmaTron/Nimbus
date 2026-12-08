import { fireEvent, render, screen, within } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import '@testing-library/jest-dom'
import ClaudeUsageWidget, {
  claudeLimitValue,
  claudeModelName,
  claudeTokenTotal,
} from '@/components/widgets/renderers/ClaudeUsageWidget'
import ClaudeUsageForm from '@/components/widgets/forms/ClaudeUsageForm'
import { getWidgetDefinition } from '@/components/widgets/registry'
import type { ClaudeUsagePayload, ClaudeUsageWidgetConfig, Snapshot } from '@/types'
import { makeWidget } from './fixtures'

const config: ClaudeUsageWidgetConfig = {
  days: 7,
  hide_keys: false,
  hide_limits: false,
  hide_code: false,
}

const none = { input: 0, output: 0, cache_read: 0, cache_write: 0 }

const report = (overrides: Partial<ClaudeUsagePayload> = {}): ClaudeUsagePayload => ({
  organization: 'Homelab',
  days: 7,
  until: '2026-12-07',
  daily: [
    ...['2026-12-01', '2026-12-02', '2026-12-03', '2026-12-04', '2026-12-05'].map((date) => ({
      date,
      cost: 0,
      ...none,
    })),
    { date: '2026-12-06', cost: 1.5, input: 1000, output: 500, cache_read: 4000, cache_write: 500 },
    { date: '2026-12-07', cost: 6.5, input: 2000, output: 2000, cache_read: 0, cache_write: 0 },
  ],
  totals: {
    cost: 8,
    other_cost: 0.03,
    web_searches: 4,
    input: 3000,
    output: 2500,
    cache_read: 4000,
    cache_write: 500,
  },
  models: [
    { model: 'claude-opus-5-5', cost: 4.5, input: 300, output: 700, cache_read: 0, cache_write: 0 },
    {
      model: 'claude-sonnet-5-5-20260101',
      cost: 3.5,
      input: 2700,
      output: 1800,
      cache_read: 4000,
      cache_write: 500,
    },
  ],
  keys: [
    { name: 'n8n', status: 'active', tokens: 9000 },
    { name: '', status: 'deleted', tokens: 600 },
    { name: '', tokens: 400, console: true },
    { name: 'Vieja', status: 'inactive', tokens: 0 },
  ],
  limits: [
    {
      name: 'Claude Sonnet 5.x',
      kind: 'model_group',
      limits: {
        requests_per_minute: 4000,
        input_tokens_per_minute: 2000000,
        output_tokens_per_minute: 400000,
      },
    },
    { name: 'files', kind: 'files', limits: { storage_bytes: 100 } },
  ],
  code: {
    days: 7,
    sessions: 3,
    lines_added: 1250,
    lines_removed: 30,
    commits: 4,
    pull_requests: 1,
    cost: 1.2,
  },
  ...overrides,
})

const snapshot = (payload: ClaudeUsagePayload | null): Snapshot =>
  ({
    source_kind: 'widget',
    source_id: 'w1',
    payload,
    fetched_at: '2026-12-08T09:00:00Z',
    stale: false,
  }) as Snapshot

const show = (payload: ClaudeUsagePayload | null) =>
  render(
    <ClaudeUsageWidget
      widget={makeWidget({ type: 'claude_usage' })}
      config={config}
      cardSize="2x2"
      openInNewTab={false}
      snapshot={snapshot(payload)}
    />
  )

// The figure under a stat's label
const stat = (label: string) => screen.getByText(label, { selector: 'dt' }).parentElement!

describe('claudeModelName', () => {
  it('reads a model ID as family and version', () => {
    expect(claudeModelName('claude-sonnet-5-5')).toBe('Sonnet 5.5')
    expect(claudeModelName('claude-opus-5-5-20260101')).toBe('Opus 5.5')
    expect(claudeModelName('claude-3-5-haiku-20241022')).toBe('Haiku 3.5')
    expect(claudeModelName('claude-fable-5-2')).toBe('Fable 5.2')
    // Anything else stays as it came
    expect(claudeModelName('gpt')).toBe('Gpt')
    expect(claudeModelName('')).toBe('')
  })

  it('sums the four kinds of tokens', () => {
    expect(claudeTokenTotal({ input: 1, output: 2, cache_read: 3, cache_write: 4 })).toBe(10)
  })
})

describe('ClaudeUsageWidget', () => {
  it('shows spend, tokens and the days of the report', () => {
    show(report())

    expect(screen.getByText('Homelab')).toBeInTheDocument()
    expect(screen.getByText('7 days up to Dec 7')).toBeInTheDocument()
    expect(within(stat('Spend')).getByText('$8.00')).toBeInTheDocument()
    expect(within(stat('Last day')).getByText('$6.50')).toBeInTheDocument()
    expect(within(stat('Last day')).getByText('Dec 7')).toBeInTheDocument()
    expect(within(stat('Daily average')).getByText('$1.14')).toBeInTheDocument()
    expect(within(stat('Tokens')).getByText('10K')).toBeInTheDocument()
    expect(within(stat('Tokens')).getByText('7.5K in · 2.5K out')).toBeInTheDocument()

    // One bar a day, each with what it stands for
    const chart = screen.getByRole('img', { name: 'Spend per day over the last 7 days' })
    expect(chart.querySelectorAll('title')).toHaveLength(7)
    expect(chart).toHaveTextContent('Dec 7: $6.50, 4K tokens')
    expect(chart).toHaveTextContent('Dec 1: $0.00, 0 tokens')
  })

  it('lists models, keys, limits and Claude Code', () => {
    show(report())

    const models = screen.getByText('By model').parentElement!
    expect(within(models).getByText('Opus 5.5')).toHaveAttribute('title', 'claude-opus-5-5')
    expect(within(models).getByText('Sonnet 5.5')).toBeInTheDocument()
    expect(within(models).getByText('$4.50')).toBeInTheDocument()

    const kinds = screen.getByText('Tokens by kind').parentElement!
    expect(within(kinds).getByText('Cache reads').parentElement).toHaveTextContent('4K')

    const keys = screen.getByText('API keys').parentElement!
    expect(within(keys).getByText('n8n').parentElement).toHaveTextContent('9K')
    expect(within(keys).getByText('Deleted keys')).toBeInTheDocument()
    expect(within(keys).getByText('Console (no key)')).toBeInTheDocument()
    expect(within(keys).getByText('Vieja')).toHaveTextContent('inactive')

    // Only groups with the limiters of the table get a row
    const limits = screen.getByRole('table')
    expect(within(limits).getByText('Claude Sonnet 5.x').closest('tr')).toHaveTextContent(
      'Claude Sonnet 5.x4K2M400K'
    )
    expect(within(limits).queryByText('files')).not.toBeInTheDocument()

    const code = screen.getByText('Claude Code, last 7 days').parentElement!
    expect(within(code).getByText('Lines added').parentElement).toHaveTextContent('+1,250')
    expect(within(code).getByText('Estimated cost').parentElement).toHaveTextContent('$1.20')

    expect(
      screen.getByText('$0.03 of the spend is tools: web search and code execution.')
    ).toBeInTheDocument()
    expect(screen.getByText('Web searches: 4')).toBeInTheDocument()
    expect(screen.getByText(/Pro and Max plans are not part of it/)).toBeInTheDocument()
  })

  it('shows the limits of the models in use first, and all on request', () => {
    const family = (name: string, models: string[], input: Record<string, number>) => ({
      name,
      kind: 'model_group',
      models,
      limits: { requests_per_minute: 13000, output_tokens_per_minute: 800000, ...input },
    })
    show(
      report({
        limits: [
          // The newer models count input tokens "cache aware"
          family('Claude Opus 5.5', ['claude-opus-5-5', 'claude-opus-5-5-20260101'], {
            input_tokens_per_minute_cache_aware: 10000000,
          }),
          family('Claude Haiku 4.x', ['claude-haiku-4-5'], { input_tokens_per_minute: 4000000 }),
          family('Claude Fable 5', ['claude-fable-5'], {}),
          { name: 'batch', kind: 'batch', limits: { requests_per_minute: 4000 } },
        ],
      })
    )

    // Only Opus 5.5 was used (the report's models); Sonnet has no group here
    const table = screen.getByRole('table')
    expect(within(table).getAllByRole('row')).toHaveLength(2)
    expect(within(table).getByText('Claude Opus 5.5').closest('tr')).toHaveTextContent(
      'Claude Opus 5.513K10M800K'
    )

    fireEvent.click(screen.getByRole('button', { name: 'Show all 4 groups' }))
    expect(within(table).getAllByRole('row')).toHaveLength(5)
    expect(within(table).getByText('Claude Haiku 4.x').closest('tr')).toHaveTextContent('13K4M800K')
    expect(within(table).getByText('Claude Fable 5').closest('tr')).toHaveTextContent('13K–800K')
    expect(within(table).getByText('batch').closest('tr')).toHaveTextContent('4K––')

    fireEvent.click(screen.getByRole('button', { name: 'Only the models in use' }))
    expect(within(table).getAllByRole('row')).toHaveLength(2)
  })

  it('shows every limit when none is of a model in use', () => {
    show(report())
    // The fixture's only family names no models
    expect(within(screen.getByRole('table')).getAllByRole('row')).toHaveLength(2)
    expect(screen.queryByRole('button', { name: /Show all/ })).not.toBeInTheDocument()
  })

  it('reads the first limiter a group has', () => {
    const limit = { name: 'x', kind: 'model_group', limits: { b: 2, c: 3 } }
    expect(claudeLimitValue(limit, ['a', 'b', 'c'])).toBe(2)
    expect(claudeLimitValue(limit, ['a'])).toBeUndefined()
  })

  it('leaves out what is hidden and names what failed', () => {
    show(report({ keys: null, limits: null, code: null, failed: ['limits', 'code'] }))

    expect(screen.queryByText('API keys')).not.toBeInTheDocument()
    expect(screen.queryByRole('table')).not.toBeInTheDocument()
    expect(screen.queryByText(/Claude Code, last/)).not.toBeInTheDocument()
    expect(
      screen.getByText('Could not read: Rate limits per minute, Claude Code')
    ).toBeInTheDocument()
  })

  it('charts tokens when the use cost nothing', () => {
    const free = report()
    free.daily = free.daily.map((day) => ({ ...day, cost: 0 }))
    free.totals = { ...free.totals, cost: 0, other_cost: 0 }
    free.models = free.models.map((model) => ({ ...model, cost: 0 }))
    show(free)

    expect(
      screen.getByRole('img', { name: 'Tokens per day over the last 7 days' })
    ).toBeInTheDocument()
    expect(within(stat('Spend')).getByText('$0.00')).toBeInTheDocument()
  })

  it('says so when there was no use at all', () => {
    show(
      report({
        daily: report().daily.map((day) => ({ ...day, cost: 0, ...none })),
        totals: { cost: 0, other_cost: 0, web_searches: 0, ...none },
        models: [],
        keys: [],
        code: null,
      })
    )

    expect(screen.getByText('No API usage in these 7 days.')).toBeInTheDocument()
    expect(screen.queryByRole('img')).not.toBeInTheDocument()
    expect(screen.queryByText('By model')).not.toBeInTheDocument()
  })

  it('renders nothing before the first report', () => {
    const { container } = show(null)
    expect(container).toBeEmptyDOMElement()
  })

  it('is registered as a polled widget with every extra shown', () => {
    const definition = getWidgetDefinition('claude_usage')!
    expect(definition.polled).toBe(true)
    expect(definition.defaultConfig).toEqual({
      days: 30,
      hide_keys: false,
      hide_limits: false,
      hide_code: false,
    })
  })
})

describe('ClaudeUsageForm', () => {
  it('sets the period and hides the extras', () => {
    const onChange = vi.fn()
    render(<ClaudeUsageForm config={config} onChange={onChange} />)

    fireEvent.change(screen.getByLabelText('Period'), { target: { value: '30' } })
    expect(onChange).toHaveBeenLastCalledWith({ ...config, days: 30 })

    fireEvent.click(screen.getByRole('switch', { name: /API keys/ }))
    expect(onChange).toHaveBeenLastCalledWith({ ...config, hide_keys: true })
    fireEvent.click(screen.getByRole('switch', { name: /Rate limits/ }))
    expect(onChange).toHaveBeenLastCalledWith({ ...config, hide_limits: true })
    fireEvent.click(screen.getByRole('switch', { name: /Claude Code/ }))
    expect(onChange).toHaveBeenLastCalledWith({ ...config, hide_code: true })

    expect(screen.getByText(/It refreshes once a day/)).toBeInTheDocument()
  })

  it('keeps a period that is not one of its own', () => {
    render(<ClaudeUsageForm config={{ ...config, days: 21 }} onChange={() => {}} />)
    const options = within(screen.getByLabelText('Period'))
      .getAllByRole('option')
      .map((option) => option.textContent)
    expect(options).toEqual([
      'The last 7 days',
      'The last 14 days',
      'The last 21 days',
      'The last 30 days',
    ])
  })
})
