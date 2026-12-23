// frontend/src/api.ts

import { type Money } from '@/lib/money'

const BASE = '/api'

export const USER_ID_KEY = 'billsplit_user_id'
export const USERNAME_KEY = 'billsplit_username'
export const IS_ADMIN_KEY = 'billsplit_is_admin'

export function storeIdentity(userId: string, username: string, isAdmin: boolean): void {
  localStorage.setItem(USER_ID_KEY, userId)
  localStorage.setItem(USERNAME_KEY, username)
  localStorage.setItem(IS_ADMIN_KEY, String(isAdmin))
}

export function clearIdentity(): void {
  localStorage.removeItem(USER_ID_KEY)
  localStorage.removeItem(USERNAME_KEY)
  localStorage.removeItem(IS_ADMIN_KEY)
}

export function getIdentity(): { userId: string; username: string; isAdmin: boolean } {
  return {
    userId: localStorage.getItem(USER_ID_KEY) ?? '',
    username: localStorage.getItem(USERNAME_KEY) ?? '',
    isAdmin: localStorage.getItem(IS_ADMIN_KEY) === 'true',
  }
}

async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  const headers: Record<string, string> = { 'Content-Type': 'application/json' }

  const res = await fetch(BASE + path, {
    method,
    headers,
    body: body !== undefined ? JSON.stringify(body) : undefined,
  })

  if (res.status === 204) return null as T
  const data = await res.json()
  if (!res.ok) {
    if (res.status === 401) {
      clearIdentity()
      window.location.href = '/login'
    }
    throw Object.assign(new Error(data.error || 'Request failed'), { status: res.status })
  }
  return data as T
}

export type Settlement = {
  from: string
  to: string
  amount: Money
}

export type Member = { id: string; username: string }

export type Group = {
  id: string
  name: string
  currency: string
  balances: Record<string, Money>
  members: Member[]
  netBalance: Money
  settlements?: Settlement[]
}

export type EventType = 'expense' | 'settlement'

export type GroupEvent = {
  id: string
  type: EventType
  description?: string
  amount?: Money
  paidBy?: string
  from?: string
  to?: string
  splits?: Record<string, Money>
  createdBy: string
  createdAt: string
  originalExpense?: Money
}

export type EventsResponse = {
  events: GroupEvent[]
  total: number
}

export type UserSummary = { id: string; username: string }

export type UserPreferences = { favouriteGroupID: string }

export type CurrenciesResponse = {
  base: string
  rates: Record<string, number>
  updatedAt: string
}

export type ExpenseImageInference = {
  amount?: string
  currency?: string
  title?: string
  userError?: string
}

export type GoogleLoginResult =
  | { kind: 'signedIn'; userId: string; username: string; isAdmin: boolean }
  | { kind: 'notRegistered' }

export const api = {
  getAuthConfig: () => request<{ googleClientId: string }>('GET', '/auth/config'),

  googleLogin: async (credential: string): Promise<GoogleLoginResult> => {
    const res = await fetch(BASE + '/auth/google', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ credential }),
    })
    if (res.status === 403) return { kind: 'notRegistered' }
    const data = await res.json()
    if (!res.ok) {
      throw Object.assign(new Error(data.error || 'Request failed'), { status: res.status })
    }
    storeIdentity(data.id, data.username, data.isAdmin)
    return { kind: 'signedIn', userId: data.id, username: data.username, isAdmin: data.isAdmin }
  },

  register: async (
    credential: string,
    username: string,
    inviteCode: string,
  ): Promise<{ userId: string; username: string; isAdmin: boolean }> => {
    const res = await request<{ id: string; username: string; isAdmin: boolean }>('POST', '/auth/register', {
      credential,
      username,
      inviteCode,
    })
    storeIdentity(res.id, res.username, res.isAdmin)
    return { userId: res.id, username: res.username, isAdmin: res.isAdmin }
  },

  logout: async (): Promise<void> => {
    await request<void>('POST', '/auth/logout')
    clearIdentity()
  },

  getGroups: () => request<Group[]>('GET', '/groups'),

  getUsers: () => request<{ users: UserSummary[] }>('GET', '/users'),

  createGroup: (name: string, currency: string, members: string[]) =>
    request<{ id: string }>('POST', '/groups', { name, currency, members }),

  getGroup: (id: string) => request<Group>('GET', `/groups/${id}`),

  getExpenses: (groupId: string, limit = 20, offset = 0) =>
    request<EventsResponse>('GET', `/groups/${groupId}/expenses?limit=${limit}&offset=${offset}`),

  addExpense: (groupId: string, payload: {
    description: string
    amount: Money
    paidBy: string
    splits: Record<string, Money>
  }) => request<void>('POST', `/groups/${groupId}/expenses`, payload),

  deleteExpense: (groupId: string, eventId: string) =>
    request<void>('DELETE', `/groups/${groupId}/expenses/${eventId}`),

  addSettlement: (groupId: string, payload: { from: string; to: string; amount: Money }) =>
    request<void>('POST', `/groups/${groupId}/settlements`, payload),

  leaveGroup: (groupId: string, userId: string) =>
    request<void>('DELETE', `/groups/${groupId}/members/${userId}`),

  deleteGroup: (id: string) => request<void>('DELETE', `/groups/${id}`),

  generateInvite: (isAdmin: boolean) =>
    request<{ code: string }>('POST', '/admin/invites', { isAdmin }),

  getCurrencies: () => request<CurrenciesResponse>('GET', '/currencies'),

  getPreferences: () => request<UserPreferences>('GET', '/preferences'),

  setPreferences: (prefs: UserPreferences) => request<UserPreferences>('PUT', '/preferences', prefs),

  inferExpenseImage: (image: string) =>
    request<ExpenseImageInference>('POST', '/inference/expense-image', { image }),
}
