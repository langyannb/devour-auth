-- 热更新测试资格改为按设备码，不再维护客户档案。
CREATE TABLE update_release_devices (
  release_id          INTEGER NOT NULL REFERENCES update_releases(id),
  device_fingerprint  TEXT NOT NULL,
  PRIMARY KEY(release_id, device_fingerprint)
);
CREATE INDEX idx_update_release_devices_fp
  ON update_release_devices(device_fingerprint);

-- 兼容已经写入生产的临时客户档案目标：把档案下所有真实设备的指纹迁过来。
INSERT OR IGNORE INTO update_release_devices(release_id, device_fingerprint)
SELECT t.release_id, d.fingerprint
  FROM update_release_targets t
  JOIN cards c ON c.client_account_id = t.client_account_id
  JOIN devices d ON d.card_id = c.id
 WHERE d.fingerprint <> ''
 GROUP BY t.release_id, d.fingerprint;

DROP TABLE update_release_targets;
DROP INDEX IF EXISTS idx_cards_client_account;
ALTER TABLE cards DROP COLUMN client_account_id;
DROP TABLE client_accounts;
