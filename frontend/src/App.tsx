import { QueryClientProvider } from '@tanstack/react-query';
import { queryClient } from './lib/query-client';
import { useUrlSearchParams } from './lib/use-url-params';
import { ToastProvider } from './components/ui/Toast';
import { AppShell, type AppRoute } from './components/layout/AppShell';
import { ChaosLabView } from './features/chaos-lab/components/ChaosLabView';
import { OperationsView } from './features/operations/components/OperationsView';
import { RackMapView } from './features/rack-map/components/RackMapView';

const VALID_ROUTES: AppRoute[] = ['rack-map', 'operations', 'chaos-lab'];

function parseRoute(raw: string | null): AppRoute {
  if (raw && VALID_ROUTES.includes(raw as AppRoute)) {
    return raw as AppRoute;
  }
  return 'rack-map';
}

function MainContent() {
  const [params, updateParams] = useUrlSearchParams();
  const route = parseRoute(params.get('view'));

  const handleNavigate = (nextRoute: AppRoute) => {
    if (nextRoute === route) return;
    updateParams(
      {
        view: nextRoute === 'rack-map' ? null : nextRoute,
        zone: null,
        filter: null,
        tab: null,
        status: null,
        page: null,
        ledgerPage: null,
        movement_type: null,
        product_id: null,
        location_id: null,
        dlqStatus: null,
        dlqPage: null,
      },
      { push: true },
    );
  };

  return (
    <AppShell route={route} onNavigate={handleNavigate}>
      {route === 'rack-map' && <RackMapView onNavigate={handleNavigate} />}
      {route === 'operations' && <OperationsView />}
      {route === 'chaos-lab' && <ChaosLabView />}
    </AppShell>
  );
}

export function App() {
  return (
    <QueryClientProvider client={queryClient}>
      <ToastProvider>
        <MainContent />
      </ToastProvider>
    </QueryClientProvider>
  );
}

export default App;
