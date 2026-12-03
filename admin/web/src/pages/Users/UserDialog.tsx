import { useEffect, useRef, useState, type FormEvent } from 'react'
import { createUser, deleteUser, updateUser } from '../../services/users'
import type { User, UserChanges, UserStatus } from '../../types/user'
import { errorMessage } from '../../utils/http'

export type DialogAction = { kind: 'create' } | { kind: 'edit' | 'delete'; user: User }

interface Props {
  action: DialogAction
  currentId: number
  onClose: () => void
  onSuccess: (message: string, user?: User, passwordChanged?: boolean) => void
}

export default function UserDialog({ action, currentId, onClose, onSuccess }: Props) {
  const ref = useRef<HTMLDialogElement>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const user = action.kind === 'create' ? undefined : action.user
  const removing = action.kind === 'delete'
  const title = removing ? '删除用户' : user ? '编辑用户' : '新增用户'

  useEffect(() => {
    const dialog = ref.current!
    dialog.showModal()
    dialog.querySelector<HTMLElement>('[data-initial-focus="true"]')?.focus()
    return () => dialog.close()
  }, [])

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    setError('')
    const form = new FormData(event.currentTarget)
    setBusy(true)
    try {
      if (action.kind === 'delete') {
        await deleteUser(action.user.id)
        onSuccess('已删除用户「' + action.user.username + '」。')
        return
      }

      const displayName = String(form.get('displayName')).trim()
      const password = String(form.get('password') ?? '')
      const status = String(form.get('status') ?? user?.status) as UserStatus
      if (!displayName || Array.from(displayName).length > 64)
        throw new Error('显示名称需为 1–64 个字符。')
      if (password || !user) {
        const bytes = new TextEncoder().encode(password).length
        if (bytes < 8 || bytes > 72) throw new Error('密码需为 8–72 个 UTF-8 字节。')
      }

      if (user) {
        const changes: UserChanges = {}
        if (displayName !== user.displayName) changes.displayName = displayName
        if (status !== user.status) changes.status = status
        if (password) changes.password = password
        if (Object.keys(changes).length === 0) {
          onClose()
          return
        }

        const updated = await updateUser(user.id, changes)
        onSuccess('已更新用户「' + updated.username + '」。', updated, Boolean(password))
      } else {
        const created = await createUser({
          username: String(form.get('username')).trim(),
          displayName,
          password,
          status
        })
        onSuccess('已新增用户「' + created.username + '」。')
      }
    } catch (reason) {
      setError(errorMessage(reason))
    } finally {
      setBusy(false)
    }
  }

  return (
    <dialog
      ref={ref}
      className="dialog"
      aria-labelledby="dialog-title"
      onCancel={(event) => {
        event.preventDefault()
        if (!busy) onClose()
      }}
    >
      <form onSubmit={submit}>
        <header>
          <h2 id="dialog-title">{title}</h2>
          <button
            className="icon-btn"
            type="button"
            disabled={busy}
            onClick={onClose}
            aria-label="关闭弹窗"
          >
            ×
          </button>
        </header>
        {removing ? (
          <p className="dialog-body">
            确定删除「{user!.displayName}」的用户记录（{user!.username}）？删除后无法恢复。
          </p>
        ) : (
          <div className="dialog-fields">
            <label>
              用户名
              <input
                name="username"
                data-initial-focus={!user}
                onBlur={(event) => {
                  event.target.value = event.target.value.trim()
                }}
                autoComplete="off"
                required
                defaultValue={user?.username}
                disabled={!!user}
                pattern="[A-Za-z0-9_.\-]{3,32}"
                title="3–32 位字母、数字、点、下划线或连字符"
                placeholder="例如 lin.yu"
              />
            </label>
            <label>
              显示名称
              <input
                name="displayName"
                data-initial-focus={!!user}
                autoComplete="off"
                required
                defaultValue={user?.displayName}
                placeholder="输入显示名称"
              />
            </label>
            <label>
              {user ? '新密码' : '密码'}
              <input
                type="password"
                name="password"
                required={!user}
                autoComplete="new-password"
                placeholder={user ? '留空以保留当前密码' : '8–72 个 UTF-8 字节'}
              />
            </label>
            <label>
              账号状态
              <select
                name="status"
                defaultValue={user?.status ?? 'active'}
                disabled={user?.id === currentId}
              >
                <option value="active">启用</option>
                <option value="disabled">禁用</option>
              </select>
            </label>
          </div>
        )}
        {error && (
          <p role="alert" className="error">
            {error}
          </p>
        )}
        <footer>
          <button data-initial-focus={removing} type="button" disabled={busy} onClick={onClose}>
            取消
          </button>
          <button className={removing ? 'danger' : 'primary'} disabled={busy}>
            {busy ? '处理中…' : removing ? '确认删除' : '保存'}
          </button>
        </footer>
      </form>
    </dialog>
  )
}
