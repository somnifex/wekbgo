-- 在启动事务内执行。离线执行时启用 -bail 并使用 BEGIN IMMEDIATE。
INSERT INTO main.user_resource_favorites(user_id, resource_type, resource_id, created_at)
SELECT user_id, 'kb', kb_id, pinned_at FROM main.user_kb_pins WHERE true
ON CONFLICT (user_id, resource_type, resource_id) DO NOTHING;

-- SQLite 通过 CHECK 约束在合并不完整时中止迁移。
CREATE TEMP TABLE kb_favorites_check (missing INTEGER CHECK (missing=0));
INSERT INTO kb_favorites_check SELECT EXISTS (
    SELECT 1 FROM main.user_kb_pins p WHERE NOT EXISTS (
        SELECT 1 FROM main.user_resource_favorites f
        WHERE f.user_id=p.user_id AND f.resource_type='kb' AND f.resource_id=p.kb_id));
DROP TABLE temp.kb_favorites_check;
DROP TABLE main.user_kb_pins;
