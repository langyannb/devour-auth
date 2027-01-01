-- 稳定的客户端客户档案：卡密、设备和球球号都可能变化，热更新资格绑定这里。
CREATE TABLE client_accounts (
  id          INTEGER PRIMARY KEY,
  app_id      INTEGER NOT NULL REFERENCES apps(id),
  label       TEXT NOT NULL DEFAULT '',
  note        TEXT NOT NULL DEFAULT '',
  created_at  INTEGER NOT NULL,
  updated_at  INTEGER NOT NULL
);

-- 老数据按卡密建一份临时档案；管理员可以在「客户档案」里把新卡关联到旧档案。
INSERT INTO client_accounts(id, app_id, label, note, created_at, updated_at)
SELECT id, app_id, '客户-' || id, '', created_at, created_at FROM cards;

ALTER TABLE cards ADD COLUMN client_account_id INTEGER REFERENCES client_accounts(id);
UPDATE cards SET client_account_id = id WHERE client_account_id IS NULL;
CREATE INDEX idx_cards_client_account ON cards(client_account_id);

-- 文件只存一份，测试包提升为正式包时复用 artifact，不再复制文件。
CREATE TABLE update_artifacts (
  id            INTEGER PRIMARY KEY,
  app_id        INTEGER NOT NULL REFERENCES apps(id),
  component     TEXT NOT NULL,
  file_name     TEXT NOT NULL,
  storage_name  TEXT NOT NULL UNIQUE,
  size_bytes    INTEGER NOT NULL,
  sha256        TEXT NOT NULL,
  created_by    INTEGER NOT NULL,
  created_at    INTEGER NOT NULL
);

-- channel: test 只向 update_release_targets 指定的客户下发；production 向全应用下发。
CREATE TABLE update_releases (
  id                INTEGER PRIMARY KEY,
  app_id            INTEGER NOT NULL REFERENCES apps(id),
  artifact_id       INTEGER NOT NULL REFERENCES update_artifacts(id),
  channel           TEXT NOT NULL CHECK(channel IN ('test', 'production')),
  version           TEXT NOT NULL,
  notes             TEXT NOT NULL DEFAULT '',
  min_host_version  TEXT NOT NULL DEFAULT '1.0.0',
  required          INTEGER NOT NULL DEFAULT 0,
  active            INTEGER NOT NULL DEFAULT 1,
  created_by        INTEGER NOT NULL,
  created_at        INTEGER NOT NULL
);
CREATE INDEX idx_update_releases_app ON update_releases(app_id, active, channel);

CREATE TABLE update_release_targets (
  release_id        INTEGER NOT NULL REFERENCES update_releases(id),
  client_account_id INTEGER NOT NULL REFERENCES client_accounts(id),
  PRIMARY KEY(release_id, client_account_id)
);
