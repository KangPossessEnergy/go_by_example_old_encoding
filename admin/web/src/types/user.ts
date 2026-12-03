export type UserStatus = 'active' | 'disabled'

export interface User {
  id: number
  username: string
  displayName: string
  status: UserStatus
  createdAt: string
}

export interface NewUser {
  username: string
  displayName: string
  password: string
  status: UserStatus
}

export type UserChanges = Partial<Omit<NewUser, 'username'>>

export interface DirectoryQuery {
  q: string
  status: '' | UserStatus
  page: number
  pageSize: number
}
