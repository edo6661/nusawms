import { useState } from 'react';
import { QueryClientProvider } from '@tanstack/react-query';
import { queryClient } from './lib/query-client';
import { ToastProvider } from './components/ui/Toast';
import { AppShell, type AppRoute } from './components/layout/AppShell';
import { ChaosLabView } from './features/chaos-lab/components/ChaosLabView';
import { OperationsView } from './features/operations/components/OperationsView';
import { RackMapView } from './features/rack-map/components/RackMapView';

function MainContent() {
  const [route, setRoute] = useState<AppRoute>('rack-map');

  return (
    <AppShell route={route} onNavigate={setRoute}>
      {route === 'rack-map' && <RackMapView />}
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
