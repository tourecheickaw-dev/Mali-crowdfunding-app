import { useCallback, useRef, useState, type FormEvent } from 'react'
import { Eye, EyeOff, ShieldCheck } from 'lucide-react'
import { ApiError } from '../api'
import { errorMessage, reauthenticate } from '../auth'

/**
- Sensitive actions (adding or changing a payout account...).
 *
- Usage:
-   const { run, dialog } = useStepUp()
-   await run(() => api('/me/payout-accounts', { method: 'POST', body: ... }))
-   ... and render {dialog} somewhere in the page.
 *
- If the server responds with "recent_login_required", a modal prompts for the PIN,
- then the action is automatically retried. Otherwise nothing changes for the user.
 */
export function useStepUp() {
  const [open, setOpen] = useState(false)
  const [pin, setPin] = useState('')
  const [show, setShow] = useState(false)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const waiting = useRef<{ done: () => void; cancel: () => void } | null>(null)

  const ask = useCallback(
    () =>
      new Promise<void>((resolve, reject) => {
        setPin('')
        setShow(false)
        setError('')
        setOpen(true)
        waiting.current = { done: resolve, cancel: () => reject(new Error('Action annulée.')) }
      }),
    [],
  )

  const run = useCallback(
    async <T,>(action: () => Promise<T>): Promise<T> => {
      try {
        return await action()
      } catch (e) {
        if (!(e instanceof ApiError) || e.code !== 'recent_login_required') throw e
      }
      await ask()
      return action()
    },
    [ask],
  )

  function close(confirmed: boolean) {
    setOpen(false)
    const w = waiting.current
    waiting.current = null
    if (confirmed) w?.done()
    else w?.cancel()
  }

  async function submit(e: FormEvent) {
    e.preventDefault()
    if (!/^\d{6}$/.test(pin)) {
      setError('Ton PIN a 6 chiffres.')
      return
    }
    setBusy(true)
    setError('')
    try {
      await reauthenticate(pin)
      close(true)
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setBusy(false)
    }
  }

  const dialog = open ? (
    <div
      className="fixed inset-0 z-50 flex items-end justify-center bg-black/50 p-4 sm:items-center"
      role="dialog"
      aria-modal="true"
      aria-labelledby="stepup-title"
    >
      <form onSubmit={submit} noValidate className="w-full max-w-sm rounded-3xl bg-white p-6 shadow-xl">
        <div className="mb-4 flex flex-col items-center text-center">
          <div className="mb-3 flex h-14 w-14 items-center justify-center rounded-2xl bg-brand-50 text-brand-700">
            <ShieldCheck className="h-7 w-7" aria-hidden />
          </div>
          <h2 id="stepup-title" className="text-xl font-extrabold text-gray-900">
            Entre ton PIN
          </h2>
          <p className="mt-1 text-gray-600">Pour ta sécurité, confirme que c'est bien toi.</p>
        </div>

        <div className="relative">
          <input
            autoFocus
            type={show ? 'text' : 'password'}
            inputMode="numeric"
            autoComplete="current-password"
            maxLength={6}
            value={pin}
            onChange={(e) => setPin(e.target.value.replace(/\D/g, ''))}
            placeholder="······"
            aria-label="PIN à 6 chiffres"
            className="h-14 w-full rounded-2xl border-2 border-gray-200 bg-white px-4 pr-14 text-center text-2xl font-bold tracking-[0.35em] text-gray-900 placeholder:text-gray-400 transition focus:border-brand-600 focus:outline-none focus:ring-4 focus:ring-brand-100"
          />
          <button
            type="button"
            onClick={() => setShow((v) => !v)}
            aria-label={show ? 'Cacher le PIN' : 'Voir le PIN'}
            className="absolute right-2 top-1/2 -translate-y-1/2 rounded-full p-2.5 text-gray-500 hover:bg-gray-100"
          >
            {show ? <EyeOff className="h-5 w-5" /> : <Eye className="h-5 w-5" />}
          </button>
        </div>

        {error && (
          <p role="alert" className="mt-3 rounded-2xl bg-red-50 px-4 py-3 text-sm font-medium text-red-700">
            {error}
          </p>
        )}

        <button
          type="submit"
          disabled={busy}
          className="mt-4 flex h-14 w-full items-center justify-center rounded-full bg-gray-900 text-base font-bold text-white transition hover:bg-black active:scale-[0.98] disabled:cursor-not-allowed disabled:opacity-50"
        >
          {busy ? 'Vérification…' : 'Confirmer'}
        </button>
        <button
          type="button"
          onClick={() => close(false)}
          className="mt-2 h-12 w-full rounded-full font-semibold text-gray-700 hover:bg-gray-100"
        >
          Annuler
        </button>
      </form>
    </div>
  ) : null

  return { run, dialog }
}