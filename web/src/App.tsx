import React, { Component, Suspense, lazy } from 'react';
import { ReaderPage } from './pages/ReaderPage';
import { SectionStandalonePage } from './pages/SectionStandalonePage';

const AdminPage = lazy(() => import('./pages/AdminPage').then((m) => ({ default: m.AdminPage })));
const SuperAdminPage = lazy(() =>
  import('./pages/SuperAdminPage').then((m) => ({ default: m.SuperAdminPage })),
);

class ErrorBoundary extends Component<
  { children: React.ReactNode },
  { hasError: boolean; message: string }
> {
  constructor(props: { children: React.ReactNode }) {
    super(props);
    this.state = { hasError: false, message: '' };
  }
  static getDerivedStateFromError(error: Error) {
    return { hasError: true, message: error?.message || 'Unexpected UI error' };
  }
  render() {
    if (this.state.hasError) {
      return (
        <div className="min-h-screen flex items-center justify-center bg-stone-100 p-6">
          <div className="max-w-md rounded-2xl bg-white p-6 shadow-lg border border-red-200 text-center space-y-3">
            <h2 className="font-bold text-lg text-red-700">Something went wrong</h2>
            <p className="text-xs text-slate-600 font-mono bg-slate-50 p-2.5 rounded">
              {this.state.message}
            </p>
            <button
              onClick={() => window.location.reload()}
              className="rounded-lg bg-slate-900 px-4 py-2 text-xs font-bold text-white cursor-pointer"
            >
              Reload Page
            </button>
          </div>
        </div>
      );
    }
    return this.props.children;
  }
}

export const App: React.FC = () => {
  const pathname = window.location.pathname.replace(/\/+$/, '') || '/';

  let view: React.ReactNode;
  if (pathname.startsWith('/superadmin')) {
    view = (
      <Suspense fallback={<div className="p-10 text-center text-sm">Loading SuperAdmin Console...</div>}>
        <SuperAdminPage />
      </Suspense>
    );
  } else if (pathname.startsWith('/admin')) {
    view = (
      <Suspense fallback={<div className="p-10 text-center text-sm">Loading Publisher Studio...</div>}>
        <AdminPage />
      </Suspense>
    );
  } else {
    const parts = pathname.split('/').filter(Boolean);
    if (parts.length >= 4 && parts[0] === 'e' && parts[2] === 's') {
      view = (
        <SectionStandalonePage
          editionSlug={decodeURIComponent(parts[1])}
          sectionSlug={decodeURIComponent(parts[3])}
        />
      );
    } else if (parts.length >= 2 && parts[0] === 'e') {
      view = <ReaderPage initialEditionSlug={decodeURIComponent(parts[1])} />;
    } else {
      view = <ReaderPage />;
    }
  }

  return <ErrorBoundary>{view}</ErrorBoundary>;
};
