import { createBrowserRouter, RouterProvider } from 'react-router-dom';

import { Box, CircularProgress, CssBaseline } from '@mui/material';
import { createTheme, ThemeProvider } from '@mui/material/styles';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { LocalizationProvider } from '@mui/x-date-pickers';
import { AdapterDayjs } from '@mui/x-date-pickers/AdapterDayjs';
import NotFound from 'components/errors/not-found';
import { useInitAuth } from 'features/auth/hooks/use-init-auth';

import Login from 'features/auth/login';
import Header from 'features/layout/header';
import Main from 'features/layout/main';
import Sidebar from 'features/layout/sidebar';
import { setSessionExpiredHandler } from 'store';
import './App.css';

// Route-level code splitting: each screen's chunk (and heavy deps such as charts and
// date pickers) is only downloaded when the route is first visited.
const lazyPage =
  (load: () => Promise<{ default: React.ComponentType }>) =>
  async () => ({ Component: (await load()).default });

const defaultTheme = createTheme();
const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      refetchOnWindowFocus: false,
      retry: false,
      networkMode: 'online',
    },
  },
});
const router = createBrowserRouter([
  {
    path: '/login',
    element: <Login />,
  },
  {
    path: '/request-activate-email',
    lazy: lazyPage(() => import('features/auth/request-activate-email')),
  },
  {
    path: '/register-confirm',
    lazy: lazyPage(() => import('features/auth/register-confirm')),
  },
  {
    path: '/',
    element: (
      <ThemeProvider theme={defaultTheme}>
        <Box sx={{ display: 'flex' }}>
          <CssBaseline />
          <Header />
          <Sidebar />
          <Main />
        </Box>
      </ThemeProvider>
    ),
    errorElement: <NotFound />,
    children: [
      { index: true, lazy: lazyPage(() => import('features/landing')) },
      {
        path: 'login-history',
        lazy: lazyPage(() => import('features/auth/login-history')),
      },
      {
        path: 'settings/exchange-setting',
        lazy: lazyPage(() => import('features/settings/exchange-setting')),
        children: [
          { index: true, lazy: lazyPage(() => import('features/settings/exchange-setting/create')) },
          { path: ':exchangeName', lazy: lazyPage(() => import('features/settings/exchange-setting/update')) },
        ],
      },
      {
        path: 'sync/sync-setting',
        lazy: lazyPage(() => import('features/settings/sync-setting')),
        children: [
          { index: true, lazy: lazyPage(() => import('features/settings/sync-setting/create')) },
          { path: ':symbol', lazy: lazyPage(() => import('features/settings/sync-setting/update')) },
        ],
      },
      {
        path: 'bnb/sync-settings',
        lazy: lazyPage(() => import('features/bnb/sync-settings')),
      },
      {
        path: 'bnb/spot-orders',
        lazy: lazyPage(() => import('features/bnb/spot-orders')),
      },
      {
        path: 'bnb/spot-grids',
        lazy: lazyPage(() => import('features/bnb/spot-grids')),
        children: [
          { index: true, lazy: lazyPage(() => import('features/bnb/spot-grids/list')) },
          { path: 'create', lazy: lazyPage(() => import('features/bnb/spot-grids/create')) },
          {
            path: ':id',
            lazy: lazyPage(() => import('features/bnb/spot-grids/update')),
          },
        ],
      },
      {
        path: '/candle-analytics',
        lazy: lazyPage(() => import('features/bnb/candle-analytics')),
      },
      {
        path: 'trade/history/:symbol?',
        lazy: lazyPage(() => import('features/trade/trade-history')),
      },
      {
        path: 'signals',
        lazy: lazyPage(() => import('features/signal/signals')),
      },
      // {
      //   path: 'bnb/spot-grids/create',
      //   element: <BnbCreateSpotGrids />,
      // },
    ],
  },
]);

// Client-side redirect on session expiry, so the app bundle is not downloaded and executed twice.
setSessionExpiredHandler(() => router.navigate('/login', { replace: true }));

function AuthInitializer({ children }: { children: React.ReactNode }) {
  const { isLoading } = useInitAuth();

  if (isLoading) {
    return (
      <Box
        sx={{ display: 'flex', justifyContent: 'center', alignItems: 'center', height: '100vh' }}
      >
        <CircularProgress />
      </Box>
    );
  }

  return <>{children}</>;
}

function App() {
  return (
    <QueryClientProvider client={queryClient}>
      <LocalizationProvider dateAdapter={AdapterDayjs}>
        <AuthInitializer>
          <RouterProvider router={router} />
        </AuthInitializer>
      </LocalizationProvider>
    </QueryClientProvider>
  );
}

export default App;
