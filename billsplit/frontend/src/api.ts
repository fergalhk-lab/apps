// frontend/src/api.ts

import { type Money } from '@/lib/money'

const BASE = '/api'

export const USER_ID_KEY = 'billsplit_user_id'
export const USERNAME_KEY = 'billsplit_username'
// Old sessions stored this key. clearIdentity still removes it.
const LEGACY_IS_ADMIN_KEY = 'billsplit_is_admin'

export function storeIdentity(userId: string, username: string): void {
  localStorage.setItem(USER_ID_KEY, userId)
  localStorage.setItem(USERNAME_KEY, username)
}

export function clearIdentity(): void {
  localStorage.removeItem(USER_ID_KEY)
  localStorage.removeItem(USERNAME_KEY)
  localStorage.removeItem(LEGACY_IS_ADMIN_KEY)
}

export function getIdentity(): { userId: string; username: string } {
  return {
    userId: localStorage.getItem(USER_ID_KEY) ?? '',
    username: localStorage.getItem(USERNAME_KEY) ?? '',
  }
}

/** A response from the server with an error status. */
export class ApiError extends Error {
  status: number

  constructor(message: string, status: number) {
    super(message)
    this.name = 'ApiError'
    this.status = status
  }
}

/** The message of a thrown value, or `fallback` if the value is not an Error. */
export function errorMessage(err: unknown, fallback: string): string {
  return err instanceof Error ? err.message : fallback
}

async function request<T>(method: string, path: string, body?: unknown): Promise<T> {
  const res = await fetch(BASE + path, {
    method,
    headers: { 'Content-Type': 'application/json' },
    body: body !== undefined ? JSON.stringify(body) : undefined,
  })

  if (res.status === 204) return null as T
  const data = await res.json()
  if (!res.ok) {
    if (res.status === 401) {
      clearIdentity()
      window.location.href = '/login'
    }
    throw new ApiError(data.error || 'Request failed', res.status)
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

export type Permissions = { invite: boolean; manageFX: boolean }

export type UserSummary = { id: string; username: string; isAdmin: boolean; permissions: Permissions }

export type UserPreferences = { favouriteGroupID: string }

// The actions that the current user can take. The server decides them.
export type Capabilities = {
  invite: boolean
  manageUsers: boolean
  setAdmin: boolean
  manageFX: boolean
  manageGroups: boolean
}

export type Me = {
  id: string
  username: string
  isAdmin: boolean
  permissions: Permissions
  capabilities: Capabilities
  preferences: UserPreferences
}

export type CurrenciesResponse = {
  base: string
  rates: Record<string, number>
  updatedAt: string
}

export type FXAdminResponse = {
  base: string
  rates: Record<string, number>
  providerUpdatedAt: string
  syncedAt: string | null
}

export type AdminGroup = { id: string; name: string; currency: string; members: Member[] }

export type ExpenseImageInference = {
  amount?: string
  currency?: string
  title?: string
  userError?: string
}

export type GoogleLoginResult =
  | { kind: 'signedIn' }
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
      throw new ApiError(data.error || 'Request failed', res.status)
    }
    storeIdentity(data.id, data.username)
    return { kind: 'signedIn' }
  },

  register: async (credential: string, username: string, inviteCode: string): Promise<void> => {
    const res = await request<{ id: string; username: string }>('POST', '/auth/register', {
      credential,
      username,
      inviteCode,
    })
    storeIdentity(res.id, res.username)
  },

  logout: async (): Promise<void> => {
    await request<void>('POST', '/auth/logout')
    clearIdentity()
  },

  getMe: () => request<Me>('GET', '/me'),

  getGroups: () => request<Group[]>('GET', '/groups'),

  getUsers: () => request<{ users: UserSummary[] }>('GET', '/users'),

  setUserPermissions: (userId: string, permissions: Partial<Permissions>) =>
    request<Permissions>('PATCH', `/users/${userId}/permissions`, permissions),

  setUserAdmin: (userId: string, isAdmin: boolean) =>
    request<{ isAdmin: boolean }>('PUT', `/users/${userId}/admin`, { isAdmin }),

  createGroup: (name: string, currency: string, members: string[]) =>
    request<{ id: string }>('POST', '/groups', { name, currency, members }),

  getGroup: (id: string) => request<Group>('GET', `/groups/${id}`),

  getExpenses: (groupId: string, limit: number, offset: number) =>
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

  generateInvite: () => request<{ code: string }>('POST', '/invites'),

  getCurrencies: () => request<CurrenciesResponse>('GET', '/currencies'),

  getFXAdmin: () => request<FXAdminResponse>('GET', '/admin/fxrates'),

  getAllGroups: () => request<AdminGroup[]>('GET', '/admin/groups'),

  setPreferences: (prefs: UserPreferences) => request<UserPreferences>('PUT', '/preferences', prefs),

  inferExpenseImage: (image: string) =>
    request<ExpenseImageInference>('POST', '/inference/expense-image', { image }),
}
