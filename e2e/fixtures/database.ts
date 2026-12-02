import { execFileSync } from 'node:child_process';

// 端到端只通过 psql 预置数据：码没有开放的发放入口，测试直接在库里放 active 码。
const DATABASE_URL =
  process.env.LUNYU_E2E_DATABASE_URL ??
  'postgres://born@127.0.0.1:5432/lunyu_dev?sslmode=disable';

function quote(value: string): string {
  return "'" + value.split("'").join("''") + "'";
}

export function runSQL(statement: string): string {
  return execFileSync(
    'psql',
    [DATABASE_URL, '-v', 'ON_ERROR_STOP=1', '-tA', '-c', statement],
    { encoding: 'utf8' },
  ).trim();
}

export function insertInviteCode(code: string, amountFish = 50_000): void {
  runSQL(
    'insert into invite_codes (code, amount_fish) values (' +
      quote(code) +
      ', ' +
      String(amountFish) +
      ') on conflict (code) do nothing',
  );
}

export function insertRedeemCode(code: string, amountFish = 10_000): void {
  runSQL(
    'insert into redeem_codes (code, amount_fish) values (' +
      quote(code) +
      ', ' +
      String(amountFish) +
      ') on conflict (code) do nothing',
  );
}

export function voidInviteCode(code: string): void {
  runSQL('update invite_codes set status = ' + quote('void') + ' where code = ' + quote(code));
}

export function balanceFish(accountRef: string): number {
  const raw = runSQL(
    'select balance_fish from wallets where account_id = (select id from accounts where account_ref = ' +
      quote(accountRef) +
      ')',
  );
  return Number(raw);
}

export function setBalanceFish(accountRef: string, balanceFish: number): void {
  runSQL(
    'update wallets set balance_fish = ' +
      String(balanceFish) +
      ' where account_id = (select id from accounts where account_ref = ' +
      quote(accountRef) +
      ')',
  );
}
