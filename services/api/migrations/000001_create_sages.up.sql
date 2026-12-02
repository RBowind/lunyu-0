-- 智者档案。展示用的 life_label 由服务端派生后写入，读取时仍按规则重算。
create table sages (
  id            integer primary key,
  name          text not null,
  title         text not null,
  thoughts      text[] not null,
  portrait_url  text not null,
  welcome       text not null,
  questions     text[] not null,
  persona_prompt text not null,
  birth_label   text not null,
  death_label   text not null,
  life_label    text not null,
  status        text not null default 'online',
  sort_order    integer not null,
  constraint ck_sages_status check (status in ('online', 'offline')),
  constraint ck_sages_questions check (cardinality(questions) = 3),
  constraint ck_sages_thoughts check (cardinality(thoughts) > 0)
);

create index idx_sages_status_sort_order on sages (status, sort_order, id);
