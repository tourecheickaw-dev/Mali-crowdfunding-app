import { Routes, Route } from 'react-router-dom'
import type { ReactNode } from 'react'
import Header from './components/Header'
import Footer from './components/Footer'
import Home from './pages/Home'
import Explore from './pages/Explore'
import CampaignPage from './pages/CampaignPage'
import NotFound from './pages/NotFound'
import DonatePage from './pages/DonatePage'
import CreateCampaignPage from './pages/CreateCampaignPage'
import MyCampaignsPage from './pages/MyCampaignsPage'
import OrganizerLayout from './pages/OraganizerLayout'
import MessagesPage from './pages/MessagesPage'
import PayoutPage from './pages/PayoutPage'
import ComingSoon from './pages/ComingSoon'
import { Login, Signup, ForgotPin } from './pages/AuthPages'
import { About, Terms, Privacy, LegalNotice, Contact } from './pages/InfoPages'
import InstallPrompt from './components/InstallPrompt'
import RequireAuth from './components/RequireAuth'
import { AuthProvider } from './AuthContext'

// true seulement si VITE_VITRINE=true (Vercel). En local : app complète.
export const VITRINE = import.meta.env.VITE_VITRINE === 'true'

// En mode vitrine, les pages qui ont besoin du backend affichent "Bientôt disponible"
function Gate({ children }: { children: ReactNode }) {
  return VITRINE ? <ComingSoon /> : <>{children}</>
}

// Page réservée aux personnes connectées (organisateurs)
function Private({ children }: { children: ReactNode }) {
  return (
    <Gate>
      <RequireAuth>{children}</RequireAuth>
    </Gate>
  )
}

export default function App() {
  return (
    <AuthProvider>
      <Header />
      <main className="mx-auto max-w-5xl px-4">
        <Routes>
          <Route path="/" element={<Home />} />

          {/* Connexion */}
          <Route path="/connexion" element={<Gate><Login /></Gate>} />
          <Route path="/inscription" element={<Gate><Signup /></Gate>} />
          <Route path="/pin-oublie" element={<Gate><ForgotPin /></Gate>} />

          {/* Pages publiques qui ont besoin du backend */}
          <Route path="/cagnottes" element={<Gate><Explore /></Gate>} />
          <Route path="/c/:slug" element={<Gate><CampaignPage /></Gate>} />
          <Route path="/c/:slug/don" element={<Gate><DonatePage /></Gate>} />

          {/* Espace organisateur : connexion obligatoire */}
          <Route path="/creer" element={<Private><CreateCampaignPage /></Private>} />
          <Route path="/mon-espace" element={<Private><MyCampaignsPage /></Private>} />
          <Route path="/mon-espace/layout" element={<Private><OrganizerLayout /></Private>} />
          <Route path="/mon-espace/c/:id/messages" element={<Private><MessagesPage /></Private>} />
          <Route path="/mon-espace/payouts" element={<Private><PayoutPage /></Private>} />

          {/* Toujours accessibles (agrégateurs, CV) */}
          <Route path="/a-propos" element={<About />} />
          <Route path="/conditions" element={<Terms />} />
          <Route path="/confidentialite" element={<Privacy />} />
          <Route path="/mentions-legales" element={<LegalNotice />} />
          <Route path="/contact" element={<Contact />} />

          <Route path="*" element={<NotFound />} />
        </Routes>
      </main>
      <Footer />
      {!VITRINE && <InstallPrompt />}
    </AuthProvider>
  )
}
