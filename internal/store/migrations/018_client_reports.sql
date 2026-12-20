-- 客户端日志上报：玩家资料（每台设备一行）与会话日志分块（幂等，按 seq 覆盖）
CREATE TABLE client_profiles (
  device_id   INTEGER PRIMARY KEY REFERENCES devices(id),
  card_id     INTEGER NOT NULL REFERENCES cards(id),
  game_name   TEXT NOT NULL DEFAULT '',
  game_id     TEXT NOT NULL DEFAULT '',
  updated_at  INTEGER NOT NULL
);

CREATE TABLE client_log_chunks (
  device_id   INTEGER NOT NULL REFERENCES devices(id),
  session     TEXT NOT NULL,
  seq         INTEGER NOT NULL,
  card_id     INTEGER NOT NULL REFERENCES cards(id),
  content     TEXT NOT NULL,
  uploaded_at INTEGER NOT NULL,
  PRIMARY KEY (device_id, session, seq)
);
