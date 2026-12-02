-- 鱼元流水。append-only；idempotency_key 唯一，重复请求不重复入账。
create table ledger_entries (
  id               uuid primary key,
  account_id       uuid references accounts(id),
  kind             text not null,
  amount_fish      integer not null,
  ref_type         text not null,
  ref_id           text not null,
  idempotency_key  text not null,
  created_at       timestamptz not null default now(),
  constraint uq_ledger_entries_idempotency unique (idempotency_key),
  constraint ck_ledger_entries_kind check (kind in ('grant_initial', 'invite', 'redeem', 'charge')),
  constraint ck_ledger_entries_ref_type check (ref_type in ('round', 'code', 'account'))
);

create index idx_ledger_entries_account_created on ledger_entries (account_id, created_at desc);
