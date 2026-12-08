import { createContext, useContext, useEffect, useMemo, useState, type ReactNode } from 'react'
import { loadUser, signIn as cognitoSignIn, signOutUser, type AuthUser } from './auth'

type AuthCtx = {
  user: AuthUser | null
  loading: boolean
  signIn: (phone: string, pin: string) => Promise<void>
  signOut: () => void
}

const Ctx = createContext<AuthCtx | null>(null)

export function AuthProvider({ children }: { children: ReactNode }) {
  const [user, setUser] = useState<AuthUser | null>(null)
  const [loading, setLoading] = useState(true)

  // Au chargement du site : on regarde si la personne est déjà connectée (session d'1 an)
  useEffect(() => {
    let alive = true
    loadUser().then((u) => {
      if (!alive) return
      setUser(u)
      setLoading(false)
    })
    return () => {
      alive = false
    }
  }, [])

  const value = useMemo<AuthCtx>(
    () => ({
      user,
      loading,
      signIn: async (phone, pin) => {
        setUser(await cognitoSignIn(phone, pin))
      },
      signOut: () => {
        signOutUser()
        setUser(null)
      },
    }),
    [user, loading],
  )

  return <Ctx.Provider value={value}>{children}</Ctx.Provider>
}

export function useAuth(): AuthCtx {
  const c = useContext(Ctx)
  if (!c) throw new Error('useAuth doit être utilisé dans <AuthProvider>')
  return c
}
