-- 消息。使用者消息一次写入；应答先落占位行，生成期按行追加正文。
create table messages (
  id              uuid primary key,
  conversation_id uuid not null references conversations(id) on delete cascade,
  round_id        uuid not null references rounds(id) on delete cascade,
  seq             integer not null,
  role            text not null,
  sage_id         integer references sages(id),
  seat_order      smallint,
  content         text not null default '',
  status          text not null,
  first_text_at   timestamptz,
  created_at      timestamptz not null default now(),
  constraint uq_messages_conversation_seq unique (conversation_id, seq),
  constraint ck_messages_role check (role in ('user', 'sage')),
  constraint ck_messages_status check (status in ('thinking', 'speaking', 'done', 'cut')),
  constraint ck_messages_shape check (
    (role = 'user' and sage_id is null and seat_order is null) or
    (role = 'sage' and sage_id is not null and seat_order is not null)
  )
);

create index idx_messages_conversation_seq on messages (conversation_id, seq desc);
