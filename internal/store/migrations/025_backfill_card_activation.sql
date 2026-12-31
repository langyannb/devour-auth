-- 修复历史使用记录：部分永久卡已有设备和会话，却仍停在未激活/未使用。
UPDATE cards
   SET activated_at = COALESCE(
         (SELECT MIN(d.first_seen) FROM devices d WHERE d.card_id = cards.id),
         (SELECT MIN(s.created_at) FROM sessions s WHERE s.card_id = cards.id),
         (SELECT MIN(e.ts) FROM events e
           WHERE e.card_id = cards.id AND e.kind = 'login')
       )
 WHERE activated_at IS NULL
   AND (EXISTS (SELECT 1 FROM devices d WHERE d.card_id = cards.id)
        OR EXISTS (SELECT 1 FROM sessions s WHERE s.card_id = cards.id)
        OR EXISTS (SELECT 1 FROM events e
                    WHERE e.card_id = cards.id AND e.kind = 'login'));

UPDATE cards
   SET status = CASE
     WHEN expire_at > 0 AND expire_at <= unixepoch() THEN 'expired'
     WHEN kind = 'count' AND remain_times <= 0 THEN 'exhausted'
     WHEN kind = 'credit' AND points <= 0 THEN 'exhausted'
     WHEN kind = 'timed' AND remaining_seconds <= 0 THEN 'exhausted'
     ELSE 'active'
   END
 WHERE status = 'unused'
   AND activated_at IS NOT NULL;
