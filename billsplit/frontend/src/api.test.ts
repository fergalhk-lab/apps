// frontend/src/api.test.ts
import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest'
import { api, storeIdentity, clearIdentity, getIdentity, USER_ID_KEY, USERNAME_KEY } from './api'

describe('identity localStorage helpers', () => {
  beforeEach(() => {
    localStorage.clear()
  })

  it('storeIdentity writes userId and username to localStorage', () => {
    storeIdentity('u1', 'alice')
    expect(localStorage.getItem(USER_ID_KEY)).toBe('u1')
    expect(localStorage.getItem(USERNAME_KEY)).toBe('alice')
  })

  it('clearIdentity removes all keys', () => {
    storeIdentity('u1', 'alice')
    clearIdentity()
    expect(localStorage.getItem('billsplit_user_id')).toBeNull()
    expect(localStorage.getItem(USERNAME_KEY)).toBeNull()
  })

  it('clearIdentity removes the old billsplit_is_admin key', () => {
    localStorage.setItem('billsplit_is_admin', 'true')
    clearIdentity()
    expect(localStorage.getItem('billsplit_is_admin')).toBeNull()
  })

  it('getIdentity returns stored values', () => {
    storeIdentity('u1', 'bob')
    expect(getIdentity()).toEqual({ userId: 'u1', username: 'bob' })
  })

  it('getIdentity returns empty defaults when nothing stored', () => {
    expect(getIdentity()).toEqual({ userId: '', username: '' })
  })
})

function stubFetch(status: number, body: unknown) {
  const fn = vi.fn().mockResolvedValue({
    ok: status >= 200 && status < 300,
    status,
    json: () => Promise.resolve(body),
  })
  vi.stubGlobal('fetch', fn)
  return fn
}

describe('google auth api', () => {
  beforeEach(() => {
    localStorage.clear()
  })

  afterEach(() => {
    vi.unstubAllGlobals()
  })

  it('googleLogin stores identity on 200', async () => {
    stubFetch(200, { id: 'u1', username: 'alice' })
    const result = await api.googleLogin('cred')
    expect(result.kind).toBe('signedIn')
    expect(getIdentity()).toEqual({ userId: 'u1', username: 'alice' })
  })

  it('googleLogin returns notRegistered on 403', async () => {
    stubFetch(403, { error: 'account not registered' })
    const result = await api.googleLogin('cred')
    expect(result.kind).toBe('notRegistered')
    expect(getIdentity().username).toBe('')
  })

  it('register sends credential and stores identity', async () => {
    const fetchMock = stubFetch(200, { id: 'u1', username: 'bob' })
    await api.register('c', 'bob', 'i')
    const init = fetchMock.mock.calls[0][1]
    expect(JSON.parse(init.body)).toEqual({ credential: 'c', username: 'bob', inviteCode: 'i' })
    expect(getIdentity().userId).toBe('u1')
    expect(getIdentity().username).toBe('bob')
  })

  it('register throws with status 401 on expired credential', async () => {
    stubFetch(401, { error: 'invalid token' })
    vi.stubGlobal('location', { href: '' })
    await expect(api.register('c', 'bob', 'i')).rejects.toMatchObject({ status: 401 })
  })
})

describe('permissions api', () => {
  afterEach(() => {
    vi.unstubAllGlobals()
  })

  it('generateInvite posts to /api/invites without a body', async () => {
    const fetchMock = stubFetch(200, { code: 'abc' })
    await api.generateInvite()
    const [url, init] = fetchMock.mock.calls[0]
    expect(url).toBe('/api/invites')
    expect(init.method).toBe('POST')
    expect(init.body).toBeUndefined()
  })

  it('setUserPermissions patches only the given keys', async () => {
    const fetchMock = stubFetch(200, { invite: true, manageFX: true })
    const res = await api.setUserPermissions('u1', { invite: true })
    const [url, init] = fetchMock.mock.calls[0]
    expect(url).toBe('/api/users/u1/permissions')
    expect(init.method).toBe('PATCH')
    expect(JSON.parse(init.body)).toEqual({ invite: true })
    expect(res).toEqual({ invite: true, manageFX: true })
  })

  it('setUserAdmin puts the admin flag', async () => {
    const fetchMock = stubFetch(200, { isAdmin: true })
    const res = await api.setUserAdmin('u1', true)
    const [url, init] = fetchMock.mock.calls[0]
    expect(url).toBe('/api/users/u1/admin')
    expect(init.method).toBe('PUT')
    expect(JSON.parse(init.body)).toEqual({ isAdmin: true })
    expect(res).toEqual({ isAdmin: true })
  })

  it('getFXAdmin gets /api/admin/fxrates', async () => {
    const fetchMock = stubFetch(200, { base: 'USD', rates: {}, providerUpdatedAt: '', syncedAt: null })
    await api.getFXAdmin()
    const [url, init] = fetchMock.mock.calls[0]
    expect(url).toBe('/api/admin/fxrates')
    expect(init.method).toBe('GET')
  })
})
