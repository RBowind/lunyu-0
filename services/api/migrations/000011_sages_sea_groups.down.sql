-- 由 cmd/seedgen 生成，仅用于人工回滚 2.0 海域编制。
-- 种子数据保留，避免删到历史会话与消息引用。
alter table conversations drop constraint if exists ck_conversations_seats;
update conversations set seats = seats[1:3] where kind = 'group' and cardinality(seats) = 8;
alter table conversations add constraint ck_conversations_seats check (seats is null or cardinality(seats) between 3 and 7);
alter table sages drop constraint if exists ck_sages_character_type;
alter table sages drop column if exists character_type;
alter table sages drop column if exists sea_group;
