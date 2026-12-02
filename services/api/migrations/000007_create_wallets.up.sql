-- 余额。与账号一对一，balance_fish 等于该账号流水合计，只由钱包上下文在同一条事务里随流水更新。
create table wallets (
  account_id    uuid primary key references accounts(id) on delete cascade,
  balance_fish  integer not null default 0,
  updated_at    timestamptz not null default now()
);
