-- 游客免费次数。设备与出口各记一份，两侧都还有剩余才开轮。
create table guest_devices (
  device_id     text primary key,
  free_used     smallint not null default 0,
  last_ip       inet,
  first_seen_at timestamptz not null default now(),
  last_seen_at  timestamptz not null default now(),
  constraint ck_guest_devices_device_id check (char_length(device_id) between 1 and 128),
  constraint ck_guest_devices_free_used check (free_used between 0 and 3)
);

create table guest_ip_usage (
  ip                inet primary key,
  free_used         smallint not null default 0,
  window_started_at timestamptz not null default now(),
  constraint ck_guest_ip_usage_free_used check (free_used between 0 and 3)
);
