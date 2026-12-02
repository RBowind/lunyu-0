import { http, HttpResponse } from 'msw';
import { screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it } from 'vitest';
import { createDirectoryPayload } from '../../../test/fixtures/catalog';
import { renderApp } from '../../../test/renderApp';
import { server } from '../../../test/server';

const payload = createDirectoryPayload();

describe('首页主态', () => {
  it('用目录结果渲染主张、首屏 12 位、圆桌阵容与余额', async () => {
    server.use(http.get('*/api/v1/sages', () => HttpResponse.json(payload)));

    renderApp();

    expect(
      await screen.findByRole('heading', { level: 1, name: '把最伟大的头脑请到同一张桌前' }),
    ).toBeVisible();
    const firstSage = await screen.findByRole('link', { name: /悉达多-乔达摩/ });
    expect(screen.getByText('10,000')).toBeVisible();
    expect(screen.getByText('鱼元')).toBeVisible();
    expect(screen.getByText('阵容 5 位')).toBeVisible();
    expect(screen.getByRole('button', { name: '全部 43 位' })).toBeVisible();
    expect(firstSage).toHaveTextContent('觉者 · 思想家');
    expect(firstSage).toHaveTextContent('前480 — 前400');
    expect(screen.getAllByRole('link')).toHaveLength(12);
  });

  it('进私聊再回首页，目录请求只有一次', async () => {
    let requests = 0;
    server.use(
      http.get('*/api/v1/sages', () => {
        requests += 1;
        return HttpResponse.json(payload);
      }),
      http.post('*/api/v1/conversations', () =>
        HttpResponse.json({
          conversationId: 'conv-1',
          kind: 'single',
          seats: null,
          created: true,
        }),
      ),
      http.get('*/api/v1/conversations/conv-1/messages', () =>
        HttpResponse.json({ items: [], nextBefore: null, hasMore: false }),
      ),
    );
    const user = userEvent.setup();

    renderApp();

    const firstSage = await screen.findByRole('link', { name: /悉达多-乔达摩/ });
    expect(requests).toBe(1);

    await user.click(firstSage);
    expect(await screen.findByText('觉者 · 思想家')).toBeVisible();

    await user.click(await screen.findByRole('link', { name: '返回' }));
    expect(await screen.findByRole('link', { name: /悉达多-乔达摩/ })).toBeVisible();
    expect(requests).toBe(1);
  });

  it('目录响应不符合契约时给出可重试说明，不渲染空名单', async () => {
    server.use(http.get('*/api/v1/sages', () => HttpResponse.json({ total: 43, items: [] })));

    renderApp();

    expect(await screen.findByRole('alert')).toHaveTextContent('智者名单没取到');
    expect(screen.getByRole('button', { name: '重试' })).toBeVisible();
    expect(screen.queryByRole('link', { name: /悉达多-乔达摩/ })).not.toBeInTheDocument();
  });
});
