-- 单人运维不再保留“已回收”空壳，历史回收卡的真实删除在此一次性清理。
DELETE FROM client_log_chunks
 WHERE card_id IN (SELECT id FROM cards WHERE status = 'recycled')
    OR device_id IN (
      SELECT d.id FROM devices d JOIN cards c ON c.id = d.card_id
       WHERE c.status = 'recycled'
    );
DELETE FROM client_profiles
 WHERE card_id IN (SELECT id FROM cards WHERE status = 'recycled')
    OR device_id IN (
      SELECT d.id FROM devices d JOIN cards c ON c.id = d.card_id
       WHERE c.status = 'recycled'
    );
DELETE FROM sessions WHERE card_id IN (SELECT id FROM cards WHERE status = 'recycled');
DELETE FROM devices WHERE card_id IN (SELECT id FROM cards WHERE status = 'recycled');
DELETE FROM card_entitlements WHERE card_id IN (SELECT id FROM cards WHERE status = 'recycled');
DELETE FROM entitlement_usage WHERE card_id IN (SELECT id FROM cards WHERE status = 'recycled');
DELETE FROM trial_claims WHERE card_id IN (SELECT id FROM cards WHERE status = 'recycled');
DELETE FROM refresh_history WHERE card_id IN (SELECT id FROM cards WHERE status = 'recycled');
DELETE FROM cards WHERE status = 'recycled';
