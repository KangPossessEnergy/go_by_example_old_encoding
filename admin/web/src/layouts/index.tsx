import { useEffect, useState } from 'react'
import { Navigate, Outlet, useMatch } from 'umi'
import AdminLayout from './AdminLayout'
import type { LoginContext } from '../pages/Login'
import type { UsersContext } from '../pages/Users'
import { getSession, logout } from '../services/auth'
import type { User } from '../types/user'
import { APIError, errorMessage } from '../utils/http'

export default function GlobalLayout() {
  const isLogin = useMatch('/login') !== null
  const [current, setCurrent] = useState<User | null>(null)
  const [loading, setLoading] = useState(true)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const [attempt, setAttempt] = useState(0)

  function signedOut(message: string) {
    setCurrent(null)
    setError('')
    setNotice(message)
  }

  useEffect(() => {
    const controller = new AbortController()
    setLoading(true)
    setError('')
    getSession(controller.signal)
      .then((user) => {
        if (!controller.signal.aborted) setCurrent(user)
      })
      .catch((reason) => {
        if (!controller.signal.aborted && !(reason instanceof APIError && reason.status === 401)) {
          setError(errorMessage(reason))
        }
      })
      .finally(() => {
        if (!controller.signal.aborted) setLoading(false)
      })
    const expired = () => signedOut('会话已失效，请重新登录。')
    window.addEventListener('session-expired', expired)
    return () => {
      controller.abort()
      window.removeEventListener('session-expired', expired)
    }
  }, [attempt])

  useEffect(() => {
    document.documentElement.lang = 'zh-CN'
    document.title = (current ? '用户管理' : '管理员登录') + ' · 方庭管理台'
  }, [current])

  async function signOut() {
    setBusy(true)
    try {
      await logout()
      signedOut('')
    } catch (reason) {
      if (!(reason instanceof APIError && reason.status === 401)) setError(errorMessage(reason))
    } finally {
      setBusy(false)
    }
  }

  if (loading)
    return (
      <main className="center-state" role="status">
        正在检查登录状态…
      </main>
    )
  if (!current && error)
    return (
      <main className="center-state">
        <p role="alert">{error}</p>
        <button onClick={() => setAttempt(attempt + 1)}>重新连接</button>
      </main>
    )
  if (!current) {
    if (!isLogin) return <Navigate to="/login" replace />
    const loginContext: LoginContext = {
      notice,
      onLogin(user) {
        setCurrent(user)
        setNotice('')
      }
    }
    return <Outlet context={loginContext} />
  }
  if (isLogin) return <Navigate to="/users" replace />

  const usersContext: UsersContext = {
    current,
    onCurrentChange: setCurrent,
    onPasswordChanged: () => signedOut('管理员密码已更新，请使用新密码登录。')
  }
  return (
    <AdminLayout current={current} busy={busy} onLogout={signOut}>
      {error && (
        <p role="alert" className="error">
          {error}
        </p>
      )}
      <Outlet context={usersContext} />
    </AdminLayout>
  )
}
