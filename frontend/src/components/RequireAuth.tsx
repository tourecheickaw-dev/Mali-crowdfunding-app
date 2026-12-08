import type { ReactNode } from 'react'
import { Navigate, useLocation } from 'react-router-dom'
import { useAuth } from '../AuthContext'

// Mode développement local : si VITE_DEV_ORGANIZER_ID existe, on ne demande pas de connexion.
// import.meta.env.DEV vaut toujours "false" dans le site en ligne : ce raccourci n'y existe pas.
const DEV_BYPASS = import.meta.env.DEV && Boolean(import.meta.env.VITE_DEV_ORGANIZER_ID)

export default function RequireAuth({ children }: { children: ReactNode }) {
  const { user, loading } = useAuth()
  const location = useLocation()

  if (DEV_BYPASS) return <>{children}</>

  if (loading) {
    return (
      <div className="flex justify-center py-24" role="status" aria-label="Chargement">
        <span className="h-8 w-8 animate-spin rounded-full border-4 border-gray-200 border-t-gray-900" />
      </div>
    )
  }

  if (!user) return <Navigate to="/connexion" replace state={{ from: location.pathname }} />

  return <>{children}</>
}
