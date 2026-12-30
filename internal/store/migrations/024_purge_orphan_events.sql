-- 卡密和旧回收记录已永久删除后，清掉仍引用它们的事件日志。
DELETE FROM events
 WHERE (card_id IS NOT NULL AND NOT EXISTS (
          SELECT 1 FROM cards WHERE cards.id = events.card_id))
    OR (device_id IS NOT NULL AND NOT EXISTS (
          SELECT 1 FROM devices WHERE devices.id = events.device_id));
