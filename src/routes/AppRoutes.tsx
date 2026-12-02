import { lazy, Suspense } from 'react';
import { Route, Routes } from 'react-router';
import { ClaimRetryNotice } from '../contexts/account/ui';
import { HomePage } from '../contexts/catalog/ui';
import { ComposePage, GroupChatPage, SageChatPage } from '../contexts/conversation/ui';

// 首页是冷启动的初始路由，静态引入，避免多一次 JS 往返；其余页面懒加载。

const NotFoundPage = lazy(() =>
  import('./pages/NotFoundPage').then((module) => ({ default: module.NotFoundPage })),
);

export function AppRoutes() {
  return (
    <Suspense fallback={<div className="app" aria-busy="true" />}>
      <Routes>
        <Route path="/" element={<HomePage />} />
        <Route path="/sages/:id" element={<SageChatPage />} />
        <Route path="/group/new" element={<ComposePage />} />
        <Route path="/group/:id" element={<GroupChatPage />} />
        <Route path="*" element={<NotFoundPage />} />
      </Routes>
      {/* 认领失败的提示跟着账户状态走，落在哪个页面都在。 */}
      <ClaimRetryNotice />
    </Suspense>
  );
}
