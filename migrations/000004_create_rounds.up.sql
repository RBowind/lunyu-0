-- 轮次。同一会话同一请求只建一轮，同一时刻只允许一轮在生成。
create table rounds (
  id              uuid primary key,
  conversation_id uuid not null references conversations(id) on delete cascade,
  seq             smallint not null,
  request_id      text not null,
  trigger         text not null,
  mention_sage_id integer references sages(id),
  user_input      text not null,
  status          text not null,
  charged_count   smallint not null default 0,
  created_at      timestamptz not null default now(),
  updated_at      timestamptz not null default now(),
  settled_at      timestamptz,
  constraint uq_rounds_conversation_seq unique (conversation_id, seq),
  constraint uq_rounds_conversation_request unique (conversation_id, request_id),
  constraint ck_rounds_trigger check (trigger in ('question', 'followup', 'mention')),
  constraint ck_rounds_status check (status in ('generating', 'paused', 'settled', 'halted')),
  constraint ck_rounds_mention check (
    (trigger = 'mention' and mention_sage_id is not null) or
    (trigger <> 'mention' and mention_sage_id is null)
  )
);

create unique index uq_rounds_generating on rounds (conversation_id) where status = 'generating';
