export class APIError extends Error {
  constructor(
    message: string,
    public readonly status: number
  ) {
    super(message)
  }
}

export async function request<T>(
  path: string,
  { method = 'GET', body, signal }: { method?: string; body?: unknown; signal?: AbortSignal } = {}
): Promise<T> {
  const response = await fetch('/api' + path, {
    method,
    credentials: 'same-origin',
    signal,
    headers: body === undefined ? undefined : { 'Content-Type': 'application/json' },
    body: body === undefined ? undefined : JSON.stringify(body)
  })

  if (response.status === 204) return undefined as T
  const payload = await response.json().catch(() => null)
  if (!response.ok) {
    if (response.status === 401 && path !== '/auth/login' && path !== '/auth/me') {
      window.dispatchEvent(new Event('session-expired'))
    }
    throw new APIError(payload?.error || '服务暂时无法响应，请稍后重试。', response.status)
  }
  if (!payload || !('data' in payload)) throw new Error('接口返回的数据格式有误。')
  return payload.data as T
}

export function errorMessage(error: unknown) {
  if (error instanceof TypeError) return '无法连接服务，请检查网络后重试。'
  return error instanceof Error ? error.message : '操作失败，请重试。'
}
