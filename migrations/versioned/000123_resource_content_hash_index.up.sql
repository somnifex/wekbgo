-- 同一租户的不同存储实例分别去重。
CREATE INDEX IF NOT EXISTS idx_resources_tenant_content_hash
  ON resources(tenant_id, storage_backend_id, content_hash)
  WHERE deleted_at IS NULL AND content_hash <> '';
