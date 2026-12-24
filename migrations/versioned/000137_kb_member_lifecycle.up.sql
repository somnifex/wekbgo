-- 成员离开租户或账户停用时撤销直接绑定。重新加入不自动恢复旧授权。
CREATE FUNCTION kb_revoke_membership() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    uid text;
    tid bigint;
    item kb_permissions%ROWTYPE;
    remaining jsonb;
BEGIN
    IF TG_TABLE_NAME = 'users' THEN
        uid := OLD.id;
    ELSE
        uid := OLD.user_id;
        tid := OLD.tenant_id;
    END IF;
    FOR item IN SELECT p.* FROM kb_permissions p
        JOIN knowledge_bases k ON k.id = p.kb_id AND k.deleted_at IS NULL
        WHERE (tid IS NULL OR p.tenant_id = tid)
          AND (p.settings->'members') @> jsonb_build_array(jsonb_build_object('user_id', uid))
        ORDER BY p.kb_id FOR UPDATE OF p
    LOOP
        SELECT COALESCE(jsonb_agg(m ORDER BY pos), '[]'::jsonb) INTO remaining
          FROM jsonb_array_elements(item.settings->'members') WITH ORDINALITY AS entries(m, pos)
          WHERE m->>'user_id' <> uid;
        IF NOT (remaining @> '[{"role":"owner"}]'::jsonb) THEN
            RAISE EXCEPTION 'transfer the last knowledge base ownership first' USING ERRCODE = 'KBP01';
        END IF;
        UPDATE kb_permissions SET revision = revision + 1, updated_at = CURRENT_TIMESTAMP,
            settings = settings || jsonb_build_object('members', remaining, 'revision', revision + 1)
            WHERE kb_id = item.kb_id;
    END LOOP;
    RETURN OLD;
END;
$$;

CREATE TRIGGER kb_revoke_tenant_member AFTER UPDATE OF status, deleted_at ON tenant_members
    FOR EACH ROW WHEN (OLD.status = 'active' AND OLD.deleted_at IS NULL AND
                       (NEW.status <> 'active' OR NEW.deleted_at IS NOT NULL)) EXECUTE FUNCTION kb_revoke_membership();
CREATE TRIGGER kb_revoke_user AFTER UPDATE OF is_active, deleted_at ON users
    FOR EACH ROW WHEN (OLD.is_active AND OLD.deleted_at IS NULL AND
                       (NOT NEW.is_active OR NEW.deleted_at IS NOT NULL)) EXECUTE FUNCTION kb_revoke_membership();
CREATE TRIGGER kb_delete_tenant_member AFTER DELETE ON tenant_members
    FOR EACH ROW WHEN (OLD.deleted_at IS NULL AND OLD.status = 'active') EXECUTE FUNCTION kb_revoke_membership();
CREATE TRIGGER kb_delete_user AFTER DELETE ON users
    FOR EACH ROW EXECUTE FUNCTION kb_revoke_membership();
