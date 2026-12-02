-- 账号。account_ref 是上游账号体系返回的标识，登录时按它 upsert；资料由浮层一次补齐。
create table accounts (
  id                    uuid primary key,
  account_ref           text not null,
  nick                  text,
  avatar_mark           text,
  profile_completed_at  timestamptz,
  created_at            timestamptz not null default now(),
  constraint uq_accounts_account_ref unique (account_ref),
  constraint ck_accounts_nick
    check (nick is null or char_length(nick) between 1 and 12),
  constraint ck_accounts_avatar_mark
    check (avatar_mark is null or avatar_mark in ('鱼', '墨', '问', '论', '席', '灯')),
  constraint ck_accounts_profile
    check ((profile_completed_at is null) or (nick is not null and avatar_mark is not null))
);
