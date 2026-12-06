// frontend/src/api.test.ts
import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest'
import { api, storeIdentity, clearIdentity, getIdentity, USERNAME_KEY, IS_ADMIN_KEY } from './api'

describe('identity localStorage helpers', () => {
  beforeEach(() => {
    localStorage.clear()
  })

  it('storeIdentity writes username and isAdmin to localStorage', () => {
    storeIdentity('alice', true)
    expect(localStorage.getItem(USERNAME_KEY)).toBe('alice')
    expect(localStorage.getItem(IS_ADMIN_KEY)).toBe('true')
  })

  it('storeIdentity writes isAdmin=false correctly', () => {
    storeIdentity('bob', false)
    expect(localStorage.getItem(IS_ADMIN_KEY)).toBe('false')
  })

  it('clearIdentity removes both keys', () => {
    storeIdentity('alice', true)
    clearIdentity()
    expect(localStorage.getItem(USERNAME_KEY)).toBeNull()
    expect(localStorage.getItem(IS_ADMIN_KEY)).toBeNull()
  })

  it('getIdentity returns stored values', () => {
    storeIdentity('bob', false)
    expect(getIdentity()).toEqual({ username: 'bob', isAdmin: false })
  })

  it('getIdentity returns empty defaults when nothing stored', () => {
    expect(getIdentity()).toEqual({ username: '', isAdmin: false })
  })

  it('getIdentity correctly reads isAdmin=true', () => {
    storeIdentity('admin', true)
    expect(getIdentity().isAdmin).toBe(true)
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
    stubFetch(200, { username: 'alice', isAdmin: true })
    const result = await api.googleLogin('cred')
    expect(result.kind).toBe('signedIn')
    expect(getIdentity()).toEqual({ username: 'alice', isAdmin: true })
  })

  it('googleLogin returns notRegistered on 403', async () => {
    stubFetch(403, { error: 'account not registered' })
    const result = await api.googleLogin('cred')
    expect(result.kind).toBe('notRegistered')
    expect(getIdentity().username).toBe('')
  })

  it('register sends credential and stores identity', async () => {
    const fetchMock = stubFetch(200, { username: 'bob', isAdmin: false })
    await api.register('c', 'bob', 'i')
    const init = fetchMock.mock.calls[0][1]
    expect(JSON.parse(init.body)).toEqual({ credential: 'c', username: 'bob', inviteCode: 'i' })
    expect(getIdentity().username).toBe('bob')
  })

  it('register throws with status 401 on expired credential', async () => {
    stubFetch(401, { error: 'invalid token' })
    vi.stubGlobal('location', { href: '' })
    await expect(api.register('c', 'bob', 'i')).rejects.toMatchObject({ status: 401 })
  })
})
