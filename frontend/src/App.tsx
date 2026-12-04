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
import { About, Terms, Privacy, LegalNotice, Contact } from './pages/InfoPages'
import InstallPrompt from './components/InstallPrompt'

// true only if VITE_VITRINE=true (Vercel). Locally: full app.
export const VITRINE = import.meta.env.VITE_VITRINE === 'true'

// In showcase mode, pages requiring the backend display "Coming Soon"
function Gate({ children }: { children: ReactNode }) {
  return VITRINE ? <ComingSoon /> : <>{children}</>
}

export default function App() {
  return (
    <>
      <Header />
      <main className="mx-auto max-w-5xl px-4">
        <Routes>
          <Route path="/" element={<Home />} />

          {/* Pages that require the backend */}
          <Route path="/cagnottes" element={<Gate><Explore /></Gate>} />
          <Route path="/c/:slug" element={<Gate><CampaignPage /></Gate>} />
          <Route path="/c/:slug/don" element={<Gate><DonatePage /></Gate>} />
          <Route path="/creer" element={<Gate><CreateCampaignPage /></Gate>} />
          <Route path="/mon-espace" element={<Gate><MyCampaignsPage /></Gate>} />
          <Route path="/mon-espace/layout" element={<Gate><OrganizerLayout /></Gate>} />
          <Route path="/mon-espace/c/:id/messages" element={<Gate><MessagesPage /></Gate>} />
          <Route path="/mon-espace/payouts" element={<Gate><PayoutPage /></Gate>} />

          {/* Always accessible (aggregators, resume) */}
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
    </>
  )
}