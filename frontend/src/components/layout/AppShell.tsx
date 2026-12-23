import { useEffect, useState, type ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { Boxes, ClipboardList, Flame, Moon, Sun, Warehouse } from 'lucide-react';
import { setAppLanguage } from '../../i18n';
import { cn } from '../../lib/cn';
import { Badge } from '../ui/Badge';
import { IconButton } from '../ui/IconButton';

export type AppRoute = 'rack-map' | 'operations' | 'chaos-lab';

interface AppShellProps {
  route: AppRoute;
  onNavigate: (route: AppRoute) => void;
  children: ReactNode;
}

const THEME_STORAGE_KEY = 'nusawms-theme';

function getIsDark(): boolean {
  if (typeof document === 'undefined') return false;
  return document.documentElement.classList.contains('dark');
}

export function AppShell({ route, onNavigate, children }: AppShellProps) {
  const { t, i18n } = useTranslation();
  const [isDark, setIsDark] = useState<boolean>(getIsDark);
  const currentLang = i18n.language === 'id' ? 'id' : 'en';
  const isLivePollingRoute = route === 'rack-map' || route === 'chaos-lab';

  useEffect(() => {
    const syncFromStorage = (e: StorageEvent) => {
      if (e.key === THEME_STORAGE_KEY) {
        const nextDark =
          e.newValue === 'dark' ||
          (!e.newValue && window.matchMedia('(prefers-color-scheme: dark)').matches);
        document.documentElement.classList.toggle('dark', nextDark);
        setIsDark(nextDark);
      }
    };
    window.addEventListener('storage', syncFromStorage);
    return () => window.removeEventListener('storage', syncFromStorage);
  }, []);

  const toggleTheme = () => {
    const nextDark = !isDark;
    document.documentElement.classList.toggle('dark', nextDark);
    try {
      localStorage.setItem(THEME_STORAGE_KEY, nextDark ? 'dark' : 'light');
    } catch {
      // ignore storage errors
    }
    setIsDark(nextDark);
  };

  const toggleLang = () => {
    setAppLanguage(currentLang === 'en' ? 'id' : 'en');
  };

  const navItems: Array<{ id: AppRoute; label: string; icon: typeof Boxes }> = [
    { id: 'rack-map', label: t('nav.rackMap'), icon: Boxes },
    { id: 'operations', label: t('nav.operations'), icon: ClipboardList },
    { id: 'chaos-lab', label: t('nav.chaosLab'), icon: Flame },
  ];

  return (
    <div className="min-h-dvh flex flex-col bg-[var(--bg-canvas)] text-[var(--text-primary)]">
      <header className="sticky top-0 z-30 border-b border-[var(--border-subtle)] bg-[var(--bg-surface)]/95 backdrop-blur">
        <div className="mx-auto max-w-7xl px-3 sm:px-6">
          <div className="flex h-14 items-center justify-between gap-2">
            <div className="flex items-center gap-2.5 min-w-0">
              <div className="flex h-8 w-8 shrink-0 items-center justify-center rounded-md bg-[var(--accent-primary)] text-[var(--accent-primary-fg)]">
                <Warehouse className="h-4 w-4" aria-hidden="true" />
              </div>
              <div className="min-w-0">
                <div className="flex items-center gap-2">
                  <span className="font-semibold text-sm tracking-tight truncate">
                    {t('app.name')}
                  </span>
                  {isLivePollingRoute ? (
                    <span className="hidden sm:inline-flex">
                      <Badge tone="normal">
                        <span
                          aria-hidden="true"
                          className="h-1.5 w-1.5 rounded-full bg-[var(--status-normal)] animate-pulse motion-reduce:animate-none"
                        />
                        {t('app.livePolling')}
                      </Badge>
                    </span>
                  ) : null}
                </div>
                <p className="text-[11px] text-[var(--text-secondary)] truncate hidden sm:block">
                  {t('app.subtitle')}
                </p>
              </div>
            </div>

            <nav aria-label={t('nav.primaryLabel')} className="hidden md:flex items-center gap-1">
              {navItems.map((item) => {
                const Icon = item.icon;
                const active = route === item.id;
                return (
                  <button
                    key={item.id}
                    type="button"
                    aria-current={active ? 'page' : undefined}
                    onClick={() => onNavigate(item.id)}
                    className={cn(
                      'inline-flex items-center gap-1.5 rounded-md px-3 py-1.5 text-sm font-medium transition-colors cursor-pointer focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--accent-primary)]',
                      active
                        ? 'bg-[var(--accent-primary)]/12 text-[var(--accent-primary)]'
                        : 'text-[var(--text-secondary)] hover:bg-[var(--bg-surface-hover)] hover:text-[var(--text-primary)]',
                    )}
                  >
                    <Icon className="h-4 w-4 shrink-0" aria-hidden="true" />
                    <span>{item.label}</span>
                  </button>
                );
              })}
            </nav>

            <div className="flex items-center gap-1.5 shrink-0">
              <span className="hidden lg:inline-flex">
                <Badge tone="neutral" className="font-mono">
                  {t('app.actorBadge')}
                </Badge>
              </span>
              <button
                type="button"
                onClick={toggleLang}
                aria-label={t('lang.toggleLabel')}
                className="inline-flex h-10 sm:h-8 min-w-10 sm:min-w-8 items-center justify-center rounded-md border border-[var(--border-subtle)] bg-[var(--bg-surface)] px-2.5 text-xs font-mono font-semibold text-[var(--text-primary)] hover:bg-[var(--bg-surface-hover)] transition-colors cursor-pointer focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--accent-primary)]"
              >
                {currentLang.toUpperCase()}
              </button>
              <IconButton label={t('theme.toggleLabel')} onClick={toggleTheme}>
                {isDark ? (
                  <Sun className="h-4 w-4" aria-hidden="true" />
                ) : (
                  <Moon className="h-4 w-4" aria-hidden="true" />
                )}
              </IconButton>
            </div>
          </div>

          <nav
            aria-label={t('nav.mobileLabel')}
            className="flex md:hidden items-center gap-1 border-t border-[var(--border-subtle)] py-1.5 overflow-x-auto"
          >
            {navItems.map((item) => {
              const Icon = item.icon;
              const active = route === item.id;
              return (
                <button
                  key={item.id}
                  type="button"
                  aria-current={active ? 'page' : undefined}
                  onClick={() => onNavigate(item.id)}
                  className={cn(
                    'inline-flex min-h-10 items-center gap-1.5 rounded-md px-3 py-1.5 text-xs font-medium whitespace-nowrap transition-colors cursor-pointer focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[var(--accent-primary)]',
                    active
                      ? 'bg-[var(--accent-primary)]/12 text-[var(--accent-primary)]'
                      : 'text-[var(--text-secondary)] hover:bg-[var(--bg-surface-hover)]',
                  )}
                >
                  <Icon className="h-3.5 w-3.5 shrink-0" aria-hidden="true" />
                  <span>{item.label}</span>
                </button>
              );
            })}
          </nav>
        </div>
      </header>

      <main className="mx-auto w-full max-w-7xl flex-1 px-3 py-4 sm:px-6 sm:py-6">
        {children}
      </main>
    </div>
  );
}
