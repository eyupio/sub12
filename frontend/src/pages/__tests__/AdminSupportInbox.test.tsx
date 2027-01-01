import type { ReactNode } from 'react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { fireEvent, render, screen } from '@testing-library/react'
import { afterEach, describe, expect, it, vi } from 'vitest'

import AdminSupportInbox from '../AdminSupportInbox'
import { featureRequestsApi, type FeatureRequest } from '../../api/featureRequests'
import { supportTicketsApi } from '../../api/supportTickets'

vi.mock('@tanstack/react-router', () => ({
  Link: ({ children }: { children: ReactNode }) => <a href="/">{children}</a>,
}))

afterEach(() => vi.restoreAllMocks())

describe('AdminSupportInbox', () => {
  it('names the icon-only delete button after its feature request', async () => {
    const feature = {
      id: 'fr-1',
      title: 'Compare two pellet tests',
      status: 'submitted',
      priority: 'normal',
      scope_type: 'platform',
      vote_count: 1,
      comment_count: 0,
      updated_at: '2026-07-20T10:00:00Z',
    } as FeatureRequest
    vi.spyOn(supportTicketsApi, 'adminList').mockResolvedValue({ items: [] } as never)
    vi.spyOn(featureRequestsApi, 'list').mockResolvedValue({ items: [feature] } as never)

    render(
      <QueryClientProvider client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}>
        <AdminSupportInbox />
      </QueryClientProvider>,
    )

    fireEvent.click(await screen.findByRole('button', { name: 'Delete Compare two pellet tests' }))
    expect(screen.getByRole('button', { name: 'Confirm' })).toBeInTheDocument()
  })
})
