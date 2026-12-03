import { useEffect, useState, type FormEvent } from 'react'
import { useOutletContext } from 'umi'
import { Avatar } from '../../components/Identity'
import { listUsers } from '../../services/users'
import type { DirectoryQuery, User } from '../../types/user'
import { errorMessage } from '../../utils/http'
import UserDialog, { type DialogAction } from './UserDialog'

const dateFormat = new Intl.DateTimeFormat('zh-CN', {
  year: 'numeric',
  month: '2-digit',
  day: '2-digit'
})
const initialQuery: DirectoryQuery = { q: '', status: '', page: 1, pageSize: 10 }

export interface UsersContext {
  current: User
  onCurrentChange: (user: User) => void
  onPasswordChanged: () => void
}

export default function Users() {
  const { current, onCurrentChange, onPasswordChanged } = useOutletContext<UsersContext>()
  const [query, setQuery] = useState(initialQuery)
  const [keyword, setKeyword] = useState('')
  const [result, setResult] = useState<{ items: User[]; total: number } | null>(null)
  const [version, setVersion] = useState(0)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const [action, setAction] = useState<DialogAction | null>(null)

  useEffect(() => {
    const controller = new AbortController()
    setResult(null)
    setError('')
    listUsers(query, controller.signal)
      .then((data) => {
        if (controller.signal.aborted) return
        const lastPage = Math.max(1, Math.ceil(data.total / query.pageSize))
        if (query.page > lastPage) setQuery({ ...query, page: lastPage })
        else setResult(data)
      })
      .catch((reason) => {
        if (!controller.signal.aborted) setError(errorMessage(reason))
      })
    return () => controller.abort()
  }, [query, version])

  function search(event: FormEvent<HTMLFormElement>) {
    event.preventDefault()
    setQuery({ ...query, q: keyword.trim(), page: 1 })
  }

  function saved(message: string, user?: User, passwordChanged?: boolean) {
    setAction(null)
    if (user?.id === current.id) {
      if (passwordChanged) return onPasswordChanged()
      onCurrentChange(user)
    }
    setNotice(message)
    setVersion((value) => value + 1)
  }

  const totalPages = result ? Math.max(1, Math.ceil(result.total / query.pageSize)) : 1

  return (
    <>
      <div className="page-heading">
        <div>
          <h1>用户管理</h1>
          <p>查看用户资料，管理账号状态与密码。</p>
        </div>
        <button className="primary" onClick={() => setAction({ kind: 'create' })}>
          <span className="add-sign" aria-hidden="true">
            ＋
          </span>
          新增用户
        </button>
      </div>
      {notice && (
        <p className="notice" role="status">
          {notice}
          <button aria-label="关闭提示" onClick={() => setNotice('')}>
            ×
          </button>
        </p>
      )}
      <section className="directory" aria-labelledby="directory-title">
        <header className="directory-heading">
          <h2 id="directory-title">用户列表</h2>
          {result && <span className="count">{result.total} 位</span>}
        </header>
        <div className="filters">
          <form className="search" onSubmit={search}>
            <span className="search-icon" aria-hidden="true" />
            <input
              aria-label="搜索用户名或显示名称"
              type="search"
              placeholder="搜索用户名或显示名称"
              value={keyword}
              onChange={(e) => setKeyword(e.target.value)}
            />
            <button type="submit">查询</button>
          </form>
          <select
            aria-label="筛选账号状态"
            value={query.status}
            onChange={(e) =>
              setQuery({ ...query, status: e.target.value as DirectoryQuery['status'], page: 1 })
            }
          >
            <option value="">全部状态</option>
            <option value="active">已启用</option>
            <option value="disabled">已禁用</option>
          </select>
          {(query.q || query.status) && (
            <button
              className="reset"
              onClick={() => {
                setKeyword('')
                setQuery(initialQuery)
              }}
            >
              清除筛选
            </button>
          )}
        </div>
        <div className="table-scroll" role="region" aria-label="用户列表" tabIndex={0}>
          <table>
            <thead>
              <tr>
                <th>用户</th>
                <th>账号状态</th>
                <th>创建日期</th>
                <th className="actions-head">操作</th>
              </tr>
            </thead>
            <tbody>
              {result?.items.map((user) => (
                <tr key={user.id}>
                  <td>
                    <div className="user-cell">
                      <Avatar name={user.displayName} id={user.id} />
                      <div>
                        <strong>
                          {user.displayName}
                          {user.id === current.id && <span className="self">我</span>}
                        </strong>
                        <small>{user.username}</small>
                      </div>
                    </div>
                  </td>
                  <td>
                    <span className={'status ' + user.status}>
                      {user.status === 'active' ? '已启用' : '已禁用'}
                    </span>
                  </td>
                  <td>
                    <time dateTime={user.createdAt}>
                      {dateFormat.format(new Date(user.createdAt))}
                    </time>
                  </td>
                  <td>
                    <div className="row-actions">
                      <button
                        onClick={() => setAction({ kind: 'edit', user })}
                        aria-label={'编辑 ' + user.username}
                      >
                        编辑
                      </button>
                      <button
                        disabled={user.id === current.id}
                        onClick={() => setAction({ kind: 'delete', user })}
                        aria-label={'删除 ' + user.username}
                      >
                        删除
                      </button>
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        {error ? (
          <div className="table-state">
            <p className="error" role="alert">
              {error}
            </p>
            <button onClick={() => setVersion(version + 1)}>重新加载</button>
          </div>
        ) : !result ? (
          <p className="table-state" role="status">
            正在加载用户…
          </p>
        ) : (
          result.items.length === 0 && (
            <p className="table-state" role="status">
              {query.q || query.status ? '未找到符合条件的用户。' : '暂无用户记录。'}
            </p>
          )
        )}
        {result && (
          <footer className="pagination">
            <span>共 {result.total} 条记录</span>
            <div>
              <button
                disabled={query.page <= 1}
                aria-label="上一页"
                onClick={() => setQuery({ ...query, page: query.page - 1 })}
              >
                ‹
              </button>
              <span>
                {query.page} / {totalPages}
              </span>
              <button
                disabled={query.page >= totalPages}
                aria-label="下一页"
                onClick={() => setQuery({ ...query, page: query.page + 1 })}
              >
                ›
              </button>
            </div>
          </footer>
        )}
      </section>
      {action && (
        <UserDialog
          currentId={current.id}
          action={action}
          onClose={() => setAction(null)}
          onSuccess={saved}
        />
      )}
    </>
  )
}
