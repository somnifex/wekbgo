-- 在启动事务内执行，离线升级使用 psql -1 -v ON_ERROR_STOP=1。
DO $$
DECLARE ns text := current_schema();
        missing boolean;
BEGIN
    EXECUTE format('LOCK TABLE %I.user_kb_pins IN ACCESS EXCLUSIVE MODE', ns);
    EXECUTE format($merge$
        INSERT INTO %1$I.user_resource_favorites(user_id, resource_type, resource_id, created_at)
        SELECT user_id, 'kb', kb_id, pinned_at FROM %1$I.user_kb_pins
        ON CONFLICT (user_id, resource_type, resource_id) DO NOTHING
    $merge$, ns);
    EXECUTE format($check$
        SELECT EXISTS (SELECT FROM %1$I.user_kb_pins p WHERE NOT EXISTS (
            SELECT FROM %1$I.user_resource_favorites f
            WHERE f.user_id=p.user_id AND f.resource_type='kb' AND f.resource_id=p.kb_id))
    $check$, ns) INTO missing;
    IF missing THEN RAISE EXCEPTION 'incomplete knowledge base favorites migration'; END IF;
    EXECUTE format('DROP TABLE %I.user_kb_pins', ns);
END $$;
