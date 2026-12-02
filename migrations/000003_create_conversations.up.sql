-- 会话。单聊按归属方与智者取最近活跃的一条；群聊的阵容落定后不再改。
create table conversations (
  id               uuid primary key,
  kind             text not null,
  owner_type       text not null,
  owner_key        text not null,
  sage_id          integer references sages(id),
  seats            integer[],
  created_at       timestamptz not null default now(),
  last_activity_at timestamptz not null default now(),
  constraint ck_conversations_kind check (kind in ('single', 'group')),
  constraint ck_conversations_owner_type check (owner_type in ('account', 'guest')),
  constraint ck_conversations_sage check (
    (kind = 'single' and sage_id is not null) or (kind = 'group' and sage_id is null)
  ),
  constraint ck_conversations_seats check (seats is null or cardinality(seats) between 3 and 7)
);

create index idx_conversations_owner_sage_active
  on conversations (owner_type, owner_key, sage_id, last_activity_at desc);
