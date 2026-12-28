import { useEffect, useState } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import {
  createBrowserRouter,
  RouterProvider,
  Navigate,
  Outlet,
  Route,
  Routes,
  useLocation,
  useNavigate,
} from 'react-router-dom'
import { api, onUnauthorized } from './api'
import LoginPage from './views/LoginPage'
import ConsoleLayout from './views/ConsoleLayout'
import LoadingScreen from './views/LoadingScreen'
import OverviewPage from './views/OverviewPage'
import PerformancePage from './views/PerformancePage'
import LiveRoutingPage from './views/LiveRoutingPage'
import CostsPage from './views/CostsPage'
import HealthPage from './views/HealthPage'
import AccessKeysPage from './views/AccessKeysPage'
import ProvidersPage from './views/ProvidersPage'
import ProviderEditorPage from './views/ProviderEditorPage'
import ModelsPage from './views/ModelsPage'
import ModelEditorPage from './views/ModelEditorPage'
import ConnectPage from './views/ConnectPage'

const router = createBrowserRouter([{ path: '*', element: <AppRoutes /> }])

export default function Router() {
  return <RouterProvider router={router} />
}

function AppRoutes() {
  const [signedOut, setSignedOut] = useState(false)
  const queryClient = useQueryClient()
  const session = useQuery({
    queryKey: ['session'],
    queryFn: () => api<{ authenticated: boolean }>('/api/admin/session'),
    refetchOnWindowFocus: true,
  })
  const location = useLocation()
  const navigate = useNavigate()
  const refetchSession = session.refetch

  useEffect(
    () =>
      onUnauthorized(() => {
        void refetchSession().then((result) => {
          if (result.isError) setSignedOut(true)
        })
      }),
    [refetchSession],
  )

  async function authenticated() {
    setSignedOut(false)
    const result = await session.refetch()
    if (!result.isError) {
      const destination =
        (location.state as { returnTo?: string } | null)?.returnTo ??
        '/performance'
      navigate(destination, { replace: true })
    }
  }

  function signOut() {
    setSignedOut(true)
    queryClient.clear()
    navigate('/login', { replace: true })
  }

  const unauthenticated = signedOut || session.isError

  return (
    <Routes>
      <Route
        path="/login"
        element={
          session.isPending && !signedOut ? (
            <LoadingScreen />
          ) : unauthenticated ? (
            <LoginPage onAuthenticated={authenticated} />
          ) : (
            <Navigate to="/performance" replace />
          )
        }
      />
      <Route
        element={
          <RequireSession
            pending={session.isPending}
            unauthenticated={unauthenticated}
          />
        }
      >
        <Route element={<ConsoleLayout onSignedOut={signOut} />}>
          <Route index element={<Navigate to="/performance" replace />} />
          <Route path="performance" element={<PerformancePage />} />
          <Route path="connect" element={<ConnectPage />} />
          <Route path="live-routing" element={<LiveRoutingPage />} />
          <Route path="requests" element={<OverviewPage />} />
          <Route path="requests/:detailID" element={<OverviewPage />} />
          <Route path="usage" element={<CostsPage />} />
          <Route path="health" element={<HealthPage />} />
          <Route path="access-keys" element={<AccessKeysPage />} />
          <Route path="providers" element={<ProvidersPage />} />
          <Route path="providers/new" element={<ProviderEditorPage />} />
          <Route
            path="providers/:providerID/edit"
            element={<ProviderEditorPage />}
          />
          <Route path="models" element={<ModelsPage />} />
          <Route path="models/new" element={<ModelEditorPage />} />
          <Route path="models/:modelID/edit" element={<ModelEditorPage />} />
          <Route path="*" element={<Navigate to="/performance" replace />} />
        </Route>
      </Route>
    </Routes>
  )
}

function RequireSession({
  pending,
  unauthenticated,
}: {
  pending: boolean
  unauthenticated: boolean
}) {
  const location = useLocation()
  if (pending && !unauthenticated) return <LoadingScreen />
  if (unauthenticated)
    return (
      <Navigate
        to="/login"
        replace
        state={{ returnTo: location.pathname + location.search }}
      />
    )
  return <Outlet />
}
