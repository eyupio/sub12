import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { api } from '../client'
import { useAuthStore } from '../../store/auth'

vi.mock('../../router', () => ({ router: { navigate: vi.fn() } }))

const user = { id: 'u1', email: 'a@b.test', display_name: 'A', role: 'user' } as NonNullable<ReturnType<typeof useAuthStore.getState>['user']>

// The access token has lapsed; `refresh` decides what the refresh call does.
function serve(refresh: () => Promise<Response>) {
  vi.stubGlobal('fetch', vi.fn((url: string) =>
    url.endsWith('/auth/refresh') ? refresh() : Promise.resolve(new Response('{"error":"unauthorized"}', { status: 401 }))))
}

describe('a lapsed access token', () => {
  beforeEach(() => useAuthStore.getState().setAuth(user, 'old-token', 'refresh'))
  afterEach(() => vi.unstubAllGlobals())

  it('signs out when the server refuses the session', async () => {
    serve(() => Promise.resolve(new Response('', { status: 401 })))
    await expect(api.get('/score-cards')).rejects.toThrow('Session expired')
    expect(useAuthStore.getState().user).toBeNull()
  })

  it.each([
    ['the network is down', () => Promise.reject(new TypeError('Failed to fetch'))],
    ['the server is restarting', () => Promise.resolve(new Response('bad gateway', { status: 502 }))],
  ])('stays signed in when %s', async (_name, refresh) => {
    serve(refresh)
    await expect(api.get('/score-cards')).rejects.toThrow()
    expect(useAuthStore.getState().user).toEqual(user)
  })
})
