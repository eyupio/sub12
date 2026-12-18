import type { ComponentProps, ReactNode } from 'react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen } from '@testing-library/react'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import ScoreCompare from '../ScoreCompare'
import { scoreCardApi, type ScoreCard } from '../../api/scoreCards'
import { gearApi } from '../../api/gear'

vi.mock('@tanstack/react-router', async () => {
  const actual = await vi.importActual<typeof import('@tanstack/react-router')>('@tanstack/react-router')
  return {
    ...actual,
    useSearch: () => ({ a: 'card-1', b: 'card-1' }),
    Link: ({ to, children, ...props }: { to: string; children: ReactNode } & Omit<ComponentProps<'a'>, 'href'>) => (
      <a href={to} {...props}>
        {children}
      </a>
    ),
  }
})

describe('ScoreCompare - shot_at is a calendar date', () => {
  let originalTZ: string | undefined

  beforeEach(() => {
    originalTZ = process.env.TZ
    // West of UTC, a bare date parsed as UTC midnight lands on the previous local day.
    process.env.TZ = 'Etc/GMT+5'
    vi.spyOn(scoreCardApi, 'get').mockResolvedValue({ id: 'card-1', shot_at: '2026-04-13' } as ScoreCard)
    vi.spyOn(gearApi, 'listRifles').mockResolvedValue({ items: [] })
    vi.spyOn(gearApi, 'listPellets').mockResolvedValue({ items: [] })
  })

  afterEach(() => {
    vi.restoreAllMocks()
    process.env.TZ = originalTZ
  })

  it('shows the day the card was shot, not the day before', async () => {
    const queryClient = new QueryClient({ defaultOptions: { queries: { retry: false } } })
    render(
      <QueryClientProvider client={queryClient}>
        <ScoreCompare />
      </QueryClientProvider>,
    )

    expect((await screen.findAllByText('13/04/2026')).length).toBeGreaterThan(0)
    expect(screen.queryByText('12/04/2026')).toBeNull()
  })
})
