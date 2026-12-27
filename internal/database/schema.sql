-- WeKBGo 独立部署，空库初始化。扩展由数据库管理，回退时保留。
CREATE EXTENSION IF NOT EXISTS "uuid-ossp";
CREATE EXTENSION IF NOT EXISTS pg_trgm;

CREATE TABLE wekbgo_schema (
    format text PRIMARY KEY CHECK (format = 'standalone-v2')
);
INSERT INTO wekbgo_schema VALUES ('standalone-v2');

CREATE TABLE audit_logs (
    id bigint NOT NULL,
    actor_user_id varchar(64) DEFAULT '' NOT NULL,
    actor_role varchar(32) DEFAULT '' NOT NULL,
    action varchar(64) NOT NULL,
    target_type varchar(32) DEFAULT '' NOT NULL,
    target_id varchar(64) DEFAULT '' NOT NULL,
    target_user_id varchar(36) DEFAULT '' NOT NULL,
    request_path varchar(512) DEFAULT '' NOT NULL,
    request_method varchar(16) DEFAULT '' NOT NULL,
    outcome varchar(16) DEFAULT 'success' NOT NULL,
    details jsonb DEFAULT '{}'::jsonb NOT NULL,
    created_at timestamptz DEFAULT CURRENT_TIMESTAMP NOT NULL,
    scope_type varchar(32) DEFAULT '' NOT NULL,
    scope_id varchar(64) DEFAULT '' NOT NULL
);

CREATE SEQUENCE audit_logs_id_seq;

ALTER SEQUENCE audit_logs_id_seq OWNED BY audit_logs.id;

CREATE TABLE auth_tokens (
    close_digest text,
    close_expires_at timestamptz,
    id varchar(36) DEFAULT uuid_generate_v4() NOT NULL,
    user_id varchar(36) NOT NULL,
    token text NOT NULL,
    token_type varchar(50) NOT NULL,
    expires_at timestamptz NOT NULL,
    is_revoked boolean DEFAULT false NOT NULL,
    created_at timestamptz DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE chunk_images (
    chunk_id varchar(36) NOT NULL,
    image_index integer NOT NULL,
    knowledge_base_id varchar(36) NOT NULL,
    knowledge_id varchar(36) NOT NULL,
    chunk_type varchar(20) DEFAULT '' NOT NULL,
    image_key text NOT NULL,
    url text DEFAULT '' NOT NULL,
    original_url text DEFAULT '' NOT NULL,
    caption text DEFAULT '' NOT NULL,
    ocr_text text DEFAULT '' NOT NULL,
    attrs jsonb DEFAULT '{}'::jsonb NOT NULL,
    is_enabled boolean DEFAULT true NOT NULL,
    status integer DEFAULT 0 NOT NULL,
    created_at timestamptz,
    updated_at timestamptz
);

CREATE TABLE chunk_revisions (
    id varchar(36) NOT NULL,
    knowledge_base_id varchar(36) NOT NULL,
    knowledge_id varchar(36) NOT NULL,
    chunk_id varchar(36) NOT NULL,
    revision integer NOT NULL,
    content text DEFAULT '' NOT NULL,
    is_enabled boolean DEFAULT true NOT NULL,
    editor_id varchar(64) DEFAULT '' NOT NULL,
    edit_source varchar(16) DEFAULT 'user' NOT NULL,
    edited_at timestamptz DEFAULT now() NOT NULL,
    created_at timestamptz DEFAULT now() NOT NULL
);

CREATE SEQUENCE chunks_seq_id_seq
    START WITH 100000000;

CREATE TABLE chunks (
    id varchar(36) DEFAULT uuid_generate_v4() NOT NULL,
    knowledge_base_id varchar(36) NOT NULL,
    knowledge_id varchar(36) NOT NULL,
    content text NOT NULL,
    chunk_index integer NOT NULL,
    is_enabled boolean DEFAULT true NOT NULL,
    start_at integer NOT NULL,
    end_at integer NOT NULL,
    pre_chunk_id varchar(36),
    next_chunk_id varchar(36),
    chunk_type varchar(20) DEFAULT 'text' NOT NULL,
    parent_chunk_id varchar(36),
    image_info text,
    relation_chunks jsonb,
    indirect_relation_chunks jsonb,
    created_at timestamptz DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz DEFAULT CURRENT_TIMESTAMP,
    deleted_at timestamptz,
    metadata jsonb,
    tag_id varchar(36),
    status integer DEFAULT 0 NOT NULL,
    content_hash varchar(64),
    flags integer DEFAULT 1 NOT NULL,
    seq_id bigint DEFAULT nextval('chunks_seq_id_seq'::regclass) NOT NULL,
    video_info text,
    source_content text DEFAULT '' NOT NULL,
    content_revision integer DEFAULT 0 NOT NULL,
    index_status varchar(16) DEFAULT 'ready' NOT NULL,
    last_editor_id varchar(64) DEFAULT '' NOT NULL,
    context_header text DEFAULT '' NOT NULL,
    source_locators jsonb
);

CREATE TABLE data_sources (
    id varchar(36) NOT NULL,
    knowledge_base_id varchar(36) NOT NULL,
    name varchar(255) NOT NULL,
    type varchar(50) NOT NULL,
    config jsonb,
    sync_schedule varchar(100),
    sync_mode varchar(20) DEFAULT 'incremental',
    status varchar(32) DEFAULT 'active',
    conflict_strategy varchar(32) DEFAULT 'overwrite',
    sync_deletions boolean DEFAULT true,
    last_sync_at timestamp without time zone,
    last_sync_cursor jsonb,
    last_sync_result jsonb,
    error_message text,
    sync_log_retention_days integer DEFAULT 30,
    created_at timestamp without time zone DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamp without time zone DEFAULT CURRENT_TIMESTAMP,
    deleted_at timestamp without time zone
);

CREATE TABLE kb_permissions (
    kb_id varchar(36) NOT NULL,
    revision bigint NOT NULL,
    visibility varchar(16) NOT NULL DEFAULT 'restricted' CHECK (visibility IN ('restricted','all_users')),
    published boolean NOT NULL DEFAULT false,
    updated_at timestamptz DEFAULT CURRENT_TIMESTAMP NOT NULL,
    CONSTRAINT kb_permissions_revision_check CHECK ((revision > 0))
);

CREATE TABLE knowledge_bases (
    id varchar(36) DEFAULT uuid_generate_v4() NOT NULL,
    name varchar(255) NOT NULL,
    description text,
    chunking_config jsonb DEFAULT '{"chunk_size": 512, "chunk_overlap": 50, "split_markers": ["\n\n", "\n", "。"], "keep_separator": true}'::jsonb NOT NULL,
    image_processing_config jsonb DEFAULT '{"model_id": "", "enable_multimodal": false}'::jsonb NOT NULL,
    embedding_model_id varchar(64) NOT NULL,
    summary_model_id varchar(64) NOT NULL,
    vlm_config jsonb DEFAULT '{}'::jsonb NOT NULL,
    extract_config jsonb,
    created_at timestamptz DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz DEFAULT CURRENT_TIMESTAMP,
    deleted_at timestamptz,
    is_temporary boolean DEFAULT false NOT NULL,
    type varchar(32) DEFAULT 'document' NOT NULL,
    faq_config jsonb,
    question_generation_config jsonb,
    storage_provider_config jsonb,
    is_pinned boolean DEFAULT false NOT NULL,
    pinned_at timestamptz,
    asr_config jsonb,
    vector_store_id varchar(36),
    wiki_config jsonb,
    indexing_strategy jsonb,
    creator_id varchar(36),
    storage_backend_id varchar(36),
    auto_tag_config jsonb,
    profile_config jsonb,
    generated_profile jsonb
);

CREATE TABLE knowledge_processing_spans (
    id bigint NOT NULL,
    knowledge_id varchar(64) NOT NULL,
    attempt integer DEFAULT 1 NOT NULL,
    span_id varchar(64) NOT NULL,
    parent_span_id varchar(64),
    name varchar(255) NOT NULL,
    kind varchar(16) NOT NULL,
    status varchar(16) NOT NULL,
    input jsonb,
    output jsonb,
    metadata jsonb,
    error_code varchar(64),
    error_message text,
    error_detail text,
    started_at timestamptz,
    finished_at timestamptz,
    duration_ms bigint,
    created_at timestamptz DEFAULT CURRENT_TIMESTAMP NOT NULL,
    updated_at timestamptz DEFAULT CURRENT_TIMESTAMP NOT NULL
);

CREATE SEQUENCE knowledge_processing_spans_id_seq;

ALTER SEQUENCE knowledge_processing_spans_id_seq OWNED BY knowledge_processing_spans.id;

CREATE TABLE knowledge_tag_relations (
    knowledge_id varchar(36) NOT NULL,
    tag_id varchar(36) NOT NULL,
    created_at timestamptz DEFAULT now()
);

CREATE SEQUENCE knowledge_tags_seq_id_seq
    START WITH 10000000;

CREATE TABLE knowledge_tags (
    id varchar(36) NOT NULL,
    knowledge_base_id varchar(36) NOT NULL,
    name varchar(128) NOT NULL,
    color varchar(32),
    sort_order integer DEFAULT 0 NOT NULL,
    created_at timestamptz DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz DEFAULT CURRENT_TIMESTAMP,
    deleted_at timestamptz,
    seq_id bigint DEFAULT nextval('knowledge_tags_seq_id_seq'::regclass) NOT NULL
);

CREATE TABLE knowledges (
    id varchar(36) DEFAULT uuid_generate_v4() NOT NULL,
    knowledge_base_id varchar(36) NOT NULL,
    type varchar(50) NOT NULL,
    title varchar(255) NOT NULL,
    description text,
    source varchar(2048) NOT NULL,
    parse_status varchar(50) DEFAULT 'unprocessed' NOT NULL,
    enable_status varchar(50) DEFAULT 'enabled' NOT NULL,
    embedding_model_id varchar(64),
    file_name varchar(255),
    file_type varchar(50),
    file_size bigint,
    file_path text,
    file_hash varchar(64),
    storage_size bigint DEFAULT 0 NOT NULL,
    metadata jsonb,
    created_at timestamptz DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz DEFAULT CURRENT_TIMESTAMP,
    processed_at timestamptz,
    error_message text,
    deleted_at timestamptz,
    summary_status varchar(32) DEFAULT 'none',
    last_faq_import_result json,
    channel varchar(50) DEFAULT 'web' NOT NULL,
    pending_subtasks_count integer DEFAULT 0 NOT NULL,
    custom_metadata jsonb DEFAULT '{}'::jsonb NOT NULL,
    folder_path varchar(1024) DEFAULT '' NOT NULL,
    profile jsonb
);

CREATE TABLE mcp_endpoints (
    id varchar(36) DEFAULT uuid_generate_v4() NOT NULL,
    name varchar(255) DEFAULT '' NOT NULL,
    description text DEFAULT '' NOT NULL,
    enabled boolean DEFAULT true NOT NULL,
    token_hash varchar(64) DEFAULT '' NOT NULL,
    token_hint varchar(16) DEFAULT '' NOT NULL,
    knowledge_base_ids jsonb DEFAULT '[]'::jsonb NOT NULL,
    tools jsonb DEFAULT '[]'::jsonb NOT NULL,
    default_agent_id varchar(36) DEFAULT '' NOT NULL,
    rate_limit_per_minute integer DEFAULT 60 NOT NULL,
    last_used_at timestamptz,
    created_at timestamptz DEFAULT CURRENT_TIMESTAMP NOT NULL,
    updated_at timestamptz DEFAULT CURRENT_TIMESTAMP NOT NULL,
    deleted_at timestamptz,
    holder_user_id varchar(36),
    action_mode varchar(16) NOT NULL DEFAULT 'inherit'
        CHECK (action_mode IN ('inherit','restricted')),
    allowed_actions jsonb,
    expires_at timestamptz,
    authorization_status varchar(24) NOT NULL DEFAULT 'pending_assignment'
        CHECK (authorization_status IN ('role_bound','pending_assignment','revoked'))
);

CREATE TABLE model_catalog_configs (
    standalone boolean DEFAULT true NOT NULL,
    id integer NOT NULL,
    version bigint DEFAULT 0 NOT NULL,
    "overlay" jsonb NOT NULL,
    history jsonb NOT NULL,
    updated_by varchar(36) DEFAULT '' NOT NULL,
    updated_at timestamptz DEFAULT CURRENT_TIMESTAMP NOT NULL,
    CONSTRAINT model_catalog_configs_id_check CHECK ((id = 1))
);

CREATE TABLE model_channels (
    id varchar(64) PRIMARY KEY,
    name varchar(255) NOT NULL,
    provider varchar(100) NOT NULL,
    source varchar(16) NOT NULL CHECK (source = 'remote'),
    base_url text NOT NULL DEFAULT '',
    interface_type text NOT NULL DEFAULT '',
    extra_config jsonb,
    secrets text NOT NULL DEFAULT '',
    status varchar(16) NOT NULL CHECK (status IN ('active','disabled')),
    is_builtin boolean NOT NULL DEFAULT false,
    managed_by varchar(32) NOT NULL DEFAULT '',
    created_at timestamptz DEFAULT now(),
    updated_at timestamptz DEFAULT now(),
    deleted_at timestamptz
);
CREATE UNIQUE INDEX idx_model_channels_name ON model_channels (lower(name)) WHERE deleted_at IS NULL;

CREATE TABLE models (
    channel_id varchar(64) NOT NULL CONSTRAINT fk_models_channel_id REFERENCES model_channels(id) ON DELETE RESTRICT,
    id varchar(64) DEFAULT uuid_generate_v4() NOT NULL,
    name varchar(255) NOT NULL,
    display_name varchar(255) DEFAULT '' NOT NULL,
    type varchar(50) NOT NULL,
    source varchar(50) NOT NULL,
    description text,
    parameters jsonb NOT NULL,
    is_default boolean DEFAULT false NOT NULL,
    status varchar(50) DEFAULT 'active' NOT NULL,
    created_at timestamptz DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz DEFAULT CURRENT_TIMESTAMP,
    deleted_at timestamptz,
    is_builtin boolean DEFAULT false NOT NULL,
    managed_by varchar(32) DEFAULT '' NOT NULL
);

CREATE INDEX idx_models_channel ON models (channel_id);
CREATE UNIQUE INDEX idx_models_channel_type_name ON models (channel_id, type, name) WHERE deleted_at IS NULL;

CREATE TABLE resource_access_grants (
    id varchar(36) NOT NULL,
    token_hash varchar(64) NOT NULL,
    resource_id varchar(36) NOT NULL,
    access_scope varchar(16) DEFAULT 'read' NOT NULL,
    expires_at timestamptz NOT NULL,
    revoked_at timestamptz,
    created_at timestamptz DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE resource_bindings (
    id varchar(36) NOT NULL,
    resource_id varchar(36) NOT NULL,
    owner_type varchar(32) NOT NULL,
    owner_id varchar(64) NOT NULL,
    relation varchar(32) DEFAULT 'attachment' NOT NULL,
    created_at timestamp without time zone DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE resources (
    id varchar(36) NOT NULL,
    handle varchar(22) NOT NULL,
    storage_backend_id varchar(36) NOT NULL,
    provider varchar(32) NOT NULL,
    physical_path text NOT NULL,
    location_hash varchar(64) NOT NULL,
    kind varchar(32) DEFAULT 'file' NOT NULL,
    mime_type varchar(255) DEFAULT '' NOT NULL,
    original_name varchar(1024) DEFAULT '' NOT NULL,
    size bigint DEFAULT 0 NOT NULL,
    content_hash varchar(64) DEFAULT '' NOT NULL,
    lifecycle varchar(16) DEFAULT 'persistent' NOT NULL,
    expires_at timestamp without time zone,
    state varchar(16) DEFAULT 'active' NOT NULL,
    created_at timestamp without time zone DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamp without time zone DEFAULT CURRENT_TIMESTAMP,
    deleted_at timestamp without time zone,
    CONSTRAINT resources_storage_backend_id_check CHECK (((storage_backend_id)::text <> ''::text))
);

CREATE TABLE storage_backends (
    is_default boolean DEFAULT false NOT NULL,
    id varchar(36) NOT NULL,
    name varchar(255) NOT NULL,
    provider varchar(32) NOT NULL,
    config jsonb DEFAULT '{}'::jsonb NOT NULL,
    source varchar(16) DEFAULT 'user' NOT NULL,
    status varchar(16) DEFAULT 'active' NOT NULL,
    created_at timestamp without time zone DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamp without time zone DEFAULT CURRENT_TIMESTAMP,
    deleted_at timestamp without time zone
);

CREATE TABLE sync_logs (
    id varchar(36) NOT NULL,
    data_source_id varchar(36) NOT NULL,
    status varchar(32) NOT NULL,
    started_at timestamp without time zone DEFAULT CURRENT_TIMESTAMP,
    finished_at timestamp without time zone,
    items_total integer DEFAULT 0,
    items_created integer DEFAULT 0,
    items_updated integer DEFAULT 0,
    items_deleted integer DEFAULT 0,
    items_skipped integer DEFAULT 0,
    items_failed integer DEFAULT 0,
    error_message text,
    result jsonb,
    created_at timestamp without time zone DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamp without time zone DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE system_settings (
    id bigint NOT NULL,
    key varchar(128) NOT NULL,
    value jsonb NOT NULL,
    value_type varchar(16) NOT NULL,
    category varchar(32) NOT NULL,
    description text DEFAULT '' NOT NULL,
    is_secret boolean DEFAULT false NOT NULL,
    requires_restart boolean DEFAULT false NOT NULL,
    last_modified_by varchar(36) DEFAULT '' NOT NULL,
    created_at timestamptz DEFAULT CURRENT_TIMESTAMP NOT NULL,
    updated_at timestamptz DEFAULT CURRENT_TIMESTAMP NOT NULL
);

CREATE SEQUENCE system_settings_id_seq;

ALTER SEQUENCE system_settings_id_seq OWNED BY system_settings.id;

CREATE TABLE task_dead_letters (
    id bigint NOT NULL,
    task_type varchar(64) NOT NULL,
    scope varchar(32) NOT NULL,
    scope_id varchar(64) NOT NULL,
    related_id varchar(64) DEFAULT '' NOT NULL,
    payload jsonb NOT NULL,
    last_error text DEFAULT '' NOT NULL,
    fail_count integer NOT NULL,
    failed_at timestamptz DEFAULT now() NOT NULL
);

CREATE SEQUENCE task_dead_letters_id_seq;

ALTER SEQUENCE task_dead_letters_id_seq OWNED BY task_dead_letters.id;

CREATE TABLE task_pending_ops (
    id bigint NOT NULL,
    task_type varchar(64) NOT NULL,
    scope varchar(32) NOT NULL,
    scope_id varchar(64) NOT NULL,
    op varchar(32) NOT NULL,
    dedup_key varchar(128) DEFAULT '' NOT NULL,
    payload jsonb DEFAULT '{}'::jsonb NOT NULL,
    fail_count integer DEFAULT 0 NOT NULL,
    enqueued_at timestamptz DEFAULT now() NOT NULL,
    claimed_at timestamptz
);

CREATE SEQUENCE task_pending_ops_id_seq;

ALTER SEQUENCE task_pending_ops_id_seq OWNED BY task_pending_ops.id;

CREATE TABLE api_keys (
    id bigint NOT NULL,
    name varchar(128) NOT NULL,
    key_hash varchar(64) NOT NULL,
    api_key text DEFAULT '' NOT NULL,
    knowledge_base_ids jsonb DEFAULT '[]'::jsonb NOT NULL,
    capabilities jsonb DEFAULT '[]'::jsonb NOT NULL,
    last_used_at timestamptz,
    expires_at timestamptz,
    revoked_at timestamptz,
    created_at timestamptz DEFAULT CURRENT_TIMESTAMP NOT NULL,
    updated_at timestamptz DEFAULT CURRENT_TIMESTAMP NOT NULL,
    scope_type varchar(16) DEFAULT 'application' NOT NULL CHECK (scope_type IN ('application', 'platform')),
    owner_id varchar(36),
    holder_user_id varchar(36),
    holder_type varchar(24) NOT NULL DEFAULT 'user'
        CHECK (holder_type IN ('user','service_account','platform')),
    holder_id varchar(36),
    action_mode varchar(16) NOT NULL DEFAULT 'inherit'
        CHECK (action_mode IN ('inherit','restricted')),
    allowed_actions jsonb,
    authorization_status varchar(24) NOT NULL DEFAULT 'pending_assignment'
        CHECK (authorization_status IN ('role_bound','pending_assignment','revoked'))
);

CREATE SEQUENCE api_keys_id_seq;

ALTER SEQUENCE api_keys_id_seq OWNED BY api_keys.id;

CREATE TABLE user_kb_pins (
    user_id varchar(36) NOT NULL,
    kb_id varchar(36) NOT NULL,
    pinned_at timestamptz DEFAULT CURRENT_TIMESTAMP NOT NULL
);

CREATE TABLE user_resource_favorites (
    user_id varchar(36) NOT NULL,
    resource_type varchar(16) NOT NULL,
    resource_id varchar(64) NOT NULL,
    created_at timestamptz DEFAULT CURRENT_TIMESTAMP NOT NULL
);

CREATE TABLE users (
    oidc_issuer text NOT NULL DEFAULT '',
    oidc_subject text NOT NULL DEFAULT '',
    id varchar(36) DEFAULT uuid_generate_v4() NOT NULL,
    username varchar(100) NOT NULL,
    email varchar(255) NOT NULL,
    password_hash varchar(255) NOT NULL,
    avatar varchar(500),
    is_active boolean DEFAULT true NOT NULL,
    created_at timestamptz DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz DEFAULT CURRENT_TIMESTAMP,
    deleted_at timestamptz,
    preferences jsonb DEFAULT '{}'::jsonb NOT NULL,
    is_system_admin boolean DEFAULT false NOT NULL
);

CREATE UNIQUE INDEX users_oidc_identity ON users(oidc_issuer,oidc_subject) WHERE oidc_subject <> '';

CREATE TABLE vector_stores (
    id varchar(36) NOT NULL,
    name varchar(255) NOT NULL,
    engine_type varchar(50) NOT NULL,
    connection_config jsonb DEFAULT '{}'::jsonb NOT NULL,
    index_config jsonb DEFAULT '{}'::jsonb NOT NULL,
    created_at timestamp without time zone DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamp without time zone DEFAULT CURRENT_TIMESTAMP,
    deleted_at timestamp without time zone
);

CREATE TABLE wiki_folders (
    id varchar(36) NOT NULL,
    knowledge_base_id varchar(36) NOT NULL,
    parent_id varchar(36) DEFAULT '' NOT NULL,
    name varchar(255) NOT NULL,
    path varchar(1024) DEFAULT '' NOT NULL,
    depth integer DEFAULT 0 NOT NULL,
    sort_order integer DEFAULT 0 NOT NULL,
    created_at timestamptz DEFAULT now() NOT NULL,
    updated_at timestamptz DEFAULT now() NOT NULL,
    deleted_at timestamptz
);

CREATE TABLE wiki_page_issues (
    id varchar(36) NOT NULL,
    knowledge_base_id varchar(36) NOT NULL,
    slug varchar(255) NOT NULL,
    issue_type varchar(50) NOT NULL,
    description text NOT NULL,
    suspected_knowledge_ids jsonb,
    status varchar(20) DEFAULT 'pending' NOT NULL,
    reported_by varchar(100) NOT NULL,
    created_at timestamptz DEFAULT CURRENT_TIMESTAMP,
    updated_at timestamptz DEFAULT CURRENT_TIMESTAMP,
    deleted_at timestamptz
);

CREATE TABLE wiki_page_revisions (
    id varchar(36) NOT NULL,
    knowledge_base_id varchar(36) NOT NULL,
    page_id varchar(36) NOT NULL,
    slug varchar(255) NOT NULL,
    version integer NOT NULL,
    title varchar(512) DEFAULT '' NOT NULL,
    page_type varchar(32) DEFAULT 'summary' NOT NULL,
    status varchar(32) DEFAULT 'published' NOT NULL,
    content text DEFAULT '' NOT NULL,
    summary text DEFAULT '' NOT NULL,
    aliases jsonb DEFAULT '[]'::jsonb,
    edit_source varchar(16) DEFAULT '' NOT NULL,
    editor_id varchar(64) DEFAULT '' NOT NULL,
    edited_at timestamptz DEFAULT now() NOT NULL,
    created_at timestamptz DEFAULT now() NOT NULL
);

CREATE TABLE wiki_pages (
    id varchar(36) NOT NULL,
    knowledge_base_id varchar(36) NOT NULL,
    slug varchar(255) NOT NULL,
    title varchar(512) DEFAULT '' NOT NULL,
    page_type varchar(32) DEFAULT 'summary' NOT NULL,
    status varchar(32) DEFAULT 'published' NOT NULL,
    content text DEFAULT '' NOT NULL,
    summary text DEFAULT '' NOT NULL,
    parent_slug varchar(255) DEFAULT '' NOT NULL,
    folder_id varchar(36) DEFAULT '' NOT NULL,
    category_path jsonb DEFAULT '[]'::jsonb,
    wiki_path varchar(1024) DEFAULT '' NOT NULL,
    depth integer DEFAULT 0 NOT NULL,
    sort_order integer DEFAULT 0 NOT NULL,
    source_refs jsonb DEFAULT '[]'::jsonb,
    chunk_refs jsonb DEFAULT '[]'::jsonb,
    in_links jsonb DEFAULT '[]'::jsonb,
    out_links jsonb DEFAULT '[]'::jsonb,
    page_metadata jsonb DEFAULT '{}'::jsonb,
    aliases jsonb DEFAULT '[]'::jsonb,
    version integer DEFAULT 1 NOT NULL,
    created_at timestamptz DEFAULT now() NOT NULL,
    updated_at timestamptz DEFAULT now() NOT NULL,
    deleted_at timestamptz,
    last_edit_source varchar(16) DEFAULT '' NOT NULL,
    last_editor_id varchar(64) DEFAULT '' NOT NULL
);

ALTER TABLE audit_logs ALTER COLUMN id SET DEFAULT nextval('audit_logs_id_seq'::regclass);

ALTER TABLE knowledge_processing_spans ALTER COLUMN id SET DEFAULT nextval('knowledge_processing_spans_id_seq'::regclass);

ALTER TABLE system_settings ALTER COLUMN id SET DEFAULT nextval('system_settings_id_seq'::regclass);

ALTER TABLE task_dead_letters ALTER COLUMN id SET DEFAULT nextval('task_dead_letters_id_seq'::regclass);

ALTER TABLE task_pending_ops ALTER COLUMN id SET DEFAULT nextval('task_pending_ops_id_seq'::regclass);

ALTER TABLE api_keys ALTER COLUMN id SET DEFAULT nextval('api_keys_id_seq'::regclass);

ALTER TABLE audit_logs
    ADD CONSTRAINT audit_logs_pkey PRIMARY KEY (id);

ALTER TABLE auth_tokens
    ADD CONSTRAINT auth_tokens_pkey PRIMARY KEY (id);

ALTER TABLE chunk_images
    ADD CONSTRAINT chunk_images_pkey PRIMARY KEY (chunk_id, image_index);

ALTER TABLE chunk_revisions
    ADD CONSTRAINT chunk_revisions_pkey PRIMARY KEY (id);

ALTER TABLE chunks
    ADD CONSTRAINT chunks_pkey PRIMARY KEY (id);

ALTER TABLE data_sources
    ADD CONSTRAINT data_sources_pkey PRIMARY KEY (id);

ALTER TABLE kb_permissions
    ADD CONSTRAINT kb_permissions_pkey PRIMARY KEY (kb_id);

ALTER TABLE knowledge_bases
    ADD CONSTRAINT knowledge_bases_pkey PRIMARY KEY (id);

ALTER TABLE knowledge_processing_spans
    ADD CONSTRAINT knowledge_processing_spans_pkey PRIMARY KEY (id);

ALTER TABLE knowledge_tag_relations
    ADD CONSTRAINT knowledge_tag_relations_pkey PRIMARY KEY (knowledge_id, tag_id);

ALTER TABLE knowledge_tags
    ADD CONSTRAINT knowledge_tags_pkey PRIMARY KEY (id);

ALTER TABLE knowledges
    ADD CONSTRAINT knowledges_pkey PRIMARY KEY (id);

ALTER TABLE mcp_endpoints
    ADD CONSTRAINT mcp_endpoints_pkey PRIMARY KEY (id);

ALTER TABLE model_catalog_configs
    ADD CONSTRAINT model_catalog_configs_pkey PRIMARY KEY (id);

ALTER TABLE models
    ADD CONSTRAINT models_pkey PRIMARY KEY (id);

ALTER TABLE resource_access_grants
    ADD CONSTRAINT resource_access_grants_pkey PRIMARY KEY (id);

ALTER TABLE resource_access_grants
    ADD CONSTRAINT resource_access_grants_token_hash_key UNIQUE (token_hash);

ALTER TABLE resource_bindings
    ADD CONSTRAINT resource_bindings_pkey PRIMARY KEY (id);

ALTER TABLE resources
    ADD CONSTRAINT resources_handle_key UNIQUE (handle);

ALTER TABLE resources
    ADD CONSTRAINT resources_pkey PRIMARY KEY (id);

ALTER TABLE storage_backends
    ADD CONSTRAINT storage_backends_pkey PRIMARY KEY (id);

ALTER TABLE sync_logs
    ADD CONSTRAINT sync_logs_pkey PRIMARY KEY (id);

ALTER TABLE system_settings
    ADD CONSTRAINT system_settings_key_key UNIQUE (key);

ALTER TABLE system_settings
    ADD CONSTRAINT system_settings_pkey PRIMARY KEY (id);

ALTER TABLE task_dead_letters
    ADD CONSTRAINT task_dead_letters_pkey PRIMARY KEY (id);

ALTER TABLE task_pending_ops
    ADD CONSTRAINT task_pending_ops_pkey PRIMARY KEY (id);

ALTER TABLE api_keys
    ADD CONSTRAINT api_keys_key_hash_key UNIQUE (key_hash);

ALTER TABLE api_keys
    ADD CONSTRAINT api_keys_pkey PRIMARY KEY (id);

ALTER TABLE knowledge_processing_spans
    ADD CONSTRAINT uq_kpspan_attempt_span UNIQUE (knowledge_id, attempt, span_id);

ALTER TABLE user_kb_pins
    ADD CONSTRAINT user_kb_pins_pkey PRIMARY KEY (user_id, kb_id);

ALTER TABLE user_resource_favorites
    ADD CONSTRAINT user_resource_favorites_pkey PRIMARY KEY (user_id, resource_type, resource_id);

ALTER TABLE users
    ADD CONSTRAINT users_email_key UNIQUE (email);

ALTER TABLE users
    ADD CONSTRAINT users_pkey PRIMARY KEY (id);

ALTER TABLE users
    ADD CONSTRAINT users_username_key UNIQUE (username);

ALTER TABLE vector_stores
    ADD CONSTRAINT vector_stores_pkey PRIMARY KEY (id);

ALTER TABLE wiki_folders
    ADD CONSTRAINT wiki_folders_pkey PRIMARY KEY (id);

ALTER TABLE wiki_page_issues
    ADD CONSTRAINT wiki_page_issues_pkey PRIMARY KEY (id);

ALTER TABLE wiki_page_revisions
    ADD CONSTRAINT wiki_page_revisions_pkey PRIMARY KEY (id);

ALTER TABLE wiki_pages
    ADD CONSTRAINT wiki_pages_pkey PRIMARY KEY (id);

CREATE INDEX idx_audit_logs_actor ON audit_logs (actor_user_id);

CREATE INDEX idx_audit_logs_created_at ON audit_logs (created_at);

CREATE INDEX idx_audit_logs_action ON audit_logs (action);

CREATE INDEX idx_audit_logs_scope_desc ON audit_logs (scope_type, scope_id, id DESC);

CREATE INDEX idx_auth_tokens_expires_at ON auth_tokens (expires_at);

CREATE INDEX idx_auth_tokens_token ON auth_tokens (token);

CREATE INDEX idx_auth_tokens_token_type ON auth_tokens (token_type);

CREATE INDEX idx_auth_tokens_user_id ON auth_tokens (user_id);

CREATE INDEX idx_chunk_images_caption_trgm ON chunk_images USING gin (caption gin_trgm_ops) WITH (fastupdate=off);

CREATE INDEX idx_chunk_images_copies ON chunk_images (knowledge_base_id, image_key, updated_at, chunk_id, image_index);

CREATE INDEX idx_chunk_images_listing ON chunk_images (knowledge_base_id, created_at, chunk_id, image_index);

CREATE INDEX idx_chunk_images_ocr_trgm ON chunk_images USING gin (ocr_text gin_trgm_ops) WITH (fastupdate=off);

CREATE UNIQUE INDEX idx_chunk_revisions_chunk_revision ON chunk_revisions (chunk_id, revision);

CREATE INDEX idx_chunk_revisions_chunk ON chunk_revisions (chunk_id);

CREATE INDEX idx_chunks_kb ON chunks (knowledge_base_id);

CREATE INDEX idx_chunks_knowledge_enabled ON chunks (knowledge_id, is_enabled, deleted_at);

CREATE INDEX idx_chunks_parent_id ON chunks (parent_chunk_id);

CREATE UNIQUE INDEX idx_chunks_seq_id ON chunks (seq_id);

CREATE INDEX idx_chunks_tag ON chunks (tag_id);

CREATE INDEX idx_data_sources_deleted_at ON data_sources (deleted_at);

CREATE INDEX idx_data_sources_knowledge_base_id ON data_sources (knowledge_base_id);

CREATE INDEX idx_data_sources_status ON data_sources (status);

CREATE INDEX idx_data_sources_type ON data_sources (type);

CREATE INDEX idx_knowledge_bases_storage_backend ON knowledge_bases (storage_backend_id);

CREATE INDEX idx_knowledge_bases_creator ON knowledge_bases (creator_id);

CREATE INDEX idx_knowledge_bases_vector_store ON knowledge_bases (vector_store_id);

CREATE INDEX idx_knowledge_tags_kb ON knowledge_tags (knowledge_base_id);

CREATE UNIQUE INDEX idx_knowledge_tags_kb_name ON knowledge_tags (knowledge_base_id, name);

CREATE UNIQUE INDEX idx_knowledge_tags_seq_id ON knowledge_tags (seq_id);

CREATE INDEX idx_knowledges_base_id ON knowledges (knowledge_base_id);

CREATE INDEX idx_knowledges_enable_status ON knowledges (enable_status);

CREATE INDEX idx_knowledges_folder_path ON knowledges (knowledge_base_id, folder_path);

CREATE INDEX idx_knowledges_kb_metadata_external_id ON knowledges (knowledge_base_id, ((metadata ->> 'external_id'::text)) text_pattern_ops) WHERE (deleted_at IS NULL);

CREATE INDEX idx_knowledges_parse_status ON knowledges (parse_status);

CREATE INDEX idx_knowledges_summary_status ON knowledges (summary_status);

CREATE INDEX idx_kpspan_knowledge_attempt ON knowledge_processing_spans (knowledge_id, attempt);

CREATE INDEX idx_kpspan_parent ON knowledge_processing_spans (parent_span_id) WHERE (parent_span_id IS NOT NULL);

CREATE INDEX idx_kpspan_status_started ON knowledge_processing_spans (status, started_at);

CREATE INDEX idx_ktr_knowledge ON knowledge_tag_relations (knowledge_id);

CREATE INDEX idx_ktr_tag ON knowledge_tag_relations (tag_id);

CREATE INDEX idx_mcp_endpoints_deleted ON mcp_endpoints (deleted_at) WHERE (deleted_at IS NOT NULL);

CREATE UNIQUE INDEX idx_mcp_endpoints_token_hash ON mcp_endpoints (token_hash) WHERE (((token_hash)::text <> ''::text) AND (deleted_at IS NULL));

CREATE INDEX idx_models_is_builtin ON models (is_builtin);

CREATE INDEX idx_models_managed_by_yaml ON models (managed_by) WHERE ((managed_by)::text <> ''::text);

CREATE INDEX idx_models_source ON models (source);

CREATE INDEX idx_models_type ON models (type);

CREATE INDEX idx_resource_access_grants_expires ON resource_access_grants (expires_at);

CREATE INDEX idx_resource_access_grants_resource ON resource_access_grants (resource_id);

CREATE INDEX idx_resource_bindings_owner ON resource_bindings (owner_type, owner_id);

CREATE UNIQUE INDEX idx_resource_bindings_unique ON resource_bindings (resource_id, owner_type, owner_id, relation);

CREATE INDEX idx_resources_backend ON resources (storage_backend_id);

CREATE INDEX idx_resources_content_hash ON resources (storage_backend_id, content_hash) WHERE ((deleted_at IS NULL) AND ((content_hash)::text <> ''::text));

CREATE UNIQUE INDEX idx_resources_location ON resources (location_hash) WHERE (deleted_at IS NULL);

CREATE UNIQUE INDEX idx_storage_default ON storage_backends (is_default) WHERE is_default AND deleted_at IS NULL;
CREATE UNIQUE INDEX idx_storage_backends_name ON storage_backends (name) WHERE (deleted_at IS NULL);

CREATE INDEX idx_sync_logs_data_source_id ON sync_logs (data_source_id);

CREATE INDEX idx_sync_logs_started_at ON sync_logs (started_at);

CREATE INDEX idx_sync_logs_status ON sync_logs (status);

CREATE INDEX idx_system_settings_category ON system_settings (category);

CREATE INDEX idx_task_dead_letters_scope ON task_dead_letters (scope, scope_id, failed_at DESC);

CREATE INDEX idx_task_dead_letters_task_type ON task_dead_letters (task_type, failed_at DESC);

CREATE INDEX idx_task_dead_letters_failed_at ON task_dead_letters (failed_at DESC);

CREATE INDEX idx_task_pending_ops_scope ON task_pending_ops (task_type, scope, scope_id, id);

CREATE INDEX idx_api_keys_revoked_at ON api_keys (revoked_at);

CREATE INDEX idx_api_keys_scope_type ON api_keys (scope_type);

CREATE INDEX idx_user_kb_pins_user_pinned_at ON user_kb_pins (user_id, pinned_at DESC);

CREATE INDEX idx_user_resource_favorites_user_type_created_at ON user_resource_favorites (user_id, resource_type, created_at DESC);

CREATE INDEX idx_users_deleted_at ON users (deleted_at);

CREATE INDEX idx_users_is_system_admin ON users (is_system_admin);

CREATE INDEX idx_vector_stores_deleted_at ON vector_stores (deleted_at);

CREATE INDEX idx_vector_stores_engine_type ON vector_stores (engine_type);

CREATE UNIQUE INDEX idx_vector_stores_name ON vector_stores (name) WHERE (deleted_at IS NULL);

CREATE INDEX idx_wiki_folders_deleted_at ON wiki_folders (deleted_at);

CREATE INDEX idx_wiki_folders_parent ON wiki_folders (knowledge_base_id, parent_id);

CREATE UNIQUE INDEX idx_wiki_folders_parent_name ON wiki_folders (knowledge_base_id, parent_id, name) WHERE (deleted_at IS NULL);

CREATE INDEX idx_wiki_page_issues_knowledge_base_id ON wiki_page_issues (knowledge_base_id);

CREATE INDEX idx_wiki_page_issues_slug ON wiki_page_issues (slug);

CREATE INDEX idx_wiki_page_issues_status ON wiki_page_issues (status);

CREATE INDEX idx_wiki_page_revisions_kb_slug ON wiki_page_revisions (knowledge_base_id, slug);

CREATE UNIQUE INDEX idx_wiki_page_revisions_page_version ON wiki_page_revisions (page_id, version);

CREATE INDEX idx_wiki_pages_deleted_at ON wiki_pages (deleted_at);

CREATE INDEX idx_wiki_pages_folder ON wiki_pages (knowledge_base_id, folder_id);

CREATE INDEX idx_wiki_pages_folder_id ON wiki_pages (folder_id);

CREATE INDEX idx_wiki_pages_fulltext ON wiki_pages USING gin (to_tsvector('simple'::regconfig, (((COALESCE(title, ''))::text || ' '::text) || COALESCE(content, ''::text))));

CREATE INDEX idx_wiki_pages_kb_id ON wiki_pages (knowledge_base_id);

CREATE UNIQUE INDEX idx_wiki_pages_kb_slug ON wiki_pages (knowledge_base_id, slug) WHERE (deleted_at IS NULL);

CREATE INDEX idx_wiki_pages_page_type ON wiki_pages (knowledge_base_id, page_type);

CREATE INDEX idx_wiki_pages_parent_slug ON wiki_pages (knowledge_base_id, parent_slug);

CREATE INDEX idx_wiki_pages_source_refs ON wiki_pages USING gin (source_refs jsonb_path_ops);

CREATE INDEX idx_wiki_pages_source_refs_text ON wiki_pages USING gin (to_tsvector('simple'::regconfig, (source_refs)::text));

CREATE INDEX idx_wiki_pages_title_trgm ON wiki_pages USING gin (lower((title)::text) gin_trgm_ops);

CREATE INDEX idx_wiki_pages_tree ON wiki_pages (knowledge_base_id, page_type, wiki_path, sort_order, title);

CREATE FUNCTION chunk_images_sync() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
DECLARE
    doc JSONB;
BEGIN
    IF TG_OP = 'UPDATE' AND OLD.deleted_at IS NULL AND NEW.deleted_at IS NULL
       AND OLD.image_info IS NOT DISTINCT FROM NEW.image_info
       AND OLD.knowledge_base_id = NEW.knowledge_base_id
       AND OLD.knowledge_id = NEW.knowledge_id AND OLD.chunk_type IS NOT DISTINCT FROM NEW.chunk_type THEN
        UPDATE chunk_images
        SET is_enabled = NEW.is_enabled, status = COALESCE(NEW.status, 0),
            created_at = NEW.created_at, updated_at = NEW.updated_at
        WHERE chunk_id = NEW.id;
        RETURN NULL;
    END IF;

    IF TG_OP <> 'INSERT' THEN
        DELETE FROM chunk_images WHERE chunk_id = OLD.id;
    END IF;
    IF TG_OP <> 'DELETE' AND NEW.deleted_at IS NULL THEN
        doc := chunk_images_try_jsonb(NEW.image_info);
        IF jsonb_typeof(doc) = 'array' THEN
            INSERT INTO chunk_images (
                chunk_id, image_index, knowledge_base_id, knowledge_id, chunk_type,
                image_key, url, original_url, caption, ocr_text, attrs,
                is_enabled, status, created_at, updated_at
            )
            SELECT NEW.id, (e.idx - 1)::int, NEW.knowledge_base_id, NEW.knowledge_id,
                   COALESCE(NEW.chunk_type, ''),
                   COALESCE(NULLIF(e.img->>'url', ''), NULLIF(e.img->>'original_url', ''),
                            NEW.id || '#' || (e.idx - 1)),
                   COALESCE(e.img->>'url', ''), COALESCE(e.img->>'original_url', ''),
                   COALESCE(e.img->>'caption', ''), COALESCE(e.img->>'ocr_text', ''),
                   CASE WHEN jsonb_typeof(e.img->'attrs'->'attrs') = 'object'
                        THEN e.img->'attrs'->'attrs' ELSE '{}'::jsonb END,
                   NEW.is_enabled, COALESCE(NEW.status, 0), NEW.created_at, NEW.updated_at
            FROM jsonb_array_elements(doc) WITH ORDINALITY AS e(img, idx)
            WHERE jsonb_typeof(e.img) = 'object';
        END IF;
    END IF;
    RETURN NULL;
END $$;

CREATE FUNCTION chunk_images_try_jsonb(raw text) RETURNS jsonb
    LANGUAGE plpgsql IMMUTABLE
    AS $$
BEGIN
    IF raw IS NULL OR raw NOT LIKE '[%' THEN
        RETURN NULL;
    END IF;
    RETURN raw::jsonb;
EXCEPTION WHEN others THEN
    RETURN NULL;
END $$;

CREATE TRIGGER trg_chunk_images_delete AFTER DELETE ON chunks FOR EACH ROW WHEN ((old.image_info ~~ '[%'::text)) EXECUTE FUNCTION chunk_images_sync();

CREATE TRIGGER trg_chunk_images_insert AFTER INSERT ON chunks FOR EACH ROW WHEN ((new.image_info ~~ '[%'::text)) EXECUTE FUNCTION chunk_images_sync();

CREATE TRIGGER trg_chunk_images_update AFTER UPDATE ON chunks
    FOR EACH ROW WHEN ((OLD.image_info LIKE '[%' OR NEW.image_info LIKE '[%') AND
        (OLD.image_info, OLD.is_enabled, OLD.status, OLD.deleted_at, OLD.knowledge_base_id,
         OLD.knowledge_id, OLD.chunk_type, OLD.created_at, OLD.updated_at) IS DISTINCT FROM
        (NEW.image_info, NEW.is_enabled, NEW.status, NEW.deleted_at, NEW.knowledge_base_id,
         NEW.knowledge_id, NEW.chunk_type, NEW.created_at, NEW.updated_at))
    EXECUTE FUNCTION chunk_images_sync();

ALTER TABLE auth_tokens
    ADD CONSTRAINT fk_auth_tokens_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE;

ALTER TABLE kb_permissions
    ADD CONSTRAINT kb_permissions_kb_id_fkey FOREIGN KEY (kb_id) REFERENCES knowledge_bases(id) ON DELETE CASCADE;

ALTER TABLE resource_access_grants
    ADD CONSTRAINT resource_access_grants_resource_id_fkey FOREIGN KEY (resource_id) REFERENCES resources(id) ON DELETE CASCADE;

ALTER TABLE resource_bindings
    ADD CONSTRAINT resource_bindings_resource_id_fkey FOREIGN KEY (resource_id) REFERENCES resources(id) ON DELETE CASCADE;

ALTER TABLE sync_logs
    ADD CONSTRAINT sync_logs_data_source_id_fkey FOREIGN KEY (data_source_id) REFERENCES data_sources(id) ON DELETE CASCADE;

INSERT INTO model_catalog_configs (id, version, overlay, history)
VALUES (1, 0, '{"providers":{}}', '[]');

-- 只有使用内置 PostgreSQL 检索时才需要向量和全文扩展。
DO $search$
BEGIN
    IF current_setting('app.skip_embedding', true) = 'true' THEN
        RETURN;
    END IF;
    CREATE EXTENSION IF NOT EXISTS vector;
    CREATE EXTENSION IF NOT EXISTS pg_search;
    CREATE TABLE embeddings (
        id integer NOT NULL,
        created_at timestamptz DEFAULT CURRENT_TIMESTAMP,
        updated_at timestamptz DEFAULT CURRENT_TIMESTAMP,
        source_id varchar(64) NOT NULL,
        source_type integer NOT NULL,
        chunk_id varchar(64),
        knowledge_id varchar(64),
        knowledge_base_id varchar(64),
        content text,
        dimension integer NOT NULL,
        embedding halfvec,
        is_enabled boolean DEFAULT true,
        tag_id varchar(36)
    );

    CREATE SEQUENCE embeddings_id_seq
        AS integer;

    ALTER SEQUENCE embeddings_id_seq OWNED BY embeddings.id;

    ALTER TABLE embeddings ALTER COLUMN id SET DEFAULT nextval('embeddings_id_seq'::regclass);

    ALTER TABLE embeddings
        ADD CONSTRAINT embeddings_pkey PRIMARY KEY (id);

    CREATE INDEX embeddings_embedding_idx_1024 ON embeddings USING hnsw (((embedding)::halfvec(1024)) halfvec_cosine_ops) WITH (m='16', ef_construction='64') WHERE (dimension = 1024);

    CREATE INDEX embeddings_embedding_idx_3584 ON embeddings USING hnsw (((embedding)::halfvec(3584)) halfvec_cosine_ops) WITH (m='16', ef_construction='64') WHERE (dimension = 3584);

    CREATE INDEX embeddings_embedding_idx_798 ON embeddings USING hnsw (((embedding)::halfvec(798)) halfvec_cosine_ops) WITH (m='16', ef_construction='64') WHERE (dimension = 798);

    CREATE INDEX embeddings_search_idx ON embeddings USING bm25 (id, knowledge_base_id, content, knowledge_id, chunk_id) WITH (key_field=id, text_fields='{
                    "content": {
                      "tokenizer": {"type": "chinese_lindera"}
                    }
                }');

    CREATE UNIQUE INDEX embeddings_unique_source ON embeddings (source_id, source_type);

    CREATE INDEX idx_embeddings_chunk_id ON embeddings (chunk_id);

    CREATE INDEX idx_embeddings_is_enabled ON embeddings (is_enabled);

    CREATE INDEX idx_embeddings_knowledge_base_id ON embeddings (knowledge_base_id);

    CREATE INDEX idx_embeddings_knowledge_id ON embeddings (knowledge_id);

    CREATE INDEX idx_embeddings_tag_id ON embeddings (tag_id);
END $search$;

CREATE TABLE task_scopes (
 id varchar(36) PRIMARY KEY, kind text NOT NULL, source_id varchar(36) NOT NULL,
 target_id varchar(36) NOT NULL DEFAULT '', create_target boolean NOT NULL DEFAULT false,
 user_id text NOT NULL DEFAULT '', key_id bigint NOT NULL DEFAULT 0,
 faq_cleanup jsonb,
 mapping_version bigint NOT NULL DEFAULT 0, payload_hash varchar(64) NOT NULL, created_at timestamptz NOT NULL DEFAULT now(),
 CHECK (source_id <> '' AND (user_id <> '' OR key_id > 0))
);

-- 每个物理位置只登记一次。引用计数不影响物理字节，用量随最后一次释放回收。
CREATE TABLE storage_usage (
    object_bytes bigint NOT NULL DEFAULT 0 CHECK (object_bytes >= 0),
    index_bytes bigint NOT NULL DEFAULT 0 CHECK (index_bytes >= 0)
);
CREATE UNIQUE INDEX storage_usage_one_row ON storage_usage ((true));
INSERT INTO storage_usage DEFAULT VALUES;
CREATE FUNCTION account_storage_bytes() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
    before_size bigint := 0;
    after_size bigint := 0;
    delta bigint;
    used bigint;
    capacity bigint;
BEGIN
    IF TG_OP <> 'INSERT' AND OLD.deleted_at IS NULL THEN
        IF TG_TABLE_NAME = 'resources' THEN before_size := greatest(OLD.size,0);
        ELSE before_size := greatest(OLD.storage_size,0); END IF;
    END IF;
    IF TG_OP <> 'DELETE' AND NEW.deleted_at IS NULL THEN
        IF TG_TABLE_NAME = 'resources' THEN after_size := greatest(NEW.size,0);
        ELSE after_size := greatest(NEW.storage_size,0); END IF;
    END IF;
    delta := after_size - before_size;
    IF delta = 0 THEN RETURN NULL; END IF;
    UPDATE storage_usage SET
        object_bytes = object_bytes + CASE WHEN TG_TABLE_NAME = 'resources' THEN delta ELSE 0 END,
        index_bytes = index_bytes + CASE WHEN TG_TABLE_NAME = 'knowledges' THEN delta ELSE 0 END
    RETURNING object_bytes + index_bytes INTO STRICT used;
    IF delta > 0 THEN
        SELECT (value::text)::bigint * 1048576 INTO capacity FROM system_settings WHERE key='storage.quota_mb';
        IF capacity > 0 AND used > capacity THEN
            RAISE EXCEPTION 'Storage quota exceeded' USING ERRCODE='P5070';
        END IF;
    END IF;
    RETURN NULL;
END $$;
CREATE TRIGGER resource_bytes AFTER INSERT OR DELETE OR UPDATE OF size,deleted_at ON resources
    FOR EACH ROW EXECUTE FUNCTION account_storage_bytes();
CREATE TRIGGER index_bytes AFTER INSERT OR DELETE OR UPDATE OF storage_size,deleted_at ON knowledges
    FOR EACH ROW EXECUTE FUNCTION account_storage_bytes();

-- 全新部署的统一角色、知识库授权和凭证绑定。
CREATE TABLE roles (
    id varchar(36) PRIMARY KEY DEFAULT uuid_generate_v4()::text,
    code varchar(96) NOT NULL,
    name varchar(128) NOT NULL,
    description text NOT NULL DEFAULT '',
    kind varchar(16) NOT NULL CHECK (kind IN ('business','iam','hybrid')),
    status varchar(16) NOT NULL DEFAULT 'active' CHECK (status IN ('active','disabled')),
    assignable_to_key boolean NOT NULL DEFAULT false,
    revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0),
    created_by varchar(36),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    deleted_at timestamptz
);
CREATE UNIQUE INDEX idx_roles_code_active ON roles (code) WHERE deleted_at IS NULL;

CREATE TABLE role_permissions (
    role_id varchar(36) NOT NULL REFERENCES roles(id) ON DELETE CASCADE,
    action varchar(96) NOT NULL,
    allowed boolean NOT NULL DEFAULT true,
    delegable boolean NOT NULL DEFAULT false,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (role_id, action),
    CHECK (allowed OR delegable)
);

CREATE TABLE user_roles (
    id varchar(36) PRIMARY KEY DEFAULT uuid_generate_v4()::text,
    user_id varchar(36) NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role_id varchar(36) NOT NULL REFERENCES roles(id) ON DELETE CASCADE,
    starts_at timestamptz,
    expires_at timestamptz,
    granted_by varchar(36),
    revoked_at timestamptz,
    revoked_by varchar(36),
    revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    CHECK (expires_at IS NULL OR starts_at IS NULL OR expires_at > starts_at)
);
CREATE UNIQUE INDEX idx_user_roles_active ON user_roles (user_id, role_id) WHERE revoked_at IS NULL;
CREATE INDEX idx_user_roles_role_active ON user_roles (role_id, user_id) WHERE revoked_at IS NULL;

CREATE TABLE role_management_scopes (
    id varchar(36) PRIMARY KEY DEFAULT uuid_generate_v4()::text,
    role_id varchar(36) NOT NULL REFERENCES roles(id) ON DELETE CASCADE,
    resource_type varchar(32) NOT NULL CHECK (resource_type IN ('user','role','knowledge_base','all')),
    resource_id varchar(64) NOT NULL DEFAULT '',
    created_by varchar(36),
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (role_id, resource_type, resource_id)
);

CREATE TABLE service_accounts (
    id varchar(36) PRIMARY KEY DEFAULT uuid_generate_v4()::text,
    name varchar(128) NOT NULL,
    description text NOT NULL DEFAULT '',
    status varchar(16) NOT NULL DEFAULT 'active' CHECK (status IN ('active','disabled')),
    revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0),
    created_by varchar(36) REFERENCES users(id) ON DELETE SET NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    deleted_at timestamptz
);
CREATE UNIQUE INDEX idx_service_accounts_name_active ON service_accounts (LOWER(name)) WHERE deleted_at IS NULL;

CREATE TABLE service_account_roles (
    id varchar(36) PRIMARY KEY DEFAULT uuid_generate_v4()::text,
    service_account_id varchar(36) NOT NULL REFERENCES service_accounts(id) ON DELETE CASCADE,
    role_id varchar(36) NOT NULL REFERENCES roles(id) ON DELETE CASCADE,
    granted_by varchar(36),
    revoked_at timestamptz,
    revoked_by varchar(36),
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE UNIQUE INDEX idx_sa_roles_active ON service_account_roles (service_account_id, role_id) WHERE revoked_at IS NULL;
CREATE INDEX idx_sa_roles_role_active ON service_account_roles (role_id, service_account_id) WHERE revoked_at IS NULL;

CREATE TABLE kb_role_grants (
    id varchar(36) PRIMARY KEY DEFAULT uuid_generate_v4()::text,
    kb_id varchar(36) NOT NULL REFERENCES knowledge_bases(id) ON DELETE CASCADE,
    role_id varchar(36) NOT NULL REFERENCES roles(id) ON DELETE CASCADE,
    mode varchar(16) NOT NULL CHECK (mode IN ('inherit','restricted')),
    permissions jsonb,
    starts_at timestamptz,
    expires_at timestamptz,
    granted_by varchar(36),
    revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CHECK (expires_at IS NULL OR starts_at IS NULL OR expires_at > starts_at),
    CHECK ((mode = 'inherit' AND permissions IS NULL) OR
           (mode = 'restricted' AND permissions IS NOT NULL AND jsonb_typeof(permissions) = 'array')),
    UNIQUE (kb_id, role_id)
);
CREATE INDEX idx_kb_role_grants_role ON kb_role_grants (role_id, kb_id);

CREATE TABLE kb_user_grants (
    id varchar(36) PRIMARY KEY DEFAULT uuid_generate_v4()::text,
    kb_id varchar(36) NOT NULL REFERENCES knowledge_bases(id) ON DELETE CASCADE,
    user_id varchar(36) NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    permissions jsonb NOT NULL CHECK (jsonb_typeof(permissions) = 'array'),
    reason text NOT NULL DEFAULT '',
    starts_at timestamptz,
    expires_at timestamptz,
    granted_by varchar(36),
    revision bigint NOT NULL DEFAULT 1 CHECK (revision > 0),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    CHECK (expires_at IS NULL OR starts_at IS NULL OR expires_at > starts_at),
    UNIQUE (kb_id, user_id)
);
CREATE INDEX idx_kb_user_grants_user ON kb_user_grants (user_id, kb_id);

CREATE TABLE kb_owners (
    kb_id varchar(36) NOT NULL REFERENCES knowledge_bases(id) ON DELETE CASCADE,
    user_id varchar(36) NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    granted_by varchar(36),
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (kb_id, user_id)
);

CREATE TABLE api_key_roles (
    id varchar(36) PRIMARY KEY DEFAULT uuid_generate_v4()::text,
    api_key_id bigint NOT NULL REFERENCES api_keys(id) ON DELETE CASCADE,
    user_role_id varchar(36) REFERENCES user_roles(id) ON DELETE RESTRICT,
    service_account_role_id varchar(36) REFERENCES service_account_roles(id) ON DELETE RESTRICT,
    created_at timestamptz NOT NULL DEFAULT now(),
    CHECK ((user_role_id IS NOT NULL) <> (service_account_role_id IS NOT NULL))
);
CREATE UNIQUE INDEX idx_api_key_roles_user ON api_key_roles (api_key_id, user_role_id) WHERE user_role_id IS NOT NULL;
CREATE UNIQUE INDEX idx_api_key_roles_sa ON api_key_roles (api_key_id, service_account_role_id) WHERE service_account_role_id IS NOT NULL;

CREATE TABLE mcp_endpoint_roles (
    endpoint_id varchar(36) NOT NULL REFERENCES mcp_endpoints(id) ON DELETE CASCADE,
    user_role_id varchar(36) NOT NULL REFERENCES user_roles(id) ON DELETE RESTRICT,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (endpoint_id, user_role_id)
);

ALTER TABLE api_keys ADD FOREIGN KEY (holder_user_id) REFERENCES users(id) ON DELETE SET NULL;
ALTER TABLE mcp_endpoints ADD FOREIGN KEY (holder_user_id) REFERENCES users(id) ON DELETE SET NULL;

CREATE FUNCTION kb_revoke_user() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE item record;
BEGIN
    IF TG_OP = 'DELETE' OR (OLD.is_active AND OLD.deleted_at IS NULL AND (NOT NEW.is_active OR NEW.deleted_at IS NOT NULL)) THEN
        FOR item IN SELECT o.kb_id FROM kb_owners o
            JOIN knowledge_bases k ON k.id = o.kb_id AND k.deleted_at IS NULL
            WHERE o.user_id = OLD.id ORDER BY o.kb_id FOR UPDATE OF k
        LOOP
            IF NOT EXISTS (SELECT 1 FROM kb_owners other
                           JOIN users u ON u.id = other.user_id AND u.is_active AND u.deleted_at IS NULL
                           WHERE other.kb_id = item.kb_id AND other.user_id <> OLD.id) THEN
                RAISE EXCEPTION 'transfer the last knowledge base ownership first' USING ERRCODE = 'KBP01';
            END IF;
        END LOOP;
        UPDATE kb_permissions SET revision = revision + 1, updated_at = CURRENT_TIMESTAMP
            WHERE kb_id IN (
                SELECT kb_id FROM kb_owners WHERE user_id = OLD.id
                UNION
                SELECT kb_id FROM kb_user_grants WHERE user_id = OLD.id
            );
        DELETE FROM api_key_roles WHERE user_role_id IN
            (SELECT id FROM user_roles WHERE user_id = OLD.id);
        DELETE FROM mcp_endpoint_roles WHERE user_role_id IN
            (SELECT id FROM user_roles WHERE user_id = OLD.id);
        UPDATE user_roles SET revoked_at = CURRENT_TIMESTAMP WHERE user_id = OLD.id AND revoked_at IS NULL;
        DELETE FROM kb_user_grants WHERE user_id = OLD.id;
        DELETE FROM kb_owners WHERE user_id = OLD.id;
        UPDATE api_keys SET revoked_at = COALESCE(revoked_at, CURRENT_TIMESTAMP),
            authorization_status = 'revoked', updated_at = CURRENT_TIMESTAMP
            WHERE (holder_user_id = OLD.id OR (holder_type = 'user' AND holder_id = OLD.id)) AND scope_type = 'application';
        UPDATE mcp_endpoints SET enabled = false, authorization_status = 'revoked',
            updated_at = CURRENT_TIMESTAMP WHERE holder_user_id = OLD.id;
    END IF;
    IF TG_OP = 'DELETE' THEN RETURN OLD; END IF;
    RETURN NEW;
END $$;

CREATE TRIGGER kb_revoke_user AFTER UPDATE OF is_active, deleted_at ON users
    FOR EACH ROW EXECUTE FUNCTION kb_revoke_user();
CREATE TRIGGER kb_delete_user BEFORE DELETE ON users
    FOR EACH ROW EXECUTE FUNCTION kb_revoke_user();

-- 仅撤销失去最后一个目标且没有独立 IAM 能力的应用密钥。
CREATE FUNCTION remove_deleted_kb_from_scopes() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    WITH changed AS (
        UPDATE api_keys SET knowledge_base_ids = knowledge_base_ids - OLD.id::text,
            revoked_at = CASE WHEN jsonb_array_length(knowledge_base_ids - OLD.id::text) = 0
                AND NOT capabilities ? 'manage_iam' THEN now() ELSE revoked_at END,
            authorization_status = CASE WHEN jsonb_array_length(knowledge_base_ids - OLD.id::text) = 0
                AND NOT capabilities ? 'manage_iam' THEN 'revoked' ELSE authorization_status END,
            updated_at = now()
        WHERE scope_type = 'application' AND revoked_at IS NULL AND knowledge_base_ids ? OLD.id::text
        RETURNING id, revoked_at
    ) DELETE FROM system_settings WHERE key IN (
        SELECT 'integrations.identity.' || id::text FROM changed WHERE revoked_at IS NOT NULL
    );
    UPDATE mcp_endpoints SET knowledge_base_ids = knowledge_base_ids - OLD.id::text,
        enabled = enabled AND jsonb_array_length(knowledge_base_ids - OLD.id::text) > 0,
        updated_at = now()
    WHERE deleted_at IS NULL AND knowledge_base_ids ? OLD.id::text;
    DELETE FROM kb_role_grants WHERE kb_id = OLD.id;
    DELETE FROM kb_user_grants WHERE kb_id = OLD.id;
    DELETE FROM kb_owners WHERE kb_id = OLD.id;
    DELETE FROM role_management_scopes WHERE resource_type = 'knowledge_base' AND resource_id = OLD.id;
    RETURN NULL;
END $$;
CREATE TRIGGER kb_scope_cleanup AFTER UPDATE OF deleted_at ON knowledge_bases
    FOR EACH ROW WHEN (OLD.deleted_at IS NULL AND NEW.deleted_at IS NOT NULL)
    EXECUTE FUNCTION remove_deleted_kb_from_scopes();
