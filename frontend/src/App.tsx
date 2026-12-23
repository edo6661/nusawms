import { useState } from 'react';
import { QueryClientProvider } from '@tanstack/react-query';
import { useTranslation } from 'react-i18next';
import { queryClient } from './lib/query-client';
import { ToastProvider } from './components/ui/Toast';
import { Card } from './components/ui/Card';
import { Button } from './components/ui/Button';
import { AppShell, type AppRoute } from './components/layout/AppShell';
import { RackMapView } from './features/rack-map/components/RackMapView';

function MainContent() {
  const { t } = useTranslation();
  const [route, setRoute] = useState<AppRoute>('rack-map');

  return (
    <AppShell route={route} onNavigate={setRoute}>
      {route === 'rack-map' && <RackMapView />}
      {route === 'operations' && (
        <Card className="p-8 text-center space-y-3">
          <h1 className="text-base font-semibold">{t('placeholders.operationsTitle')}</h1>
          <p className="text-xs text-[var(--text-secondary)] max-w-md mx-auto">
            {t('placeholders.operationsBody')}
          </p>
          <Button variant="secondary" size="sm" onClick={() => setRoute('rack-map')}>
            {t('placeholders.backToRackMap')}
          </Button>
        </Card>
      )}
      {route === 'chaos-lab' && (
        <Card className="p-8 text-center space-y-3">
          <h1 className="text-base font-semibold">{t('placeholders.chaosTitle')}</h1>
          <p className="text-xs text-[var(--text-secondary)] max-w-md mx-auto">
            {t('placeholders.chaosBody')}
          </p>
          <Button variant="secondary" size="sm" onClick={() => setRoute('rack-map')}>
            {t('placeholders.backToRackMap')}
          </Button>
        </Card>
      )}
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
