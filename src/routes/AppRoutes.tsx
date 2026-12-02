import { lazy, Suspense } from 'react';
import { Route, Routes } from 'react-router';
import { HomePage } from '../contexts/catalog/ui';

// 首页是冷启动的初始路由，静态引入，避免多一次 JS 往返；其余页面懒加载。

const SagePlaceholderPage = lazy(() =>
  import('./pages/SagePlaceholderPage').then((module) => ({
    default: module.SagePlaceholderPage,
  })),
);
const NotFoundPage = lazy(() =>
  import('./pages/NotFoundPage').then((module) => ({ default: module.NotFoundPage })),
);

export function AppRoutes() {
  return (
    <Suspense fallback={<div className="app" aria-busy="true" />}>
      <Routes>
        <Route path="/" element={<HomePage />} />
        <Route path="/sages/:id" element={<SagePlaceholderPage />} />
        <Route path="*" element={<NotFoundPage />} />
      </Routes>
    </Suspense>
  );
}
