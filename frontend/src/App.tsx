import { lazy, Suspense, useEffect, useState } from 'react'
import { Route, Routes, Navigate, useLocation, type Location } from 'react-router-dom'
import { api, type Status } from './api'
import { useAuth, useMe } from './session'
import { Loading } from './components'
import { ErrorBoundary } from './ErrorBoundary'
import { Forgot, Login, Reset, Signup } from './pages/Auth'
import { Shell } from './shell/Shell'
import { useLookSync } from './theme'
// Pages load on demand so the chart library isn't in the first download.
const Today = lazy(() => import('./pages/Today'))
const Dashboard = lazy(() => import('./pages/Dashboard'))
const Asset = lazy(() => import('./pages/Asset'))
const Scanner = lazy(() => import('./pages/Scanner'))
const TrackRecord = lazy(() => import('./pages/TrackRecord'))
const Methodology = lazy(() => import('./pages/Methodology'))
const Replay = lazy(() => import('./pages/Replay'))
const Token = lazy(() => import('./pages/Token'))
const Journal = lazy(() => import('./pages/Journal'))
const Practice = lazy(() => import('./pages/Practice'))
const Research = lazy(() => import('./pages/Research'))
const ResearchHome = lazy(() => import('./pages/Research').then((m) => ({ default: m.ResearchHome })))
const Welcome = lazy(() => import('./pages/Welcome'))
const AboutYou = lazy(() => import('./pages/AboutYou'))
const Admin = lazy(() => import('./pages/Admin'))
const Landing = lazy(() => import('./public/Landing'))
const PublicTrackRecord = lazy(() => import('./public/PublicTrackRecord'))

export default function App() {
  const { me, loadError, retry } = useAuth()
  useLookSync(me?.prefs)
  if (me === undefined) {
    return loadError ? (
      <div className="page">
        <div className="callout bad" role="alert">{loadError}<div style={{ marginTop: 8 }}><button onClick={retry}>Try again</button></div></div>
      </div>
    ) : <Loading label="Loading…" />
  }
  if (!me) return <SignedOut />
  return <SignedIn />
}

function SignedOut() {
  const { pathname } = useLocation()
  return (
    <ErrorBoundary page={pathname}><Suspense fallback={<Loading label="Loading…" />}>
      <Routes>
        <Route path="/" element={<Landing />} />
        <Route path="/track-record" element={<PublicTrackRecord />} />
        <Route path="/login" element={<Login />} />
        <Route path="/signup" element={<Signup />} />
        <Route path="/forgot" element={<Forgot />} />
        <Route path="/reset" element={<Reset />} />
        <Route path="*" element={<ToLogin />} />
      </Routes>
    </Suspense></ErrorBoundary>
  )
}

/** Signing in again after a session ends returns to the page the person was on. */
function ToLogin() {
  return <Navigate to="/login" state={{ from: useLocation() }} replace />
}
function AfterLogin() {
  const { state } = useLocation() as Location<{ from?: Location } | null>
  return <Navigate to={state?.from ?? '/'} replace />
}

function SignedIn() {
  const me = useMe()
  const loc = useLocation()
  const [status, setStatus] = useState<Status | null>(null)
  const [unreachable, setUnreachable] = useState(false)
  useEffect(() => {
    const load = () => api.status().then((x) => { setStatus(x); setUnreachable(false) }).catch(() => { setStatus(null); setUnreachable(true) })
    load()
    const id = setInterval(load, 15000)
    return () => clearInterval(id)
  }, [])
  useEffect(() => {
    window.scrollTo(0, 0)
  }, [loc.pathname])

  if (loc.pathname === '/reset') return <Reset /> // it signs everyone out, so it isn't a page of the app
  return (
    <Shell status={status} unreachable={unreachable}>
      <ErrorBoundary page={loc.pathname}><Suspense fallback={<Loading label="Loading…" />}>
        {/* New people answer the setup questions first (they can skip). */}
        {me.profile.status === '' && !['/welcome', '/about-you'].includes(loc.pathname) ? <Navigate to="/welcome" replace /> : (
          <Routes>
            <Route path="/welcome" element={<Welcome />} />
            <Route path="/about-you" element={<AboutYou />} />
            {me.user.role === 'admin' && <Route path="/admin" element={<Admin />} />}
            <Route path="/login" element={<AfterLogin />} />
            <Route path="/signup" element={<Navigate to="/" replace />} />
            <Route path="/" element={<Today />} />
            <Route path="/watchlist" element={<Dashboard status={status} />} />
            <Route path="/asset/:symbol" element={<Asset status={status} />} />
            <Route path="/scanner" element={<Scanner />} />
            <Route path="/track-record" element={<TrackRecord />} />
            <Route path="/methodology" element={<Methodology />} />
            <Route path="/replay" element={<Replay />} />
            <Route path="/token/:address" element={<Token />} />
            <Route path="/journal" element={<Journal />} />
            <Route path="/journal/practice" element={<Practice />} />
            <Route path="/research" element={<ResearchHome />} />
            <Route path="/research/:subject" element={<Research />} />
            <Route path="*" element={<Navigate to="/" replace />} />
          </Routes>
        )}
      </Suspense></ErrorBoundary>
    </Shell>
  )
}
