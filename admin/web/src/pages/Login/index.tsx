import { useState, type FormEvent } from 'react'
import { useOutletContext } from 'umi'
import { Brand } from '../../components/Identity'
import { login } from '../../services/auth'
import type { User } from '../../types/user'
import { errorMessage } from '../../utils/http'

export interface LoginContext {
  onLogin: (user: User) => void
  notice: string
}

export default function Login() {
  const { onLogin, notice } = useOutletContext<LoginContext>()
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [showPassword, setShowPassword] = useState(false)

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    const form = new FormData(event.currentTarget)
    setBusy(true)
    setError('')
    try {
      onLogin(await login(String(form.get('username')).trim(), String(form.get('password'))))
    } catch (reason) {
      setError(errorMessage(reason))
    } finally {
      setBusy(false)
    }
  }

  return (
    <main className="login-page">
      <section className="login-art">
        <Brand />
        <div className="archway" aria-hidden="true">
          {Array.from({ length: 12 }, (_, i) => (
            <i key={i} style={{ width: 120 + i * 52, height: 160 + i * 48 }} />
          ))}
        </div>
      </section>
      <section className="login-content">
        <form className="login-form" onSubmit={submit}>
          <h1>管理员登录</h1>
          <p className="intro">使用管理员账号登录方庭管理台。</p>
          {notice && (
            <p className="notice" role="status">
              {notice}
            </p>
          )}
          {error && (
            <p className="error" role="alert">
              {error}
            </p>
          )}
          <label>
            用户名
            <input
              name="username"
              autoComplete="username"
              required
              placeholder="输入管理员用户名"
            />
          </label>
          <label htmlFor="login-password">密码</label>
          <div className="password-field">
            <input
              id="login-password"
              name="password"
              autoComplete="current-password"
              type={showPassword ? 'text' : 'password'}
              required
              placeholder="输入密码"
            />
            <button
              type="button"
              aria-label={showPassword ? '隐藏密码' : '显示密码'}
              onClick={() => setShowPassword(!showPassword)}
            >
              {showPassword ? '隐藏' : '显示'}
            </button>
          </div>
          <button disabled={busy} className="primary login-submit">
            {busy ? '登录中…' : '登录'}
            <span aria-hidden="true">→</span>
          </button>
        </form>
      </section>
    </main>
  )
}
