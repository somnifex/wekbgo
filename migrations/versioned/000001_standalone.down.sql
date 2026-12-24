-- 仅用于主动回退全新部署。保留共享扩展，禁止级联删除外部对象。
DROP TABLE IF EXISTS task_scopes, audit_logs,
    auth_tokens,
    chunk_images,
    chunk_revisions,
    chunks,
    data_sources,
    embeddings,
    kb_permissions,
    knowledge_bases,
    knowledge_processing_spans,
    knowledge_tag_relations,
    knowledge_tags,
    knowledges,
    mcp_endpoints,
    model_catalog_configs,
    models,
    resource_access_grants,
    resource_bindings,
    resources,
    storage_backends,
    sync_logs,
    system_settings,
    task_dead_letters,
    task_pending_ops,
    api_keys,
    user_kb_pins,
    user_resource_favorites,
    users,
    vector_stores,
    wiki_folders,
    wiki_page_issues,
    wiki_page_revisions,
    wiki_pages,
    wekbgo_schema;
DROP FUNCTION kb_revoke_membership(), chunk_images_sync(), chunk_images_try_jsonb(text);
DROP SEQUENCE chunks_seq_id_seq, knowledge_tags_seq_id_seq;

DROP TABLE IF EXISTS storage_usage;
DROP FUNCTION IF EXISTS account_storage_bytes();
DROP FUNCTION IF EXISTS remove_deleted_kb_from_scopes();
