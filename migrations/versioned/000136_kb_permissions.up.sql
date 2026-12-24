-- 每个知识库必须在创建事务中初始化授权。角色及成员绑定按同一版本原子更新。
CREATE TABLE IF NOT EXISTS kb_permissions (
    kb_id varchar(36) PRIMARY KEY REFERENCES knowledge_bases(id) ON DELETE CASCADE,
    tenant_id bigint NOT NULL,
    revision bigint NOT NULL CHECK (revision > 0),
    settings jsonb NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS kb_permissions_by_tenant ON kb_permissions (tenant_id);
