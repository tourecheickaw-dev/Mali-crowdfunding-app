import { StrictMode } from 'react'
import { createRoot } from 'react-dom/client'
import { BrowserRouter } from 'react-router-dom'
import './index.css'
import App from './App'

createRoot(document.getElementById('root')!).render(
  <StrictMode>
    <BrowserRouter>
      <App />
    </BrowserRouter>
  </StrictMode>
)

// No service worker in showcase mode: prevents visitors from keeping
// the old version cached on the day you remove "Coming Soon".
if ('serviceWorker' in navigator && import.meta.env.PROD && import.meta.env.VITE_VITRINE !== 'true') {
  window.addEventListener('load', () => {
    navigator.serviceWorker.register('/sw.js').catch(() => {})
  })
}