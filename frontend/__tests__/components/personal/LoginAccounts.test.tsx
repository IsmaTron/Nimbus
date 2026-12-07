import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import '@testing-library/jest-dom'
import LoginAccountLine from '@/components/personal/LoginAccountLine'
import LoginAccountsDialog, { servicesOfGroup } from '@/components/personal/LoginAccountsDialog'
import ServiceAccountField, { saveServiceAccount } from '@/components/personal/ServiceAccountField'
import ServiceExtras from '@/components/personal/ServiceExtras'
import { StyledTile } from '@/components/personal/StyledTiles'
import ServiceCard from '@/components/ServiceCard'
import ServiceChip from '@/components/ServiceChip'
import { api } from '@/lib/api'
import { getPersonalData, loadPersonalData } from '@/lib/personal'
import type { LoginAccounts } from '@/lib/login-accounts'
import type { CardSize, Group, Service } from '@/types'

vi.mock('@/lib/api', () => ({ api: { call: vi.fn(), getServiceMetrics: vi.fn() } }))
vi.mock('@/components/ServiceIcon', () => ({ default: () => <span data-testid="icon" /> }))

const games = { id: 'a1', email: 'juegos@example.com', color: '#22c55e' }
const dev = { id: 'a2', email: 'dev@example.com', color: '#0ea5e9' }

const service = (id: string, extra: Partial<Service> = {}): Service => ({
  id,
  name: id,
  url: `https://${id}.test/`,
  description: `About ${id}`,
  icon: '🔗',
  icon_type: 'emoji',
  status: 'online',
  position: 0,
  card_size: '2x1',
  monitoring_enabled: true,
  created_at: '',
  ...extra,
})
const group = (id: string, extra: Partial<Group> = {}): Group =>
  ({
    id,
    name: id,
    color: '#ef4444',
    position: 0,
    is_default: false,
    monitoring_enabled: true,
    tile_style: 'cards',
    created_at: '',
    updated_at: '',
    ...extra,
  }) as Group

// What the server has, and what was sent to it
let stored: LoginAccounts
let sent: LoginAccounts[]
let refuse: boolean
let copied: string[]

beforeEach(async () => {
  vi.clearAllMocks()
  stored = { v: 1, accounts: [games, dev], services: { steam: 'a1', github: 'a2' } }
  sent = []
  refuse = false
  copied = []
  Object.defineProperty(navigator, 'clipboard', {
    configurable: true,
    value: { writeText: vi.fn(async (text: string) => void copied.push(text)) },
  })
  vi.mocked(api.call).mockImplementation(async (endpoint: string, init?: RequestInit) => {
    if (endpoint === '/login-accounts') {
      if (init?.method !== 'PUT') return { data: stored as never }
      sent.push(JSON.parse(String(init.body)))
      if (refuse) return { error: { message: 'no' } } as never
      stored = sent[sent.length - 1]
      return { data: { saved: true } as never }
    }
    if (endpoint.endsWith('/checks') && !endpoint.startsWith('/services/checks')) {
      return { error: { message: 'none' } } as never
    }
    return { data: (endpoint.startsWith('/groups/') ? {} : []) as never }
  })
  vi.mocked(api.getServiceMetrics).mockResolvedValue({ error: { message: 'none' } })
  await act(() => loadPersonalData(true))
})

describe('the email of the account on a tile', () => {
  it('sits in a frame whose button copies it, without opening the service', async () => {
    const visit = vi.fn()
    render(
      <a href="#service" onClick={visit}>
        <LoginAccountLine account={games} />
      </a>
    )
    const frame = screen.getByRole('button', { name: 'Copy juegos@example.com' })
    expect(frame).toHaveTextContent('juegos@example.com')
    expect(frame).toHaveAttribute('title', 'juegos@example.com')
    expect(frame).toHaveAttribute('data-account-copy', 'box')
    expect(frame.className).toContain('border')

    fireEvent.click(frame)
    await screen.findByText('Copied')
    expect(copied).toEqual(['juegos@example.com'])
    expect(visit).not.toHaveBeenCalled()
  })

  it('says so when the browser does not let it copy', async () => {
    vi.mocked(navigator.clipboard.writeText).mockRejectedValueOnce(new Error('denied'))
    render(<LoginAccountLine account={games} />)
    fireEvent.click(screen.getByRole('button', { name: 'Copy juegos@example.com' }))
    await screen.findByText('Could not copy')
  })

  it('names what the button does where there is room for the word', () => {
    const { rerender } = render(<LoginAccountLine account={dev} />)
    expect(screen.queryByText('Copy')).toBeNull()
    rerender(<LoginAccountLine account={dev} labelled />)
    expect(screen.getByText('Copy')).toBeInTheDocument()
    expect(screen.getByText('dev@example.com')).toBeInTheDocument()
  })

  it('is the button alone where a line of text does not fit', async () => {
    const visit = vi.fn()
    render(
      <a href="#service" onClick={visit}>
        <LoginAccountLine account={dev} variant="icon" />
      </a>
    )
    const button = screen.getByRole('button', { name: 'Copy dev@example.com' })
    expect(button).toHaveAttribute('data-account-copy', 'icon')
    // The email is its tooltip, not text on the tile
    expect(button).toHaveAttribute('title', 'dev@example.com')
    expect(screen.queryByText('dev@example.com')).toBeNull()
    fireEvent.click(button)
    await screen.findByText('Copied')
    expect(button).toHaveAttribute('title', 'Copied')
    expect(copied).toEqual(['dev@example.com'])
    expect(visit).not.toHaveBeenCalled()
  })

  it('has nothing to press while the tiles are being arranged', () => {
    const { rerender, container } = render(<LoginAccountLine account={games} inert />)
    expect(screen.getByText('juegos@example.com')).toBeInTheDocument()
    expect(screen.queryByRole('button')).toBeNull()
    // The button alone is not shown at all
    rerender(<LoginAccountLine account={games} variant="icon" inert />)
    expect(container).toBeEmptyDOMElement()
  })
})

describe('the tiles of a service that has an account', () => {
  const card = (id: string, size: CardSize, edit = false) =>
    render(
      <ServiceCard
        service={service(id, { card_size: size })}
        openInNewTab={false}
        isEditMode={edit}
      />
    )
  const kind = (email: string) =>
    screen.getByRole('button', { name: `Copy ${email}` }).getAttribute('data-account-copy')

  it('shows the email in its frame on a card, in the place of its description', async () => {
    card('steam', '2x1')
    const copy = screen.getByRole('button', { name: 'Copy juegos@example.com' })
    expect(kind('juegos@example.com')).toBe('box')
    expect(screen.queryByText('About steam')).toBeNull()
    // Inside the link of the card, and it does not follow it
    expect(copy.closest('a')).toHaveAttribute('href', 'https://steam.test/')
    fireEvent.click(copy)
    await screen.findByText('Copied')
    expect(copied).toEqual(['juegos@example.com'])
  })

  it('leaves a card without an account as it was', () => {
    card('plex', '2x1')
    expect(screen.getByText('About plex')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /^Copy/ })).toBeNull()
  })

  it('shows it on a large card in the place of the address, with its description', () => {
    card('github', '2x2')
    expect(kind('dev@example.com')).toBe('box')
    expect(screen.getByText('Copy')).toBeInTheDocument()
    expect(screen.getByText('About github')).toBeInTheDocument()
    expect(screen.queryByText('https://github.test/')).toBeNull()
  })

  it('puts the button alone on a small card', () => {
    card('steam', '1x1')
    expect(kind('juegos@example.com')).toBe('icon')
    expect(screen.queryByText('juegos@example.com')).toBeNull()
  })

  it('shows it without a button in edit mode', () => {
    const { unmount } = card('steam', '2x1', true)
    expect(screen.getByText('juegos@example.com')).toBeInTheDocument()
    expect(screen.queryByRole('button', { name: /^Copy/ })).toBeNull()
    unmount()
    card('steam', '1x1', true)
    expect(screen.queryByRole('button', { name: /^Copy/ })).toBeNull()
  })

  it('puts the button alone in a chip, inside its link', async () => {
    render(<ServiceChip service={service('steam')} openInNewTab={false} />)
    const button = screen.getByRole('button', { name: 'Copy juegos@example.com' })
    expect(kind('juegos@example.com')).toBe('icon')
    expect(button.closest('a')).toHaveAttribute('href', 'https://steam.test/')
    fireEvent.click(button)
    await screen.findByText('Copied')
    expect(copied).toEqual(['juegos@example.com'])
  })

  it('leaves a chip without an account, or in edit mode, as it was', () => {
    const { unmount } = render(<ServiceChip service={service('plex')} openInNewTab={false} />)
    expect(screen.queryByRole('button')).toBeNull()
    unmount()
    render(<ServiceChip service={service('steam')} openInNewTab={false} isEditMode />)
    expect(screen.queryByRole('button', { name: /^Copy/ })).toBeNull()
  })

  // Every style: the frame where a line of text fits, the button alone where not
  it.each([
    ['list', 'box'],
    ['banner', 'box'],
    ['detail', 'box'],
    ['actions', 'box'],
    // A compact tile on its own is the wide one
    ['compact', 'box'],
    ['icons', 'icon'],
    ['monitor', 'icon'],
    ['pill', 'icon'],
    ['status', 'icon'],
  ] as const)('%s: shows the email as a %s', async (style, shape) => {
    render(<StyledTile tileStyle={style} service={service('github')} openInNewTab={false} />)
    const button = screen.getByRole('button', { name: 'Copy dev@example.com' })
    expect(button).toHaveAttribute('data-account-copy', shape)
    fireEvent.click(button)
    await waitFor(() => expect(copied).toEqual(['dev@example.com']))
  })

  it.each([
    'list',
    'banner',
    'detail',
    'actions',
    'icons',
    'compact',
    'monitor',
    'pill',
    'status',
  ] as const)('%s: adds nothing to a tile without an account', (style) => {
    render(<StyledTile tileStyle={style} service={service('plex')} openInNewTab={false} />)
    expect(screen.queryByRole('button', { name: /^Copy dev|^Copy juegos/ })).toBeNull()
    expect(document.querySelector('[data-account-copy]')).toBeNull()
  })

  it('keeps the description of a detail tile, and says "Copy" on its button', () => {
    render(<StyledTile tileStyle="detail" service={service('github')} openInNewTab={false} />)
    expect(screen.getByText('About github')).toBeInTheDocument()
    expect(
      within(screen.getByRole('button', { name: 'Copy dev@example.com' })).getByText('Copy')
    ).toBeInTheDocument()
  })
})

describe('the dialog of the accounts', () => {
  const juegos = group('juegos')
  const tiendas = group('tiendas')
  const desarrollo = group('desarrollo')
  const inicio = group('inicio', { is_default: true })
  const groups = [juegos, tiendas, desarrollo, inicio]
  const parents = { tiendas: 'juegos' }
  const services = [
    service('steam', { group_id: 'juegos' }),
    service('epic', { group_id: 'tiendas' }),
    service('github', { group_id: 'desarrollo' }),
    service('plex'),
  ]
  const open = (onClose = vi.fn()) => {
    render(
      <LoginAccountsDialog
        groups={groups}
        parents={parents}
        services={services}
        onClose={onClose}
      />
    )
    return onClose
  }
  const save = () => fireEvent.click(screen.getByRole('button', { name: 'Save' }))
  const email = (n: number, value: string) =>
    fireEvent.change(screen.getByLabelText(`Email of account ${n}`), { target: { value } })

  it('knows the services of a group: its own, those of its sections, and the loose ones of the default', () => {
    expect(servicesOfGroup(juegos, parents, services)).toEqual(['steam', 'epic'])
    expect(servicesOfGroup(tiendas, parents, services)).toEqual(['epic'])
    expect(servicesOfGroup(inicio, parents, services)).toEqual(['plex'])
  })

  it('lists the accounts by their email, with how many services use each, and asks for no label', () => {
    open()
    const dialog = screen.getByRole('dialog', { name: 'Sign-in accounts' })
    expect(within(dialog).getByLabelText('Email of account 1')).toHaveValue('juegos@example.com')
    expect(within(dialog).getByLabelText('Email of account 2')).toHaveValue('dev@example.com')
    expect(within(dialog).queryByLabelText(/^Label/)).toBeNull()
    expect(within(dialog).getAllByText('1 service')).toHaveLength(2)
    expect(within(dialog).getByText(/No passwords are kept here/)).toBeInTheDocument()
  })

  it('adds an account, and only saves what is an email that is not there already', async () => {
    const onClose = open()
    fireEvent.click(screen.getByRole('button', { name: 'Add account' }))
    save()
    expect(screen.getByRole('status')).toHaveTextContent('Every account needs an email address.')
    email(3, 'aux@example')
    save()
    expect(screen.getByRole('status')).toHaveTextContent('“aux@example” is not an email address.')
    email(3, 'JUEGOS@example.com')
    save()
    expect(screen.getByRole('status')).toHaveTextContent('“JUEGOS@example.com” is there twice.')
    expect(sent).toEqual([])

    email(3, ' aux@example.com ')
    save()
    await waitFor(() => expect(onClose).toHaveBeenCalled())
    expect(sent).toHaveLength(1)
    expect(sent[0].accounts).toHaveLength(3)
    expect(sent[0].accounts[2]).toMatchObject({ id: 'a3', email: 'aux@example.com' })
    expect(sent[0].accounts[2]).not.toHaveProperty('name')
    expect(sent[0].accounts[2].color).toMatch(/^#[0-9a-f]{6}$/)
    expect(sent[0].services).toEqual({ steam: 'a1', github: 'a2' })
    expect(getPersonalData().accounts.accounts).toHaveLength(3)
  })

  it('gives an account to every service of a tab, its sections included', async () => {
    open()
    const assign = () => screen.getByRole('button', { name: /^Assign to its/ })
    expect(assign()).toBeDisabled()
    expect(
      within(screen.getByLabelText('Account'))
        .getAllByRole('option')
        .map((option) => option.textContent)
    ).toEqual(['No account', 'juegos@example.com', 'dev@example.com'])
    fireEvent.change(screen.getByLabelText('Tab or section'), { target: { value: 'juegos' } })
    fireEvent.change(screen.getByLabelText('Account'), { target: { value: 'a2' } })
    expect(assign()).toHaveTextContent('Assign to its 2 services')
    fireEvent.click(assign())
    expect(screen.getByRole('status')).toHaveTextContent('2 services set. Save to keep it.')
    expect(screen.getByText('3 services')).toBeInTheDocument()
    expect(sent).toEqual([])
    save()
    await waitFor(() => expect(sent).toHaveLength(1))
    expect(sent[0].services).toEqual({ steam: 'a2', epic: 'a2', github: 'a2' })
  })

  it('takes the account off a group with no account chosen', async () => {
    open()
    fireEvent.change(screen.getByLabelText('Tab or section'), { target: { value: 'desarrollo' } })
    fireEvent.click(screen.getByRole('button', { name: 'Assign to its 1 service' }))
    save()
    await waitFor(() => expect(sent).toHaveLength(1))
    expect(sent[0].services).toEqual({ steam: 'a1' })
  })

  it('leaves the services of a removed account with none', async () => {
    open()
    fireEvent.click(screen.getByRole('button', { name: 'Remove account 1' }))
    save()
    await waitFor(() => expect(sent).toHaveLength(1))
    expect(sent[0].accounts.map((account) => account.id)).toEqual(['a2'])
    expect(sent[0].services).toEqual({ github: 'a2' })
  })

  it('keeps the label an account had from before, without showing it', async () => {
    stored = { ...stored, accounts: [{ ...games, name: 'Juegos' }, dev] }
    await act(() => loadPersonalData(true))
    open()
    expect(screen.queryByDisplayValue('Juegos')).toBeNull()
    email(2, 'developer@example.com')
    save()
    await waitFor(() => expect(sent).toHaveLength(1))
    expect(sent[0].accounts[0]).toMatchObject({ id: 'a1', name: 'Juegos' })
    expect(sent[0].accounts[1].email).toBe('developer@example.com')
  })

  it('forgets the services that no longer exist when it saves', async () => {
    stored = { ...stored, services: { ...stored.services, deleted: 'a1' } }
    await act(() => loadPersonalData(true))
    open()
    save()
    await waitFor(() => expect(sent).toHaveLength(1))
    expect(sent[0].services).toEqual({ steam: 'a1', github: 'a2' })
  })

  it('saves nothing when it is closed, and stays open when the server says no', async () => {
    const onClose = open()
    fireEvent.click(screen.getByRole('button', { name: 'Remove account 1' }))
    fireEvent.click(screen.getByRole('button', { name: 'Cancel' }))
    expect(onClose).toHaveBeenCalledTimes(1)
    expect(sent).toEqual([])

    refuse = true
    const error = vi.spyOn(console, 'error').mockImplementation(() => {})
    save()
    await waitFor(() =>
      expect(screen.getByRole('status')).toHaveTextContent('Could not save the accounts.')
    )
    expect(onClose).toHaveBeenCalledTimes(1)
    error.mockRestore()
  })
})

describe('the account of one service', () => {
  const options = (select: HTMLElement) =>
    within(select)
      .getAllByRole('option')
      .map((option) => option.textContent)

  it('is picked in its form from the accounts that are registered', () => {
    const onChoice = vi.fn()
    const { rerender } = render(
      <ServiceAccountField serviceId="steam" choice={null} onChoice={onChoice} />
    )
    const select = screen.getByLabelText('Sign-in account')
    // Untouched, it shows the account the service has
    expect(select).toHaveValue('a1')
    expect(options(select)).toEqual(['None', 'juegos@example.com', 'dev@example.com'])
    fireEvent.change(select, { target: { value: 'a2' } })
    expect(onChoice).toHaveBeenCalledWith('a2')
    // Nothing is saved by choosing: the form saves it with the service
    expect(sent).toEqual([])
    rerender(<ServiceAccountField serviceId="steam" choice="" onChoice={onChoice} />)
    expect(screen.getByLabelText('Sign-in account')).toHaveValue('')
  })

  it('starts with none for a service that is being created', () => {
    render(<ServiceAccountField choice={null} onChoice={() => {}} />)
    expect(screen.getByLabelText('Sign-in account')).toHaveValue('')
  })

  it('says there are none to pick from, and where the list is kept', async () => {
    stored = { v: 1, accounts: [], services: {} }
    await act(() => loadPersonalData(true))
    render(<ServiceAccountField serviceId="steam" choice={null} onChoice={() => {}} />)
    expect(screen.queryByRole('combobox')).toBeNull()
    expect(screen.getByText('No accounts registered yet.')).toBeInTheDocument()
    expect(screen.getByText(/edit mode → Dashboard → Sign-in accounts/)).toBeInTheDocument()
  })

  it('is saved once the service is, and only when it changes something', async () => {
    // Untouched, or the account it already has
    await expect(saveServiceAccount('steam', null)).resolves.toBe(true)
    await expect(saveServiceAccount('steam', 'a1')).resolves.toBe(true)
    await expect(saveServiceAccount('plex', '')).resolves.toBe(true)
    expect(sent).toEqual([])

    await act(async () => {
      await expect(saveServiceAccount('plex', 'a2')).resolves.toBe(true)
    })
    expect(sent[0].services).toEqual({ steam: 'a1', github: 'a2', plex: 'a2' })
    await act(async () => {
      await expect(saveServiceAccount('steam', '')).resolves.toBe(true)
    })
    expect(sent[1].services).toEqual({ github: 'a2', plex: 'a2' })
  })

  it('can also be changed on its page, saved at once', async () => {
    render(<ServiceExtras service={service('plex')} />)
    const select = await screen.findByLabelText('Sign-in account')
    expect(select).toHaveValue('')
    expect(options(select)).toEqual(['None', 'juegos@example.com', 'dev@example.com'])
    fireEvent.change(select, { target: { value: 'a1' } })
    await waitFor(() => expect(sent).toHaveLength(1))
    expect(sent[0].services).toEqual({ steam: 'a1', github: 'a2', plex: 'a1' })
    await waitFor(() => expect(screen.getByLabelText('Sign-in account')).toHaveValue('a1'))
  })
})
