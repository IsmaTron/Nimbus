import { fireEvent, render, screen, within } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'
import '@testing-library/jest-dom'
import ProxmoxWidget, {
  byteUnit,
  formatBytes,
  fullness,
} from '@/components/widgets/renderers/ProxmoxWidget'
import ProxmoxForm from '@/components/widgets/forms/ProxmoxForm'
import { getWidgetDefinition } from '@/components/widgets/registry'
import type { ProxmoxGuest, ProxmoxPayload, Snapshot } from '@/types'
import { makeWidget } from './fixtures'

const G = 1024 ** 3

const guest = (overrides: Partial<ProxmoxGuest>): ProxmoxGuest => ({
  id: 100,
  name: 'dev',
  kind: 'vm',
  node: 'pve',
  status: 'running',
  cpu: 0,
  cores: 2,
  mem: 0,
  max_mem: 0,
  uptime: 0,
  ...overrides,
})

const report = (overrides: Partial<ProxmoxPayload> = {}): ProxmoxPayload => ({
  version: '8.4.1',
  nodes: [
    {
      name: 'pve',
      online: true,
      cpu: 12.3,
      cores: 16,
      mem: 16 * G,
      max_mem: 64 * G,
      disk: 76 * G,
      max_disk: 100 * G,
      uptime: 12 * 86400 + 4 * 3600,
    },
  ],
  guests: [
    guest({
      id: 100,
      name: 'desarrollo',
      cpu: 50,
      cores: 8,
      mem: 8 * G,
      max_mem: 16 * G,
      tags: ['gpu'],
      lock: 'backup',
    }),
    guest({
      id: 110,
      name: 'step-ca',
      kind: 'lxc',
      cpu: 0.4,
      mem: 100 * 1024 ** 2,
      max_mem: G / 2,
    }),
    guest({ id: 115, name: 'tailscale', kind: 'lxc', status: 'paused' }),
    guest({ id: 116, name: 'viejo', kind: 'lxc', status: 'stopped' }),
    guest({ id: 130, name: 'bazzite', status: 'stopped' }),
  ],
  storages: [
    { name: 'local-lvm', node: 'pve', type: 'lvmthin', active: true, used: 50 * G, total: 200 * G },
    {
      name: 'nas',
      type: 'nfs',
      shared: true,
      active: true,
      used: 3.8 * 1024 * G,
      total: 4 * 1024 * G,
    },
    { name: 'copias', node: 'pve', active: false, used: 0, total: 0 },
  ],
  vms: { running: 1, total: 2 },
  containers: { running: 1, total: 3 },
  ...overrides,
})

const show = (payload: ProxmoxPayload | null) =>
  render(
    <ProxmoxWidget
      widget={makeWidget({ type: 'proxmox' })}
      config={{ hide_stopped: false, hide_storage: false }}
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
const row = (name: string) => screen.getByText(name).closest('li')!
const meter = (name: string | RegExp) => screen.getByRole('meter', { name })

describe('sizes', () => {
  const plain = new Intl.NumberFormat('en', { maximumFractionDigits: 1 })

  it('writes a size in the unit it reads best in', () => {
    expect(byteUnit(0)).toBe(0)
    expect(byteUnit(1023)).toBe(0)
    expect(byteUnit(1024)).toBe(1)
    expect(formatBytes(plain, 16 * G)).toBe('16 GiB')
    expect(formatBytes(plain, 1.5 * 1024 * G)).toBe('1.5 TiB')
    // A part takes the unit of its whole
    expect(formatBytes(plain, 512 * 1024 ** 2, 100 * 1024 ** 2)).toBe('100 / 512 MiB')
    expect(formatBytes(plain, 16 * G, 512 * 1024 ** 2)).toBe('0.5 / 16 GiB')
  })

  it('knows how full something is', () => {
    expect(fullness(25, 100)).toBe(25)
    expect(fullness(150, 100)).toBe(100)
    expect(fullness(5, 0)).toBe(0)
  })
})

describe('ProxmoxWidget', () => {
  it('shows the node with what it uses', () => {
    show(report())

    expect(screen.getByText('Proxmox VE 8.4.1')).toBeInTheDocument()
    expect(within(stat('Virtual machines')).getByText('1 / 2')).toBeInTheDocument()
    expect(within(stat('Containers')).getByText('1 / 3')).toBeInTheDocument()
    expect(within(stat('Uptime')).getByText('12 d 4 h')).toBeInTheDocument()

    expect(screen.getByText('pve').parentElement).toHaveTextContent('pve16 cores')
    expect(meter('CPU')).toHaveAttribute('aria-valuenow', '12')
    expect(meter('CPU').previousElementSibling).toHaveTextContent('CPU12%')
    expect(meter('Memory')).toHaveAttribute('aria-valuenow', '25')
    expect(meter('Memory').previousElementSibling).toHaveTextContent('16 / 64 GiB')
    // Three quarters full is a warning
    expect(meter('Root disk').firstElementChild).toHaveClass('bg-warning')
    expect(meter('Memory').firstElementChild).toHaveClass('bg-primary')
  })

  it('lists machines and containers with their state', () => {
    show(report())

    const vms = screen.getByText('Virtual machines', { selector: 'h4' }).parentElement!
    expect(within(vms).getAllByRole('listitem')).toHaveLength(2)
    expect(row('desarrollo')).toHaveTextContent('100desarrollobackup50%8 / 16 GiB')
    expect(within(row('desarrollo')).getByRole('img', { name: 'Running' })).toHaveClass(
      'bg-success'
    )
    expect(within(row('desarrollo')).getByText('backup')).toHaveAttribute('title', 'Lock: backup')
    expect(within(row('desarrollo')).getByText('50%')).toHaveAttribute('title', '50% of 8 cores')
    // What does not run shows its state, not zeros
    expect(row('bazzite')).toHaveTextContent('130bazziteStopped')

    const containers = screen.getByText('Containers', { selector: 'h4' }).parentElement!
    expect(within(containers).getAllByRole('listitem')).toHaveLength(3)
    expect(row('step-ca')).toHaveTextContent('110step-ca0%100 / 512 MiB')
    expect(row('tailscale')).toHaveTextContent('Paused')
    expect(within(row('tailscale')).getByRole('img', { name: 'Paused' })).toHaveClass('bg-warning')
  })

  it('shows how full the storage is', () => {
    show(report())

    expect(meter('local-lvm')).toHaveAttribute('aria-valuenow', '25')
    expect(meter('local-lvm').previousElementSibling).toHaveTextContent('50 / 200 GiB')
    // Nearly full is red; shared storage says so
    expect(meter('nas · shared')).toHaveAttribute('aria-valuenow', '95')
    expect(meter('nas · shared').firstElementChild).toHaveClass('bg-error')
    expect(meter('nas · shared').previousElementSibling).toHaveTextContent('3.8 / 4 TiB')
    expect(meter('copias · not available').previousElementSibling).toHaveTextContent('–')
  })

  it('names the nodes of a cluster and the one that is off', () => {
    const cluster = report()
    cluster.nodes = [
      ...cluster.nodes,
      { ...cluster.nodes[0], name: 'pve2', online: false, cpu: 0, uptime: 0 },
    ]
    cluster.storages = [cluster.storages[0]]
    show(cluster)

    expect(within(stat('Nodes online')).getByText('1 / 2')).toBeInTheDocument()
    expect(screen.queryByText('Uptime')).not.toBeInTheDocument()
    expect(screen.getByText('pve2').parentElement).toHaveTextContent('pve2Offline')
    // An offline node has no meters; the other says its cores in the CPU line
    expect(screen.getAllByRole('meter', { name: 'CPU' })).toHaveLength(1)
    expect(meter('CPU').previousElementSibling).toHaveTextContent('12% of 16 cores')
    expect(meter('local-lvm · pve')).toBeInTheDocument()
  })

  it('says so when there are no guests or storage', () => {
    show(
      report({
        guests: [],
        storages: [],
        vms: { running: 0, total: 0 },
        containers: { running: 0, total: 0 },
        version: '',
      })
    )

    expect(screen.getAllByText('None')).toHaveLength(2)
    expect(screen.queryByText('Storage')).not.toBeInTheDocument()
    expect(screen.queryByText(/Proxmox VE/)).not.toBeInTheDocument()
  })

  it('renders nothing before the first report', () => {
    const { container } = show(null)
    expect(container).toBeEmptyDOMElement()
  })

  it('is registered as a polled widget that lists everything', () => {
    const definition = getWidgetDefinition('proxmox')!
    expect(definition.polled).toBe(true)
    expect(definition.defaultConfig).toEqual({ hide_stopped: false, hide_storage: false })
  })
})

describe('ProxmoxForm', () => {
  it('hides the stopped guests and the storage', () => {
    const onChange = vi.fn()
    const config = { hide_stopped: false, hide_storage: false }
    render(<ProxmoxForm config={config} onChange={onChange} />)

    fireEvent.click(screen.getByRole('switch', { name: /Hide stopped guests/ }))
    expect(onChange).toHaveBeenLastCalledWith({ ...config, hide_stopped: true })
    fireEvent.click(screen.getByRole('switch', { name: /Storage/ }))
    expect(onChange).toHaveBeenLastCalledWith({ ...config, hide_storage: true })
    expect(screen.getByText(/PVEAuditor role is enough/)).toBeInTheDocument()
  })
})
