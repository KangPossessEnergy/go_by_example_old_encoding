import type { DirectoryQuery, NewUser, User, UserChanges } from '../types/user'
import { request } from '../utils/http'

export function listUsers(query: DirectoryQuery, signal?: AbortSignal) {
  const params = new URLSearchParams({ page: String(query.page), pageSize: String(query.pageSize) })
  if (query.q) params.set('q', query.q)
  if (query.status) params.set('status', query.status)
  return request<{ items: User[]; total: number }>('/users?' + params, { signal })
}

export const createUser = (user: NewUser) => request<User>('/users', { method: 'POST', body: user })
export const updateUser = (id: number, changes: UserChanges) =>
  request<User>('/users/' + id, { method: 'PATCH', body: changes })
export const deleteUser = (id: number) => request<void>('/users/' + id, { method: 'DELETE' })
