import {
  AuthenticationDetails,
  CognitoUser,
  CognitoUserAttribute,
  CognitoUserPool,
  type CognitoUserSession,
} from 'amazon-cognito-identity-js'

// ---------------------------------------------------------------------------
// Configuration (ces deux identifiants sont publics, ce ne sont pas des secrets)
// ---------------------------------------------------------------------------
const POOL_ID = import.meta.env.VITE_COGNITO_USER_POOL_ID as string | undefined
const CLIENT_ID = import.meta.env.VITE_COGNITO_CLIENT_ID as string | undefined

export const authConfigured = Boolean(POOL_ID && CLIENT_ID)

export class AuthError extends Error {
  code: string
  constructor(code: string, message: string) {
    super(message)
    this.code = code
  }
}

const pool: CognitoUserPool | null =
  POOL_ID && CLIENT_ID ? new CognitoUserPool({ UserPoolId: POOL_ID, ClientId: CLIENT_ID }) : null

function needPool(): CognitoUserPool {
  if (!pool) throw new AuthError('NotConfigured', "La connexion n'est pas encore configurée.")
  return pool
}

function userFor(username: string): CognitoUser {
  return new CognitoUser({ Username: username, Pool: needPool() })
}

// ---------------------------------------------------------------------------
// Pays et numéros de téléphone
// ---------------------------------------------------------------------------
export const COUNTRIES = [
  { code: '+223', name: 'Mali' },
  { code: '+221', name: 'Sénégal' },
  { code: '+225', name: "Côte d'Ivoire" },
  { code: '+226', name: 'Burkina Faso' },
  { code: '+227', name: 'Niger' },
  { code: '+228', name: 'Togo' },
  { code: '+229', name: 'Bénin' },
  
  { code: '+49', name: 'Allemagne' },
  
  
] as const

/** Transforme "70 12 34 56" + "+223" en "+22370123456". Renvoie null si le numéro est invalide. */
export function toE164(country: string, local: string): string | null {
  let digits = local.replace(/\D/g, '')
  const cc = country.replace('+', '')
  // La personne a tapé l'indicatif dans le champ (ex: "223 70 12 34 56")
  if (digits.startsWith(cc) && digits.length >= cc.length + 8) digits = digits.slice(cc.length)
  digits = digits.replace(/^0+/, '')
  if (digits.length < 6 || digits.length > 12) return null
  return country + digits
}

/** PIN trop facile à deviner : 000000, 123456, 654321, 111111... */
export function isWeakPin(pin: string): boolean {
  if (/^(\d)\1{5}$/.test(pin)) return true
  if ('01234567890'.includes(pin) || '09876543210'.includes(pin)) return true
  return ['123123', '112233', '121212', '000123'].includes(pin)
}

// ---------------------------------------------------------------------------
// Messages d'erreur en français
// ---------------------------------------------------------------------------
const MESSAGES: Record<string, string> = {
  UsernameExistsException: 'Ce numéro a déjà un compte. Connecte-toi.',
  NotAuthorizedException: 'Numéro ou PIN incorrect.',
  UserNotFoundException: 'Aucun compte avec ce numéro.',
  UserNotConfirmedException: "Ton numéro n'est pas encore confirmé.",
  CodeMismatchException: 'Code incorrect. Vérifie ton SMS.',
  ExpiredCodeException: 'Ce code a expiré. Demande un nouveau code.',
  LimitExceededException: "Trop d'essais. Réessaie dans quelques minutes.",
  TooManyRequestsException: "Trop d'essais. Réessaie dans quelques minutes.",
  TooManyFailedAttemptsException: "Trop d'essais. Réessaie dans quelques minutes.",
  InvalidPasswordException: 'Le PIN doit avoir 6 chiffres.',
  InvalidParameterException: 'Numéro ou PIN invalide.',
  CodeDeliveryFailureException: "Impossible d'envoyer le SMS à ce numéro.",
  NetworkError: 'Pas de connexion. Vérifie ton internet.',
}

function toAuthError(e: unknown): AuthError {
  if (e instanceof AuthError) return e
  const err = e as { code?: string; name?: string; message?: string }
  let code = err.code ?? err.name ?? 'Unknown'
  const raw = err.message ?? ''
  if (code === 'NotAuthorizedException' && /attempts exceeded/i.test(raw)) code = 'LimitExceededException'
  if (/network/i.test(raw) && !MESSAGES[code]) code = 'NetworkError'
  return new AuthError(code, MESSAGES[code] ?? 'Une erreur est survenue. Réessaie.')
}

export function errorMessage(e: unknown): string {
  return toAuthError(e).message
}

// ---------------------------------------------------------------------------
// Session
// ---------------------------------------------------------------------------
export type AuthUser = { sub: string; phone: string }

function currentSession(): Promise<CognitoUserSession | null> {
  return new Promise((resolve) => {
    const u = pool?.getCurrentUser()
    if (!u) return resolve(null)
    // getSession renouvelle tout seul le jeton avec le "refresh token" (valable 1 an)
    u.getSession((err: Error | null, s: CognitoUserSession | null) => {
      resolve(err || !s || !s.isValid() ? null : s)
    })
  })
}

function toUser(s: CognitoUserSession, fallbackPhone = ''): AuthUser {
  const p = s.getIdToken().payload as { sub: string; phone_number?: string }
  return { sub: p.sub, phone: p.phone_number ?? fallbackPhone }
}

export async function loadUser(): Promise<AuthUser | null> {
  try {
    const s = await currentSession()
    return s ? toUser(s) : null
  } catch {
    return null
  }
}

/** Jeton à envoyer au backend dans l'en-tête Authorization. */
export async function getIdToken(): Promise<string | null> {
  try {
    const s = await currentSession()
    return s ? s.getIdToken().getJwtToken() : null
  } catch {
    return null
  }
}

export function signOutUser(): void {
  pool?.getCurrentUser()?.signOut()
}

// ---------------------------------------------------------------------------
// Inscription, connexion, PIN oublié
// ---------------------------------------------------------------------------
export function signUp(phone: string, pin: string): Promise<void> {
  return new Promise((resolve, reject) => {
    try {
      const attrs = [new CognitoUserAttribute({ Name: 'phone_number', Value: phone })]
      needPool().signUp(phone, pin, attrs, [], (err) => (err ? reject(toAuthError(err)) : resolve()))
    } catch (e) {
      reject(toAuthError(e))
    }
  })
}

export function confirmSignUp(phone: string, code: string): Promise<void> {
  return new Promise((resolve, reject) => {
    try {
      userFor(phone).confirmRegistration(code, true, (err) => (err ? reject(toAuthError(err)) : resolve()))
    } catch (e) {
      reject(toAuthError(e))
    }
  })
}

export function resendCode(phone: string): Promise<void> {
  return new Promise((resolve, reject) => {
    try {
      userFor(phone).resendConfirmationCode((err) => (err ? reject(toAuthError(err)) : resolve()))
    } catch (e) {
      reject(toAuthError(e))
    }
  })
}

export function signIn(phone: string, pin: string): Promise<AuthUser> {
  return new Promise((resolve, reject) => {
    try {
      const details = new AuthenticationDetails({ Username: phone, Password: pin })
      userFor(phone).authenticateUser(details, {
        onSuccess: (s) => resolve(toUser(s, phone)),
        onFailure: (err) => reject(toAuthError(err)),
        newPasswordRequired: () => reject(new AuthError('NewPasswordRequired', 'Connexion impossible. Contacte-nous.')),
        mfaRequired: () => reject(new AuthError('MfaRequired', 'Connexion impossible. Contacte-nous.')),
      })
    } catch (e) {
      reject(toAuthError(e))
    }
  })
}

/** PIN oublié, étape 1 : envoie un code par SMS. */
export function startPinReset(phone: string): Promise<void> {
  return new Promise((resolve, reject) => {
    try {
      userFor(phone).forgotPassword({
        onSuccess: () => resolve(),
        onFailure: (err) => reject(toAuthError(err)),
      })
    } catch (e) {
      reject(toAuthError(e))
    }
  })
}

/** PIN oublié, étape 2 : code reçu + nouveau PIN. */
export function finishPinReset(phone: string, code: string, newPin: string): Promise<void> {
  return new Promise((resolve, reject) => {
    try {
      userFor(phone).confirmPassword(code, newPin, {
        onSuccess: () => resolve(),
        onFailure: (err) => reject(toAuthError(err)),
      })
    } catch (e) {
      reject(toAuthError(e))
    }
  })
}

/**
- Prompts for the PIN again for a sensitive action (payout account...).
- Creates a brand-new session: the server then sees that the PIN was just entered.
 */
export function reauthenticate(pin: string): Promise<void> {
  return new Promise((resolve, reject) => {
    try {
      const user = needPool().getCurrentUser()
      if (!user) return reject(new AuthError('NotAuthorizedException', 'Reconnecte-toi pour continuer.'))
      const details = new AuthenticationDetails({ Username: user.getUsername(), Password: pin })
      user.authenticateUser(details, {
        onSuccess: () => resolve(),
        onFailure: (err) => {
          const e = toAuthError(err)
          reject(e.code === 'NotAuthorizedException' ? new AuthError(e.code, 'PIN incorrect.') : e)
        },
        newPasswordRequired: () => reject(new AuthError('NewPasswordRequired', 'Action impossible. Contacte-nous.')),
        mfaRequired: () => reject(new AuthError('MfaRequired', 'Action impossible. Contacte-nous.')),
      })
    } catch (e) {
      reject(toAuthError(e))
    }
  })
}