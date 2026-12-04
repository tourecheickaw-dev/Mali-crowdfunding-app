import { Link } from 'react-router-dom'

export default function ComingSoon() {
  return (
    <div className="mx-auto flex min-h-[70vh] max-w-xl flex-col items-center justify-center py-16 text-center">
      <svg width="72" height="72" viewBox="0 0 100 100" aria-hidden="true" className="rounded-2xl">
        <rect width="100" height="100" fill="#faf6ea" />
        <g transform="translate(50 50) scale(1.7) translate(-24 -23)">
          <path d="M24 4 4 22h40z" fill="#F5B82E" />
          <rect x="9" y="22" width="30" height="20" rx="3" fill="#0E7C4A" />
          <rect x="20" y="29" width="8" height="13" rx="2" fill="#0B2E1F" />
        </g>
      </svg>

      <span className="mt-6 rounded-full bg-[#fdf1cc] px-4 py-1.5 text-sm font-extrabold text-gray-900">
        Bientôt disponible
      </span>
      <h1 className="mt-5 text-4xl font-extrabold leading-tight text-gray-900">Ensemble, on va plus loin.</h1>
      <p className="mt-4 text-lg text-gray-600">
        Demso est la plateforme de cagnottes pour l'Afrique de l'Ouest : crée ta cagnotte, partage-la, et reçois les
        dons avec les moyens de paiement locaux, d'ici comme de l'étranger.
      </p>
      <p className="mt-6 text-gray-600">
        Nous préparons le lancement. Une question ?{' '}
        <Link to="/contact" className="font-semibold underline">
          Contacte-nous
        </Link>
        .
      </p>
    </div>
  )
}