import { act, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { describe, expect, it } from 'vitest';
import { createDirectoryPayload } from '../../../test/fixtures/catalog';
import { createPendingMePort, createStaticMePort } from '../../../test/mePort';
import { renderApp } from '../../../test/renderApp';
import { server } from '../../../test/server';
import type { Viewer } from '../../account/domain/viewer';
import type { TopUpPort } from '../../wallet/app/topup';
import { directoryQueryKey } from '../app/directory';

const payload = createDirectoryPayload();

const QUOTA_VIEWER: Viewer = {
  authed: true,
  balanceFish: 20,
  guestRemaining: null,
  profileCompleted: true,
};
const GUEST_VIEWER: Viewer = {
  authed: false,
  balanceFish: null,
  guestRemaining: 3,
  profileCompleted: false,
};

function useDirectory(handler: () => Response | Promise<Response>) {
  server.use(http.get('*/api/v1/sages', handler));
}

describe('首页主态', () => {
  it('用目录结果渲染主张、首屏 12 位、圆桌阵容与余额', async () => {
    useDirectory(() => HttpResponse.json(payload));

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

  it('点输入位进提题页，首页期间不发建会话请求', async () => {
    let conversations = 0;
    server.use(
      http.get('*/api/v1/sages', () => HttpResponse.json(payload)),
      http.post('*/api/v1/conversations', () => {
        conversations += 1;
        return HttpResponse.json({
          conversationId: 'conv-group',
          kind: 'group',
          seats: null,
          created: true,
        });
      }),
    );
    const user = userEvent.setup();

    renderApp();

    await user.click(await screen.findByRole('button', { name: '先写一句你想聊的话题' }));

    expect(await screen.findByRole('heading', { name: '开一场圆桌' })).toBeVisible();
    expect(conversations).toBe(0);
  });

  it('目录响应不符合契约时给出可重试说明，不渲染空名单', async () => {
    useDirectory(() => HttpResponse.json({ total: 43, items: [] }));

    renderApp();

    expect(await screen.findByRole('alert')).toHaveTextContent('智者名单没取到');
    expect(screen.getByRole('button', { name: '重试' })).toBeVisible();
    expect(screen.queryByRole('link', { name: /悉达多-乔达摩/ })).not.toBeInTheDocument();
  });
});

describe('首页加载态', () => {
  it('只显示骨架与「智者墙在加载」，不出现空态文案', async () => {
    useDirectory(() => new Promise<Response>(() => undefined));

    renderApp();

    expect(await screen.findByText('智者墙在加载')).toBeVisible();
    expect(screen.queryByText('智者还没到位')).not.toBeInTheDocument();
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
    expect(screen.queryByRole('link', { name: /悉达多-乔达摩/ })).not.toBeInTheDocument();
  });
});

describe('首页空态', () => {
  it('只有说明与「重新载入」，不渲染占位肖像，点重新载入后恢复名单', async () => {
    let requests = 0;
    server.use(
      http.get('*/api/v1/sages', () => {
        requests += 1;
        return requests === 1
          ? HttpResponse.json({ total: 0, items: [] })
          : HttpResponse.json(payload);
      }),
    );
    const user = userEvent.setup();

    renderApp();

    expect(await screen.findByText('智者还没到位')).toBeVisible();
    expect(
      screen.getByText('这一批没有可论见的智者。稍后再来，或者先自己写一句话题开一场圆桌。'),
    ).toBeVisible();
    expect(screen.getByRole('button', { name: '重新载入' })).toBeVisible();
    expect(screen.queryAllByRole('link')).toHaveLength(0);

    await user.click(screen.getByRole('button', { name: '重新载入' }));

    expect(await screen.findByRole('link', { name: /悉达多-乔达摩/ })).toBeVisible();
    expect(requests).toBe(2);
  });

  it('空态下输入位仍可点，进提题页', async () => {
    useDirectory(() => HttpResponse.json({ total: 0, items: [] }));
    const user = userEvent.setup();

    renderApp();

    await screen.findByText('智者还没到位');
    await user.click(screen.getByRole('button', { name: '先写一句你想聊的话题' }));

    expect(await screen.findByRole('heading', { name: '开一场圆桌' })).toBeVisible();
  });
});

describe('首页错误态', () => {
  it('没有旧名单时只给「重试」，重试成功后恢复名单', async () => {
    let requests = 0;
    server.use(
      http.get('*/api/v1/sages', () => {
        requests += 1;
        return requests === 1
          ? HttpResponse.json({ code: 'SERVICE_UNAVAILABLE' }, { status: 503 })
          : HttpResponse.json(payload);
      }),
    );
    const user = userEvent.setup();

    renderApp();

    expect(await screen.findByRole('alert')).toHaveTextContent('智者名单没取到');
    expect(screen.getByText('网络断了。点重试再取一次。')).toBeVisible();
    expect(screen.getByRole('button', { name: '重试' })).toBeVisible();
    expect(screen.queryByRole('button', { name: '先聊上次的' })).not.toBeInTheDocument();
    expect(screen.queryByText('今天想和谁论见')).not.toBeInTheDocument();
    expect(screen.queryAllByRole('link')).toHaveLength(0);

    await user.click(screen.getByRole('button', { name: '重试' }));

    expect(await screen.findByRole('link', { name: /悉达多-乔达摩/ })).toBeVisible();
    expect(requests).toBe(2);
  });

  it('有旧名单时保留并置灰，点置灰项只提示不跳转', async () => {
    let failed = false;
    server.use(
      http.get('*/api/v1/sages', () =>
        failed
          ? HttpResponse.json({ code: 'SERVICE_UNAVAILABLE' }, { status: 503 })
          : HttpResponse.json(payload),
      ),
    );
    const { queryClient } = renderApp();

    await screen.findByRole('link', { name: /悉达多-乔达摩/ });
    failed = true;
    await act(async () => {
      await queryClient.refetchQueries({ queryKey: directoryQueryKey });
    });

    expect(await screen.findByRole('alert')).toHaveTextContent('智者名单没取到');
    expect(screen.getByText('网络断了。上一次看到的一批还在，点重试再取一次。')).toBeVisible();
    expect(screen.getByRole('button', { name: '先聊上次的' })).toBeVisible();

    const firstStale = screen.getByRole('button', { name: /悉达多-乔达摩/ });
    expect(firstStale).toHaveClass('ly-sage');
    expect(screen.queryByRole('link', { name: /悉达多-乔达摩/ })).not.toBeInTheDocument();

    const user = userEvent.setup();
    await user.click(firstStale);

    expect(await screen.findByText('这位智者暂时不在')).toBeVisible();
    expect(
      screen.getByRole('heading', { level: 1, name: '把最伟大的头脑请到同一张桌前' }),
    ).toBeVisible();
    expect(screen.queryByRole('link', { name: /悉达多-乔达摩/ })).not.toBeInTheDocument();
  });
});

describe('首页鱼元不足态', () => {
  it('输入位转虚线，圆桌主行动与说明按附录 B，余额转警示色', async () => {
    useDirectory(() => HttpResponse.json(payload));

    renderApp({ viewer: QUOTA_VIEWER });

    const ask = await screen.findByRole('button', { name: /鱼元用完了，补额后可以继续/ });
    expect(ask).toHaveClass('ly-ask', 'is-dashed');
    expect(screen.getAllByText('鱼元用完了，补额后可以继续')).toHaveLength(2);
    expect(screen.getByRole('button', { name: '补额' })).toBeVisible();
    expect(screen.queryByRole('button', { name: '组一场' })).not.toBeInTheDocument();
    expect(screen.getByText('20')).toBeVisible();
  });

  it('点虚线输入位弹出补额抽屉，留在首页', async () => {
    useDirectory(() => HttpResponse.json(payload));
    const user = userEvent.setup();

    renderApp({ viewer: QUOTA_VIEWER });

    await user.click(
      await screen.findByRole('button', { name: /鱼元用完了，补额后可以继续/ }),
    );

    const drawer = await screen.findByRole('dialog');
    expect(within(drawer).getByRole('textbox', { name: '兑换码' })).toBeVisible();
    expect(
      screen.getByRole('heading', { level: 1, name: '把最伟大的头脑请到同一张桌前' }),
    ).toBeVisible();
  });

  it('点圆桌卡的「补额」弹出抽屉，留在首页', async () => {
    useDirectory(() => HttpResponse.json(payload));
    const user = userEvent.setup();

    renderApp({ viewer: QUOTA_VIEWER });

    await user.click(await screen.findByRole('button', { name: '补额' }));

    const drawer = await screen.findByRole('dialog');
    expect(
      within(drawer).getByText('补额走邀请码或兑换码，不设充值。一个码只能用一次。'),
    ).toBeVisible();
    expect(
      screen.getByRole('heading', { level: 1, name: '把最伟大的头脑请到同一张桌前' }),
    ).toBeVisible();
  });

  it('点「补额」打开抽屉，兑换成功后余额立即恢复', async () => {
    useDirectory(() => HttpResponse.json(payload));
    const mePort = createStaticMePort(QUOTA_VIEWER);
    const codes: string[] = [];
    const topUpPort: TopUpPort = {
      redeem(code) {
        codes.push(code);
        mePort.setViewer({ ...QUOTA_VIEWER, balanceFish: 59_960 });
        return Promise.resolve({ amountFish: 50_000, balanceFish: 59_960, kind: 'invite' });
      },
    };
    const user = userEvent.setup();

    renderApp({ viewer: QUOTA_VIEWER, mePort, topUpPort });

    await user.click(await screen.findByRole('button', { name: '补额' }));

    const drawer = await screen.findByRole('dialog');
    expect(
      within(drawer).getByText('补额走邀请码或兑换码，不设充值。一个码只能用一次。'),
    ).toBeVisible();
    expect(within(drawer).queryByText(/购买/)).not.toBeInTheDocument();

    await user.type(within(drawer).getByRole('textbox', { name: '兑换码' }), 'invite-1');
    await user.click(within(drawer).getByRole('button', { name: '兑换' }));

    expect(
      await screen.findByText('补额成功，入账 50,000 鱼元，当前余额 59,960 鱼元。'),
    ).toBeVisible();
    expect(codes).toEqual(['invite-1']);

    await user.click(screen.getByRole('button', { name: '完成' }));

    await waitFor(() => {
      expect(screen.getByText('59,960')).toBeVisible();
    });
    expect(
      screen.queryByRole('button', { name: /鱼元用完了，补额后可以继续/ }),
    ).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: '组一场' })).toBeVisible();
  });

  it('抽屉里兑换失败时留在抽屉内提示，余额不变', async () => {
    useDirectory(() => HttpResponse.json(payload));
    const topUpPort: TopUpPort = {
      redeem() {
        return Promise.reject(new Error('boom'));
      },
    };
    const user = userEvent.setup();

    renderApp({ viewer: QUOTA_VIEWER, topUpPort });

    await user.click(await screen.findByRole('button', { name: '补额' }));
    const drawer = await screen.findByRole('dialog');
    await user.type(within(drawer).getByRole('textbox', { name: '兑换码' }), 'used-1');
    await user.click(within(drawer).getByRole('button', { name: '兑换' }));

    expect(await within(drawer).findByRole('alert')).toHaveTextContent('没兑换成功，再试一次');
    expect(screen.getByText('20')).toBeVisible();
  });
});

describe('首页游客态', () => {
  it('余额显示「—」，提醒条写明剩余次数并给「登录」', async () => {
    useDirectory(() => HttpResponse.json(payload));

    renderApp({ viewer: GUEST_VIEWER });

    await screen.findByRole('link', { name: /悉达多-乔达摩/ });
    expect(screen.getByText('还可免费体验 3 次')).toBeVisible();
    expect(screen.getByRole('button', { name: '登录' })).toBeVisible();
    expect(screen.getByText('—')).toBeVisible();
    expect(screen.getByText('鱼元')).toBeVisible();
    expect(screen.queryByText('鱼元用完了，补额后可以继续')).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: '组一场' })).toBeVisible();
  });
});

describe('首页登录', () => {
  it('点「登录」原地取到账号余额，不跳页', async () => {
    useDirectory(() => HttpResponse.json(payload));
    const mePort = createStaticMePort(GUEST_VIEWER);
    const loginPort = {
      signIn: () => {
        mePort.setViewer({
          authed: true,
          balanceFish: 10_000,
          guestRemaining: null,
          profileCompleted: false,
        });
        return Promise.resolve();
      },
    };

    renderApp({ mePort, loginPort });

    const user = userEvent.setup();
    await user.click(await screen.findByRole('button', { name: '登录' }));

    expect(await screen.findByText('10,000')).toBeVisible();
    expect(screen.queryByText(/还可免费体验/)).not.toBeInTheDocument();
    expect(
      screen.getByRole('heading', { level: 1, name: '把最伟大的头脑请到同一张桌前' }),
    ).toBeVisible();
  });

  it('账户状态未取到时余额显示「—」，不先闪游客条', async () => {
    useDirectory(() => HttpResponse.json(payload));

    renderApp({ mePort: createPendingMePort() });

    await screen.findByRole('link', { name: /悉达多-乔达摩/ });
    expect(screen.getByText('—')).toBeVisible();
    expect(screen.queryByText(/还可免费体验/)).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: '登录' })).not.toBeInTheDocument();
  });
});

describe('「全部 43 位」展开', () => {
  it('原位展开与收起，滚动位置不动，目录请求仍只有一次', async () => {
    let requests = 0;
    server.use(
      http.get('*/api/v1/sages', () => {
        requests += 1;
        return HttpResponse.json(payload);
      }),
    );
    const user = userEvent.setup();

    renderApp();

    await screen.findByRole('link', { name: /悉达多-乔达摩/ });
    expect(screen.getAllByRole('link')).toHaveLength(12);

    const scroll = screen.getByRole('main');
    scroll.scrollTop = 420;

    await user.click(screen.getByRole('button', { name: '全部 43 位' }));

    expect(screen.getAllByRole('link')).toHaveLength(43);
    const collapse = screen.getByRole('button', { name: '收起' });
    expect(collapse).toHaveAttribute('aria-expanded', 'true');
    expect(scroll.scrollTop).toBe(420);
    expect(requests).toBe(1);

    await user.click(collapse);

    expect(screen.getAllByRole('link')).toHaveLength(12);
    expect(scroll.scrollTop).toBe(420);
    expect(requests).toBe(1);
  });
});
