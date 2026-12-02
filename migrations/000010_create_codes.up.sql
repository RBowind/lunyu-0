-- 邀请码、兑换码与兑换记录。码入库前统一大写；唯一约束决定「码已用过」，不先查后写。
create table invite_codes (
  code         text primary key,
  amount_fish  integer not null default 50000,
  status       text not null default 'active',
  created_at   timestamptz not null default now(),
  constraint ck_invite_codes_status check (status in ('active', 'void')),
  constraint ck_invite_codes_amount check (amount_fish > 0)
);

create table redeem_codes (
  code         text primary key,
  amount_fish  integer not null default 10000,
  status       text not null default 'active',
  created_at   timestamptz not null default now(),
  constraint ck_redeem_codes_status check (status in ('active', 'void')),
  constraint ck_redeem_codes_amount check (amount_fish > 0)
);

create table code_redemptions (
  id           uuid primary key,
  code_kind    text not null,
  code         text not null,
  account_id   uuid not null references accounts(id) on delete cascade,
  amount_fish  integer not null,
  created_at   timestamptz not null default now(),
  constraint ck_code_redemptions_kind check (code_kind in ('invite', 'redeem')),
  constraint ck_code_redemptions_amount check (amount_fish > 0)
);

create unique index uq_code_redemptions_invite on code_redemptions (code, account_id) where code_kind = 'invite';
create unique index uq_code_redemptions_redeem on code_redemptions (code) where code_kind = 'redeem';
create index idx_code_redemptions_account_created on code_redemptions (account_id, created_at desc);
