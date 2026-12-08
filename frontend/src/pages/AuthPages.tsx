import { useCallback, useEffect, useRef, useState, type FormEvent, type ReactNode } from 'react'
import { Link, Navigate, useLocation, useNavigate } from 'react-router-dom'
import { Eye, EyeOff, KeyRound, ShieldCheck, Smartphone, UserRound } from 'lucide-react'
import { useAuth } from '../AuthContext'
import {
  AuthError,
  COUNTRIES,
  confirmSignUp,
  errorMessage,
  finishPinReset,
  isWeakPin,
  resendCode,
  signUp,
  startPinReset,
  toE164,
} from '../auth'

type LocState = { from?: string; notice?: string; confirmPhone?: string } | null

// ---------------------------------------------------------------------------
// Petits morceaux d'interface partagés
// ---------------------------------------------------------------------------
const labelCls = 'mb-1.5 block text-sm font-semibold text-gray-800'
const inputCls =
  'h-14 w-full rounded-2xl border-2 border-gray-200 bg-white px-4 text-lg text-gray-900 placeholder:text-gray-400 transition focus:border-brand-600 focus:outline-none focus:ring-4 focus:ring-brand-100'
const primaryBtn =
  'flex h-14 w-full items-center justify-center gap-2 rounded-full bg-gray-900 text-base font-bold text-white transition hover:bg-black active:scale-[0.98] disabled:cursor-not-allowed disabled:opacity-50'
const linkCls = 'font-semibold text-brand-700 underline-offset-2 hover:underline'

function AuthCard({
  icon,
  title,
  subtitle,
  children,
  footer,
}: {
  icon: ReactNode
  title: string
  subtitle?: ReactNode
  children: ReactNode
  footer?: ReactNode
}) {
  return (
    <div className="mx-auto w-full max-w-md py-8 sm:py-14">
      <div className="rounded-3xl border border-gray-200 bg-white p-6 shadow-sm sm:p-8">
        <div className="mb-7 flex flex-col items-center text-center">
          <div className="mb-4 flex h-16 w-16 items-center justify-center rounded-2xl bg-brand-50 text-brand-700">
            {icon}
          </div>
          <h1 className="text-2xl font-extrabold tracking-tight text-gray-900">{title}</h1>
          {subtitle && <p className="mt-2 text-base text-gray-600">{subtitle}</p>}
        </div>
        {children}
      </div>
      {footer && <p className="mt-6 text-center text-gray-600">{footer}</p>}
    </div>
  )
}

function ErrorBox({ message }: { message: string }) {
  if (!message) return null
  return (
    <p role="alert" className="rounded-2xl bg-red-50 px-4 py-3 text-sm font-medium text-red-700">
      {message}
    </p>
  )
}

function NoticeBox({ message }: { message?: string }) {
  if (!message) return null
  return (
    <p role="status" className="mb-5 rounded-2xl bg-brand-50 px-4 py-3 text-sm font-medium text-brand-800">
      {message}
    </p>
  )
}

function Spinner() {
  return <span className="h-5 w-5 animate-spin rounded-full border-2 border-white/40 border-t-white" />
}

function SubmitButton({ busy, children }: { busy: boolean; children: ReactNode }) {
  return (
    <button type="submit" disabled={busy} className={primaryBtn}>
      {busy ? <Spinner /> : children}
    </button>
  )
}

function PhoneField({
  country,
  onCountry,
  local,
  onLocal,
}: {
  country: string
  onCountry: (v: string) => void
  local: string
  onLocal: (v: string) => void
}) {
  return (
    <div>
      <label htmlFor="phone" className={labelCls}>
        Numéro de téléphone
      </label>
      <select
        aria-label="Pays"
        value={country}
        onChange={(e) => onCountry(e.target.value)}
        className={inputCls + ' mb-2 text-base font-semibold'}
      >
        {COUNTRIES.map((c) => (
          <option key={c.code} value={c.code}>
            {c.name} ({c.code})
          </option>
        ))}
      </select>
      <div className="flex h-14 items-center rounded-2xl border-2 border-gray-200 bg-white transition focus-within:border-brand-600 focus-within:ring-4 focus-within:ring-brand-100">
        <span className="pl-4 pr-2 text-lg font-bold text-gray-500">{country}</span>
        <input
          id="phone"
          type="tel"
          inputMode="tel"
          autoComplete="tel-national"
          value={local}
          onChange={(e) => onLocal(e.target.value)}
          placeholder="70 12 34 56"
          className="h-full min-w-0 flex-1 bg-transparent pr-4 text-lg text-gray-900 placeholder:text-gray-400 focus:outline-none"
        />
      </div>
    </div>
  )
}

function PinField({
  id,
  label,
  value,
  onChange,
  autoComplete,
  hint,
}: {
  id: string
  label: string
  value: string
  onChange: (v: string) => void
  autoComplete: 'current-password' | 'new-password'
  hint?: string
}) {
  const [show, setShow] = useState(false)
  return (
    <div>
      <label htmlFor={id} className={labelCls}>
        {label}
      </label>
      <div className="relative">
        <input
          id={id}
          type={show ? 'text' : 'password'}
          inputMode="numeric"
          pattern="[0-9]*"
          maxLength={6}
          autoComplete={autoComplete}
          value={value}
          onChange={(e) => onChange(e.target.value.replace(/\D/g, '').slice(0, 6))}
          placeholder="••••••"
          className={inputCls + ' pr-14 text-center text-2xl font-bold tracking-[0.35em]'}
        />
        <button
          type="button"
          onClick={() => setShow(!show)}
          aria-label={show ? 'Cacher le PIN' : 'Voir le PIN'}
          className="absolute right-2 top-1/2 -translate-y-1/2 rounded-full p-2.5 text-gray-500 hover:bg-gray-100"
        >
          {show ? <EyeOff size={22} /> : <Eye size={22} />}
        </button>
      </div>
      {hint && <p className="mt-1.5 text-sm text-gray-500">{hint}</p>}
    </div>
  )
}

function CodeField({ value, onChange }: { value: string; onChange: (v: string) => void }) {
  return (
    <div>
      <label htmlFor="code" className={labelCls}>
        Code reçu par SMS
      </label>
      <input
        id="code"
        type="text"
        inputMode="numeric"
        pattern="[0-9]*"
        maxLength={6}
        autoComplete="one-time-code"
        value={value}
        onChange={(e) => onChange(e.target.value.replace(/\D/g, '').slice(0, 6))}
        placeholder="______"
        className={inputCls + ' text-center text-2xl font-bold tracking-[0.35em]'}
      />
    </div>
  )
}

/** Compte à rebours pour "Renvoyer le code" (évite les SMS en rafale). */
function useCooldown(seconds: number) {
  const [left, setLeft] = useState(0)
  useEffect(() => {
    if (left <= 0) return
    const t = setTimeout(() => setLeft(left - 1), 1000)
    return () => clearTimeout(t)
  }, [left])
  const start = useCallback(() => setLeft(seconds), [seconds])
  return { left, start }
}

// ---------------------------------------------------------------------------
// Connexion
// ---------------------------------------------------------------------------
export function Login() {
  const { user, loading, signIn } = useAuth()
  const navigate = useNavigate()
  const state = (useLocation().state ?? null) as LocState
  const [country, setCountry] = useState('+223')
  const [local, setLocal] = useState('')
  const [pin, setPin] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  if (!loading && user) return <Navigate to={state?.from ?? '/mon-espace'} replace />

  async function onSubmit(e: FormEvent) {
    e.preventDefault()
    setError('')
    const phone = toE164(country, local)
    if (!phone) return setError('Vérifie ton numéro de téléphone.')
    if (pin.length !== 6) return setError('Ton PIN a 6 chiffres.')
    setBusy(true)
    try {
      await signIn(phone, pin)
    } catch (err) {
      if (err instanceof AuthError && err.code === 'UserNotConfirmedException') {
        navigate('/inscription', { state: { confirmPhone: phone, from: state?.from } })
        return
      }
      setError(errorMessage(err))
    } finally {
      setBusy(false)
    }
  }

  return (
    <AuthCard
      icon={<UserRound size={30} />}
      title="Connexion"
      subtitle="Entre ton numéro et ton PIN."
      footer={
        <>
          Pas encore de compte ?{' '}
          <Link to="/inscription" state={state} className={linkCls}>
            Créer mon compte
          </Link>
        </>
      }
    >
      <NoticeBox message={state?.notice} />
      <form onSubmit={onSubmit} className="space-y-5" noValidate>
        <PhoneField country={country} onCountry={setCountry} local={local} onLocal={setLocal} />
        <PinField id="pin" label="PIN (6 chiffres)" value={pin} onChange={setPin} autoComplete="current-password" />
        <ErrorBox message={error} />
        <SubmitButton busy={busy}>Se connecter</SubmitButton>
        <p className="text-center">
          <Link to="/pin-oublie" className={linkCls}>
            PIN oublié ?
          </Link>
        </p>
      </form>
    </AuthCard>
  )
}

// ---------------------------------------------------------------------------
// Inscription (téléphone + PIN, puis code SMS)
// ---------------------------------------------------------------------------
export function Signup() {
  const { user, loading, signIn } = useAuth()
  const navigate = useNavigate()
  const state = (useLocation().state ?? null) as LocState
  const [step, setStep] = useState<'form' | 'confirm'>(state?.confirmPhone ? 'confirm' : 'form')
  const [country, setCountry] = useState('+223')
  const [local, setLocal] = useState('')
  const [pin, setPin] = useState('')
  const [pin2, setPin2] = useState('')
  const [accept, setAccept] = useState(false)
  const [phone, setPhone] = useState(state?.confirmPhone ?? '')
  const [code, setCode] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const { left, start } = useCooldown(30)

  // Arrivée depuis la page de connexion avec un numéro pas encore confirmé : on renvoie un code
  const resent = useRef(false)
  const comingFrom = state?.confirmPhone
  useEffect(() => {
    if (!comingFrom || resent.current) return
    resent.current = true
    resendCode(comingFrom)
      .then(start)
      .catch((err) => setError(errorMessage(err)))
  }, [comingFrom, start])

  if (!loading && user) return <Navigate to={state?.from ?? '/mon-espace'} replace />

  async function submitForm(e: FormEvent) {
    e.preventDefault()
    setError('')
    const p = toE164(country, local)
    if (!p) return setError('Vérifie ton numéro de téléphone.')
    if (pin.length !== 6) return setError('Ton PIN doit avoir 6 chiffres.')
    if (isWeakPin(pin)) return setError('Ce PIN est trop facile à deviner. Choisis-en un autre.')
    if (pin !== pin2) return setError('Les deux PIN ne sont pas identiques.')
    if (!accept) return setError('Accepte les conditions pour continuer.')
    setBusy(true)
    try {
      await signUp(p, pin)
      setPhone(p)
      setCode('')
      setStep('confirm')
      start()
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setBusy(false)
    }
  }

  async function submitCode(e: FormEvent) {
    e.preventDefault()
    setError('')
    if (code.length !== 6) return setError('Entre le code à 6 chiffres reçu par SMS.')
    setBusy(true)
    try {
      await confirmSignUp(phone, code)
    } catch (err) {
      setError(errorMessage(err))
      setBusy(false)
      return
    }
    // Numéro confirmé : on connecte directement la personne (si on a encore son PIN)
    try {
      if (!pin) throw new Error('no-pin')
      await signIn(phone, pin)
    } catch {
      navigate('/connexion', { state: { notice: 'Numéro confirmé. Connecte-toi avec ton PIN.', from: state?.from } })
    } finally {
      setBusy(false)
    }
  }

  async function resend() {
    setError('')
    try {
      await resendCode(phone)
      start()
    } catch (err) {
      setError(errorMessage(err))
    }
  }

  if (step === 'confirm') {
    return (
      <AuthCard
        icon={<Smartphone size={30} />}
        title="Confirme ton numéro"
        subtitle={
          <>
            Un SMS avec un code vient d'être envoyé au <strong className="text-gray-900">{phone}</strong>.
          </>
        }
        footer={
          <button type="button" onClick={() => setStep('form')} className={linkCls}>
            Changer de numéro
          </button>
        }
      >
        <form onSubmit={submitCode} className="space-y-5" noValidate>
          <CodeField value={code} onChange={setCode} />
          <ErrorBox message={error} />
          <SubmitButton busy={busy}>Confirmer</SubmitButton>
          <p className="text-center text-gray-600">
            Pas reçu ?{' '}
            <button
              type="button"
              onClick={resend}
              disabled={left > 0}
              className={linkCls + ' disabled:cursor-not-allowed disabled:text-gray-400 disabled:no-underline'}
            >
              {left > 0 ? `Renvoyer le code (${left} s)` : 'Renvoyer le code'}
            </button>
          </p>
        </form>
      </AuthCard>
    )
  }

  return (
    <AuthCard
      icon={<ShieldCheck size={30} />}
      title="Créer mon compte"
      subtitle="C'est gratuit et ça prend 1 minute."
      footer={
        <>
          Déjà un compte ?{' '}
          <Link to="/connexion" state={state} className={linkCls}>
            Se connecter
          </Link>
        </>
      }
    >
      <form onSubmit={submitForm} className="space-y-5" noValidate>
        <PhoneField country={country} onCountry={setCountry} local={local} onLocal={setLocal} />
        <PinField
          id="pin"
          label="Choisis ton PIN (6 chiffres)"
          value={pin}
          onChange={setPin}
          autoComplete="new-password"
          hint="6 chiffres que toi seul connais."
        />
        <PinField id="pin2" label="Confirme ton PIN" value={pin2} onChange={setPin2} autoComplete="new-password" />
        <label className="flex items-start gap-3 text-sm text-gray-700">
          <input
            type="checkbox"
            checked={accept}
            onChange={(e) => setAccept(e.target.checked)}
            className="mt-0.5 h-5 w-5 shrink-0 rounded accent-brand-600"
          />
          <span>
            J'accepte les{' '}
            <Link to="/conditions" className="font-semibold underline">
              conditions d'utilisation
            </Link>{' '}
            et la{' '}
            <Link to="/confidentialite" className="font-semibold underline">
              politique de confidentialité
            </Link>
            .
          </span>
        </label>
        <ErrorBox message={error} />
        <SubmitButton busy={busy}>Créer mon compte</SubmitButton>
      </form>
    </AuthCard>
  )
}

// ---------------------------------------------------------------------------
// PIN oublié : code par SMS, puis nouveau PIN
// ---------------------------------------------------------------------------
export function ForgotPin() {
  const navigate = useNavigate()
  const [step, setStep] = useState<'phone' | 'reset'>('phone')
  const [country, setCountry] = useState('+223')
  const [local, setLocal] = useState('')
  const [phone, setPhone] = useState('')
  const [code, setCode] = useState('')
  const [pin, setPin] = useState('')
  const [pin2, setPin2] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const { left, start } = useCooldown(30)

  async function sendCode(e: FormEvent) {
    e.preventDefault()
    setError('')
    const p = toE164(country, local)
    if (!p) return setError('Vérifie ton numéro de téléphone.')
    setBusy(true)
    try {
      await startPinReset(p)
      setPhone(p)
      setStep('reset')
      start()
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setBusy(false)
    }
  }

  async function resend() {
    setError('')
    try {
      await startPinReset(phone)
      start()
    } catch (err) {
      setError(errorMessage(err))
    }
  }

  async function saveNewPin(e: FormEvent) {
    e.preventDefault()
    setError('')
    if (code.length !== 6) return setError('Entre le code à 6 chiffres reçu par SMS.')
    if (pin.length !== 6) return setError('Ton nouveau PIN doit avoir 6 chiffres.')
    if (isWeakPin(pin)) return setError('Ce PIN est trop facile à deviner. Choisis-en un autre.')
    if (pin !== pin2) return setError('Les deux PIN ne sont pas identiques.')
    setBusy(true)
    try {
      await finishPinReset(phone, code, pin)
      navigate('/connexion', { state: { notice: 'PIN changé. Connecte-toi avec ton nouveau PIN.' } })
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setBusy(false)
    }
  }

  if (step === 'reset') {
    return (
      <AuthCard
        icon={<KeyRound size={30} />}
        title="Nouveau PIN"
        subtitle={
          <>
            Un code a été envoyé au <strong className="text-gray-900">{phone}</strong>.
          </>
        }
        footer={
          <Link to="/connexion" className={linkCls}>
            Retour à la connexion
          </Link>
        }
      >
        <form onSubmit={saveNewPin} className="space-y-5" noValidate>
          <CodeField value={code} onChange={setCode} />
          <PinField id="pin" label="Nouveau PIN (6 chiffres)" value={pin} onChange={setPin} autoComplete="new-password" />
          <PinField id="pin2" label="Confirme le nouveau PIN" value={pin2} onChange={setPin2} autoComplete="new-password" />
          <ErrorBox message={error} />
          <SubmitButton busy={busy}>Enregistrer mon PIN</SubmitButton>
          <p className="text-center text-gray-600">
            Pas reçu ?{' '}
            <button
              type="button"
              onClick={resend}
              disabled={left > 0}
              className={linkCls + ' disabled:cursor-not-allowed disabled:text-gray-400 disabled:no-underline'}
            >
              {left > 0 ? `Renvoyer le code (${left} s)` : 'Renvoyer le code'}
            </button>
          </p>
        </form>
      </AuthCard>
    )
  }

  return (
    <AuthCard
      icon={<KeyRound size={30} />}
      title="PIN oublié"
      subtitle="On t'envoie un code par SMS pour en choisir un nouveau."
      footer={
        <Link to="/connexion" className={linkCls}>
          Retour à la connexion
        </Link>
      }
    >
      <form onSubmit={sendCode} className="space-y-5" noValidate>
        <PhoneField country={country} onCountry={setCountry} local={local} onLocal={setLocal} />
        <ErrorBox message={error} />
        <SubmitButton busy={busy}>Recevoir le code</SubmitButton>
      </form>
    </AuthCard>
  )
}
