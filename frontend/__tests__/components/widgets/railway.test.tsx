import { fireEvent, render, screen, within } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import '@testing-library/jest-dom'
import RailwayWidget, { railwayStatus } from '@/components/widgets/renderers/RailwayWidget'
import RailwayForm from '@/components/widgets/forms/RailwayForm'
import { getWidgetDefinition } from '@/components/widgets/registry'
import type { RailwayPayload, Snapshot } from '@/types'
import { makeWidget } from './fixtures'

const report = (overrides: Partial<RailwayPayload> = {}): RailwayPayload => ({
  workspace: "ismatron's Projects",
  services: 5,
  failed: 1,
  last_deploy: '2026-12-07T08:00:00Z',
  projects: [
    {
      name: 'N8N_Proyect',
      cost: 5,
      services: [
        { name: 'n8n', status: 'success', deployed_at: '2026-12-05T10:00:00Z', cost: 3 },
        { name: 'Postgres', status: 'sleeping', deployed_at: '2026-11-01T12:00:00Z', cost: 2 },
      ],
    },
    {
      name: 'Fed_Web',
      cost: 0.5,
      services: [
        { name: 'web', status: 'crashed', deployed_at: '2026-12-07T08:00:00Z', cost: 0.5 },
        { name: 'cron', status: '', cost: 0 },
        { name: 'worker', status: 'needs_approval', deployed_at: '2026-12-06T08:00:00Z', cost: 0 },
      ],
    },
    { name: '', cost: 0.25, deleted: true, services: [] },
  ],
  usage: {
    start: '2026-11-20T12:00:00Z',
    end: '2026-12-20T12:00:00Z',
    current: 6.5,
    estimated: 9.5,
    soft_limit: 10,
    hard_limit: null,
    over_limit: false,
    breakdown: { cpu: 1.5, memory: 3, egress: 0.5, volume: 1, backup: 0 },
  },
  ...overrides,
})

const show = (payload: RailwayPayload | null) =>
  render(
    <RailwayWidget
      widget={makeWidget({ type: 'railway' })}
      config={{ hide_usage: false }}
      cardSize="2x2"
      openInNewTab={false}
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
const project = (name: string) => screen.getByText(name).closest('section')!
const row = (name: string) => screen.getByText(name).closest('li')!

describe('railwayStatus', () => {
  it('reads Railway statuses by what they mean', () => {
    expect(railwayStatus('success')).toEqual({ label: 'success', tone: 'ok' })
    expect(railwayStatus('crashed').tone).toBe('bad')
    expect(railwayStatus('failed').tone).toBe('bad')
    expect(railwayStatus('deploying').tone).toBe('busy')
    expect(railwayStatus('waiting').label).toBe('queued')
    expect(railwayStatus('removing').label).toBe('removed')
    expect(railwayStatus('')).toEqual({ label: 'none', tone: 'idle' })
    // A status Railway adds later is shown, not hidden
    expect(railwayStatus('hibernating')).toEqual({ label: 'unknown', tone: 'idle' })
  })
})

describe('RailwayWidget', () => {
  it('shows the cost of the period and the state of the workspace', () => {
    show(report())

    expect(screen.getByText("ismatron's Projects")).toBeInTheDocument()
    expect(screen.getByText('Nov 20 to Dec 20')).toBeInTheDocument()
    expect(within(stat('Spent so far')).getByText('$6.50')).toBeInTheDocument()
    expect(within(stat('Estimated bill')).getByText('$9.50')).toBeInTheDocument()
    expect(within(stat('Services')).getByText('5')).toBeInTheDocument()
    // A failure is the figure to look at
    expect(within(stat('Failed')).getByText('1')).toHaveClass('text-error')
    expect(screen.getByText('Usage limit: alert at $10.00')).toBeInTheDocument()

    // Only the resources that cost something are in the legend
    const breakdown = screen.getByText('Cost by resource').parentElement!
    expect(within(breakdown).getByText('Memory').parentElement).toHaveTextContent('$3.00')
    expect(within(breakdown).queryByText('Backups')).not.toBeInTheDocument()
    expect(screen.getByText(/metered usage at list prices/)).toBeInTheDocument()
  })

  it('lists every project with its services and their latest deployment', () => {
    show(report())

    expect(project('N8N_Proyect')).toHaveTextContent('$5.00')
    expect(row('n8n')).toHaveTextContent('n8nActive · Dec 5$3.00')
    expect(within(row('n8n')).getByRole('img', { name: 'Active' })).toHaveClass('bg-success')
    expect(row('Postgres')).toHaveTextContent('Sleeping · Nov 1')

    expect(row('web')).toHaveTextContent('Crashed · Dec 7')
    expect(within(row('web')).getByRole('img', { name: 'Crashed' })).toHaveClass('bg-error')
    expect(within(row('web')).getByText(/Crashed/)).toHaveClass('text-error')
    expect(row('cron')).toHaveTextContent('cronNever deployed$0.00')
    expect(within(row('worker')).getByRole('img', { name: 'Needs approval' })).toHaveClass(
      'bg-warning'
    )

    // Projects that are gone still cost in the period
    expect(project('Deleted projects')).toHaveTextContent('$0.25')
  })

  it('works without the cost', () => {
    const plain = report({ usage: null, unread: ['usage'] })
    plain.projects = plain.projects.filter((p) => !p.deleted)
    show(plain)

    expect(within(stat('Projects')).getByText('2')).toBeInTheDocument()
    expect(within(stat('Last deploy')).getByText('Dec 7')).toBeInTheDocument()
    expect(screen.queryByText('Spent so far')).not.toBeInTheDocument()
    expect(screen.queryByText('Cost by resource')).not.toBeInTheDocument()
    expect(row('n8n')).toHaveTextContent('n8nActive · Dec 5')
    expect(row('n8n')).not.toHaveTextContent('$')
    expect(
      screen.getByText('The cost could not be read: the token may not see billing.')
    ).toBeInTheDocument()
    expect(screen.queryByText(/list prices/)).not.toBeInTheDocument()
  })

  it('warns over the limit and says when there is no forecast', () => {
    const usage = { ...report().usage!, estimated: null, hard_limit: 20, over_limit: true }
    show(report({ usage }))

    expect(within(stat('Estimated bill')).getByText('–')).toBeInTheDocument()
    expect(screen.getByText(/alert at \$10.00, stop at \$20.00/)).toBeInTheDocument()
    expect(screen.getByText('Over the usage limit.')).toHaveClass('text-error')
  })

  it('says so when the workspace is empty', () => {
    show(report({ projects: [], services: 0, failed: 0, last_deploy: '', usage: null }))

    expect(screen.getByText('This workspace has no projects.')).toBeInTheDocument()
    expect(within(stat('Last deploy')).getByText('Never')).toBeInTheDocument()
    expect(within(stat('Failed')).getByText('0')).not.toHaveClass('text-error')
  })

  it('renders nothing before the first report', () => {
    const { container } = show(null)
    expect(container).toBeEmptyDOMElement()
  })

  it('is registered as a polled widget that shows the cost', () => {
    const definition = getWidgetDefinition('railway')!
    expect(definition.polled).toBe(true)
    expect(definition.defaultConfig).toEqual({ hide_usage: false })
  })
})

describe('RailwayForm', () => {
  it('turns the cost off', () => {
    const onChange = vi.fn()
    render(<RailwayForm config={{ hide_usage: false }} onChange={onChange} />)
    fireEvent.click(screen.getByRole('switch', { name: /Cost of the period/ }))
    expect(onChange).toHaveBeenLastCalledWith({ hide_usage: true })
    expect(screen.getByText(/It only reads/)).toBeInTheDocument()
  })
})
