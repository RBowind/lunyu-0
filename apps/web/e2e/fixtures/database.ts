import { execFileSync } from 'node:child_process';

// 端到端只通过 psql 预置数据：码没有开放的发放入口，测试直接在库里放 active 码。
const DEFAULT_DATABASE_URL = 'postgres://born@127.0.0.1:5432/lunyu_e2e?sslmode=disable';

// 库名带 _e2e 或 _fix 段才算专用库；工作树分库形如 lunyu_fix_b，也是专用库。
// 指到开发库会让测试数据混进手工验证的账号、余额与码记录。
export function resolveE2eDatabaseUrl(): string {
  const url = process.env.LUNYU_E2E_DATABASE_URL ?? DEFAULT_DATABASE_URL;
  const name = new URL(url).pathname.replace(/^\//, '');
  if (/(^|_)e2e(_|$)/.test(name) || /(^|_)fix(_|$)/.test(name)) return url;
  throw new Error(
    '端到端只连库名带 _e2e 或 _fix 段的库（缺省 lunyu_e2e），当前是「' +
      name +
      '」；请改 LUNYU_E2E_DATABASE_URL，别把测试数据写进开发库。',
  );
}

const DATABASE_URL = resolveE2eDatabaseUrl();

// 主机没装 psql 客户端时，改用容器自带的 psql。
const DB_CONTAINER = process.env.LUNYU_E2E_DB_CONTAINER ?? 'lunyu-postgres';

function quote(value: string): string {
  return "'" + value.split("'").join("''") + "'";
}

export function runSQL(statement: string): string {
  try {
    return execFileSync('psql', [DATABASE_URL, '-v', 'ON_ERROR_STOP=1', '-tA', '-f', '-'], {
      input: statement,
      encoding: 'utf8',
    }).trim();
  } catch (error) {
    // 主机没有 psql 才换容器；连接失败之类的错误照旧抛出去。
    if ((error as NodeJS.ErrnoException).code !== 'ENOENT') throw error;
    const url = new URL(DATABASE_URL);
    return execFileSync(
      'docker',
      [
        'exec',
        '-i',
        DB_CONTAINER,
        'psql',
        '-U',
        decodeURIComponent(url.username),
        '-d',
        url.pathname.replace(/^\//, ''),
        '-v',
        'ON_ERROR_STOP=1',
        '-tA',
        '-f',
        '-',
      ],
      { input: statement, encoding: 'utf8' },
    ).trim();
  }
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
