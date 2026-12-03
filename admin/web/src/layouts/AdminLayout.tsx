import type { ReactNode } from 'react'
import { Link } from 'umi'
import { Avatar, Brand } from '../components/Identity'
import type { User } from '../types/user'

interface Props {
  current: User
  children: ReactNode
  busy: boolean
  onLogout: () => void
}

export default function AdminLayout({ current, children, busy, onLogout }: Props) {
  return (
    <div className="workspace">
      <aside className="sidebar">
        <Brand />
        <nav aria-label="主导航">
          <Link to="/users" aria-current="page">
            <span className="directory-icon" aria-hidden="true" />
            用户管理
          </Link>
        </nav>
        <div className="profile">
          <Avatar name={current.displayName} id={current.id} />
          <div>
            <strong>{current.displayName}</strong>
            <small>管理员</small>
          </div>
          <button disabled={busy} onClick={onLogout} className="logout">
            {busy ? '退出中…' : '退出'}
          </button>
        </div>
      </aside>
      <div className="main-panel">
        <header className="topbar">
          管理工作区 <span>/</span> <strong>用户管理</strong>
        </header>
        <main id="users">{children}</main>
      </div>
    </div>
  )
}
