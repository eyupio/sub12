import type { ComponentProps, ReactNode } from 'react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen, waitFor } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import ScoreHistory from '../ScoreHistory'
import { scoreCardApi, type ScoreCardSummary } from '../../api/scoreCards'
import { gearApi } from '../../api/gear'

vi.mock('@tanstack/react-router', async () => {
  const actual = await vi.importActual<typeof import('@tanstack/react-router')>('@tanstack/react-router')
  return {
    ...actual,
    useNavigate: () => vi.fn(),
    Link: ({ to, children, ...props }: { to: string; children: ReactNode } & Omit<ComponentProps<'a'>, 'href'>) => (
      <a href={to} {...props}>
        {children}
      </a>
    ),
  }
})

const card: ScoreCardSummary = {
  id: 'card-1',
  // A Monday. shot_at is a Postgres DATE, sent as a bare YYYY-MM-DD.
  shot_at: '2026-04-13',
  total_score: 240,
  x_count: 5,
  verification: 'none',
  is_draft: false,
  created_at: '2026-04-13T18:00:00Z',
}

describe('ScoreHistory — shot_at is a calendar date', () => {
  let originalTZ: string | undefined

  beforeEach(() => {
    originalTZ = process.env.TZ
    // West of UTC, a bare date parsed as UTC midnight lands on the previous
    // local day (and, for a Monday, in the previous week).
    process.env.TZ = 'Etc/GMT+5'
    vi.spyOn(scoreCardApi, 'list').mockResolvedValue({ items: [card], total: 1 } as never)
    vi.spyOn(gearApi, 'listRifles').mockResolvedValue({ items: [] })
    vi.spyOn(gearApi, 'listPellets').mockResolvedValue({ items: [] })
  })

  afterEach(() => {
    vi.restoreAllMocks()
    process.env.TZ = originalTZ
  })

  it('shows the day the card was shot and files it under that week', async () => {
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    render(
      <QueryClientProvider client={queryClient}>
        <ScoreHistory />
      </QueryClientProvider>,
    )

    expect((await screen.findAllByText('13/04/2026')).length).toBeGreaterThan(0)
    expect(screen.queryByText('12/04/2026')).toBeNull()
    expect(screen.getByText(/13 Apr - 19 Apr/)).toBeTruthy()
  })

  it('exports the day the card was shot, not the day before', async () => {
    // British Summer Time: local midnight is 23:00 UTC on the previous day.
    process.env.TZ = 'Europe/London'
    vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {})
    const createObjectURL = vi.fn<(blob: Blob) => string>(() => 'blob:scores')
    Object.assign(URL, { createObjectURL, revokeObjectURL: vi.fn() })

    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    render(
      <QueryClientProvider client={queryClient}>
        <ScoreHistory />
      </QueryClientProvider>,
    )

    const button = screen.getByRole('button', { name: 'Export' })
    await waitFor(() => expect(button).toHaveProperty('disabled', false))
    fireEvent.click(button)

    const csv = await createObjectURL.mock.calls[0][0].text()
    expect(csv.split('\n')[1]).toContain('"card-1","2026-04-13"')
  })
})
