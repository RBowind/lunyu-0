import { QueryClientProvider } from '@tanstack/react-query';
import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it } from 'vitest';
import { createQueryClient } from '../../../bootstrap/queryClient';
import { createStaticTopUpPort, type StaticTopUpPort } from '../../../test/topUpPort';
import { TopUpError } from '../app/topup';
import { TopUpDrawer } from './TopUpDrawer';
import { WalletProvider } from './walletProvider';

function renderDrawer(port: StaticTopUpPort, onClose: () => void = () => {}) {
  const queryClient = createQueryClient();
  return render(
    <QueryClientProvider client={queryClient}>
      <WalletProvider port={port}>
        <TopUpDrawer onClose={onClose} />
      </WalletProvider>
    </QueryClientProvider>,
  );
}

const TEXT = '补额走邀请码或兑换码，不设充值。一个码只能用一次。';

describe('补额抽屉', () => {
  it('展示说明与输入位，没有付费入口', () => {
    renderDrawer(createStaticTopUpPort());

    expect(screen.getByText(TEXT)).toBeVisible();
    expect(screen.getByRole('textbox', { name: '兑换码' })).toBeVisible();
    expect(screen.getByRole('button', { name: '兑换' })).toBeVisible();
    expect(screen.queryByText(/购买/)).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: /充值/ })).not.toBeInTheDocument();
  });

  it('码为空时提示先填码，不发请求', async () => {
    const port = createStaticTopUpPort();
    renderDrawer(port);

    await userEvent.click(screen.getByRole('button', { name: '兑换' }));

    expect(screen.getByRole('alert')).toHaveTextContent('先填一个兑换码');
    expect(port.calls).toHaveLength(0);
  });

  it('兑换成功后显示入账与当前余额', async () => {
    const port = createStaticTopUpPort({ amountFish: 50_000, balanceFish: 59_960, kind: 'invite' });
    renderDrawer(port);

    await userEvent.type(screen.getByRole('textbox', { name: '兑换码' }), '  invite-1  ');
    await userEvent.click(screen.getByRole('button', { name: '兑换' }));

    expect(
      await screen.findByText('补额成功，入账 50,000 鱼元，当前余额 59,960 鱼元。'),
    ).toBeVisible();
    expect(port.calls).toEqual(['invite-1']);
    expect(screen.queryByRole('textbox', { name: '兑换码' })).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: '完成' })).toBeVisible();
  });

  it('兑换失败在抽屉内提示原因', async () => {
    const port = createStaticTopUpPort();
    port.setError(new TopUpError('used', '这个码已经用过了'));
    renderDrawer(port);

    await userEvent.type(screen.getByRole('textbox', { name: '兑换码' }), 'used-1');
    await userEvent.click(screen.getByRole('button', { name: '兑换' }));

    expect(await screen.findByRole('alert')).toHaveTextContent('这个码已经用过了');
    expect(screen.getByRole('textbox', { name: '兑换码' })).toBeVisible();
  });
});
