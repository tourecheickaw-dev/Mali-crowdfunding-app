import { getIdToken } from './auth'

const API: string = import.meta.env.VITE_API_URL
const DEV_ORGANIZER_ID: string | undefined = import.meta.env.VITE_DEV_ORGANIZER_ID

/** Error returned by the server. `code` allows reacting to it (e.g. "recent_login_required"). */
export class ApiError extends Error {
  status: number
  code: string
  constructor(status: number, code: string, message: string) {
    super(message)
    this.status = status
    this.code = code
  }
}

export async function api<T>(path: string, options: RequestInit = {}): Promise<T> {
  const devHeaders: Record<string, string> = DEV_ORGANIZER_ID
    ? { 'X-Dev-Organizer-ID': DEV_ORGANIZER_ID }
    : {}

  // If the user is signed in, send their Cognito token to the backend
  const token = await getIdToken()
  const authHeaders: Record<string, string> = token ? { Authorization: `Bearer ${token}` } : {}

  const res = await fetch(API + path, {
    ...options,
    headers: {
      'Content-Type': 'application/json',
      ...devHeaders,
      ...authHeaders,
      ...(options.headers ?? {}),
    },
  })
  const data = await res.json().catch(() => ({}))
  if (!res.ok) {
    const d = data as { error?: string; code?: string }
    throw new ApiError(res.status, d.code ?? '', d.error ?? 'An error occurred')
  }
  return data as T
}

export const fcfa = (n?: number): string =>
  new Intl.NumberFormat('fr-FR').format(n ?? 0) + ' FCFA'