import { fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import '@testing-library/jest-dom'
import WidgetModal from '@/components/widgets/WidgetModal'
import WidgetRefreshField, { refreshPaces } from '@/components/personal/WidgetRefreshField'
import { api } from '@/lib/api'
import { backendTypes, makeWidget } from '../widgets/fixtures'

vi.mock('@/lib/api', () => ({
  api: {
    createWidget: vi.fn(),
    updateWidget: vi.fn(),
    getIntegrations: vi.fn(),
    getIntegrationKinds: vi.fn(),
  },
}))

const options = () =>
  within(screen.getByLabelText('Refresh every'))
    .getAllByRole('option')
    .map((option) => option.textContent)

describe('refreshPaces', () => {
  it('offers the paces the type allows, and the one the widget has', () => {
    expect(refreshPaces(300, 10)).toEqual([60, 300, 900, 3600, 21600, 86400])
    // Weather takes ten minutes at least
    expect(refreshPaces(900, 600)).toEqual([900, 3600, 21600, 86400])
    // A pace set over the API keeps its place
    expect(refreshPaces(1800, 300)).toEqual([300, 900, 1800, 3600, 21600, 86400])
    expect(refreshPaces(45, 10)).toEqual([45, 60, 300, 900, 3600, 21600, 86400])
  })
})

describe('WidgetRefreshField', () => {
  it('names the paces in words', () => {
    const onChange = vi.fn()
    render(<WidgetRefreshField current={45} min={10} value={null} onChange={onChange} />)
    expect(options()).toEqual([
      '45 seconds',
      '1 minute',
      '5 minutes',
      '15 minutes',
      '1 hour',
      '6 hours',
      'Once a day',
    ])
    expect(screen.getByLabelText('Refresh every')).toHaveValue('45')

    fireEvent.change(screen.getByLabelText('Refresh every'), { target: { value: '86400' } })
    expect(onChange).toHaveBeenCalledWith(86400)
  })
})

describe('WidgetModal refresh', () => {
  beforeEach(() => vi.clearAllMocks())

  it('leaves the pace out unless it was picked', async () => {
    vi.mocked(api.createWidget).mockResolvedValue({ data: makeWidget({ id: 'new' }) })
    const onSaved = vi.fn()
    const { unmount } = render(
      <WidgetModal types={backendTypes} onClose={() => {}} onSaved={onSaved} />
    )
    fireEvent.click(screen.getByText('Weather'))
    // The type's shortest pace bounds the list; without a default it shows the usual one
    expect(options()).toEqual(['5 minutes', '15 minutes', '1 hour', '6 hours', 'Once a day'])
    fireEvent.click(screen.getByText('Add Widget', { selector: 'button' }))
    await waitFor(() => expect(api.createWidget).toHaveBeenCalled())
    expect(vi.mocked(api.createWidget).mock.calls[0][0]).not.toHaveProperty('refresh_seconds')
    unmount()

    vi.clearAllMocks()
    vi.mocked(api.createWidget).mockResolvedValue({ data: makeWidget({ id: 'new' }) })
    render(<WidgetModal types={backendTypes} onClose={() => {}} onSaved={onSaved} />)
    fireEvent.click(screen.getByText('Weather'))
    fireEvent.change(screen.getByLabelText('Refresh every'), { target: { value: '86400' } })
    fireEvent.click(screen.getByText('Add Widget', { selector: 'button' }))
    await waitFor(() => expect(api.createWidget).toHaveBeenCalled())
    expect(vi.mocked(api.createWidget).mock.calls[0][0]).toMatchObject({
      type: 'weather',
      refresh_seconds: 86400,
    })
  })

  it("starts from the widget's pace when editing, and saves a new one", async () => {
    const widget = makeWidget({
      type: 'weather',
      config: { location: 'Madrid', units: 'metric' },
      refresh_seconds: 3600,
    })
    vi.mocked(api.updateWidget).mockResolvedValue({ data: widget })
    render(
      <WidgetModal types={backendTypes} widget={widget} onClose={() => {}} onSaved={() => {}} />
    )
    expect(screen.getByLabelText('Refresh every')).toHaveValue('3600')

    fireEvent.change(screen.getByLabelText('Refresh every'), { target: { value: '900' } })
    fireEvent.click(screen.getByText('Save Changes'))
    await waitFor(() => expect(api.updateWidget).toHaveBeenCalled())
    expect(vi.mocked(api.updateWidget).mock.calls[0][1]).toMatchObject({ refresh_seconds: 900 })
  })

  it('has no pace for a widget the server does not read', () => {
    render(<WidgetModal types={backendTypes} onClose={() => {}} onSaved={() => {}} />)
    fireEvent.click(screen.getByText('Note'))
    expect(screen.queryByLabelText('Refresh every')).not.toBeInTheDocument()
  })
})
