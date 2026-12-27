-- 增量安装及空库初始化共用。旧文档在首次检测或扫描时生成正文特征。
ALTER TABLE wekbgo_schema ADD COLUMN IF NOT EXISTS document_updates smallint NOT NULL DEFAULT 0;
ALTER TABLE knowledge_bases ADD COLUMN IF NOT EXISTS update_threshold smallint CHECK (update_threshold BETWEEN 1 AND 100);
ALTER TABLE knowledges ADD COLUMN IF NOT EXISTS source_file_hash varchar(64);
ALTER TABLE knowledges ADD COLUMN IF NOT EXISTS version_stage boolean NOT NULL DEFAULT false;

CREATE TABLE IF NOT EXISTS knowledge_detection_batches (
    id uuid PRIMARY KEY DEFAULT uuid_generate_v4(),
    knowledge_base_id varchar(36) NOT NULL REFERENCES knowledge_bases(id) ON DELETE CASCADE,
    initiator_id varchar(64) NOT NULL, client_id varchar(64) NOT NULL,
    threshold smallint NOT NULL CHECK (threshold BETWEEN 1 AND 100),
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (knowledge_base_id, initiator_id, client_id)
);
CREATE TABLE IF NOT EXISTS knowledge_detection_tasks (
    id uuid PRIMARY KEY DEFAULT uuid_generate_v4(), batch_id uuid NOT NULL REFERENCES knowledge_detection_batches ON DELETE CASCADE,
    knowledge_base_id varchar(36) NOT NULL, knowledge_id varchar(36) NOT NULL, item_key varchar(64) NOT NULL,
    mode text NOT NULL, threshold smallint NOT NULL CHECK (threshold BETWEEN 1 AND 100),
    file_name text NOT NULL, file_type text NOT NULL, folder_path text NOT NULL DEFAULT '',
    file_hash text NOT NULL DEFAULT '', status text NOT NULL DEFAULT 'waiting',
    target_id varchar(36) NOT NULL DEFAULT '', target_revision text NOT NULL DEFAULT '', note text NOT NULL DEFAULT '',
    uploaded_at timestamptz NOT NULL DEFAULT now(),
    error_message text NOT NULL DEFAULT '', next_run_at timestamptz NOT NULL DEFAULT now(),
    attempt integer NOT NULL DEFAULT 0, created_at timestamptz NOT NULL DEFAULT now(), updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (batch_id, item_key)
);
CREATE INDEX IF NOT EXISTS idx_detection_due ON knowledge_detection_tasks (next_run_at,id) WHERE status IN ('waiting','running');
CREATE INDEX IF NOT EXISTS idx_detection_kb ON knowledge_detection_tasks (knowledge_base_id,created_at DESC,id DESC);
CREATE INDEX IF NOT EXISTS idx_detection_document ON knowledge_detection_tasks (knowledge_id);
CREATE TABLE IF NOT EXISTS knowledge_document_features (
    knowledge_id varchar(36) PRIMARY KEY REFERENCES knowledges(id) ON DELETE CASCADE,
    knowledge_base_id varchar(36) NOT NULL, revision text NOT NULL, content_hash text NOT NULL,
    signature integer[] NOT NULL, updated_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_document_exact ON knowledge_document_features (knowledge_base_id,content_hash) WHERE content_hash<>'';
CREATE INDEX IF NOT EXISTS idx_document_signature ON knowledge_document_features USING gin (signature);
CREATE TABLE IF NOT EXISTS knowledge_update_items (
    id uuid PRIMARY KEY DEFAULT uuid_generate_v4(), task_id uuid NOT NULL UNIQUE REFERENCES knowledge_detection_tasks ON DELETE CASCADE,
    knowledge_base_id varchar(36) NOT NULL, knowledge_id varchar(36) NOT NULL,
    source_revision text NOT NULL, match_type text NOT NULL, status text NOT NULL DEFAULT 'pending', revision integer NOT NULL DEFAULT 1,
    processed_by varchar(64) NOT NULL DEFAULT '', processed_at timestamptz, created_at timestamptz NOT NULL DEFAULT now(),
    target_id varchar(36) NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_update_pending ON knowledge_update_items (knowledge_base_id,created_at DESC,id DESC) WHERE status='pending';
CREATE INDEX IF NOT EXISTS idx_update_history ON knowledge_update_items (knowledge_base_id,processed_at DESC,id DESC) WHERE status<>'pending';
CREATE UNIQUE INDEX IF NOT EXISTS idx_update_open ON knowledge_update_items (knowledge_id) WHERE status='pending' AND match_type<>'file';
CREATE TABLE IF NOT EXISTS knowledge_update_candidates (
    item_id uuid NOT NULL REFERENCES knowledge_update_items ON DELETE CASCADE, knowledge_id varchar(36) NOT NULL,
    revision text NOT NULL, similarity double precision NOT NULL, source_coverage double precision, target_coverage double precision,
    pair_key text NOT NULL, dismissed boolean NOT NULL DEFAULT false, PRIMARY KEY(item_id,knowledge_id)
);
ALTER TABLE knowledge_update_candidates ADD COLUMN IF NOT EXISTS block_pairs jsonb;
CREATE INDEX IF NOT EXISTS idx_update_scores ON knowledge_update_candidates (item_id,similarity DESC,knowledge_id);
CREATE INDEX IF NOT EXISTS idx_update_pair ON knowledge_update_candidates (pair_key);
CREATE TABLE IF NOT EXISTS knowledge_versions (
    knowledge_id varchar(36) NOT NULL REFERENCES knowledges(id) ON DELETE CASCADE, version_number integer NOT NULL,
    knowledge_base_id varchar(36) NOT NULL, file_name text NOT NULL, file_size bigint NOT NULL, file_path text NOT NULL,
    snapshot bytea, source_id varchar(36) NOT NULL DEFAULT '', note text NOT NULL DEFAULT '',
    created_by varchar(64) NOT NULL DEFAULT '', created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY(knowledge_id,version_number)
);
CREATE INDEX IF NOT EXISTS idx_version_source ON knowledge_versions (source_id) WHERE source_id<>'';

ALTER TABLE knowledge_versions ADD COLUMN IF NOT EXISTS image_paths text[] NOT NULL DEFAULT '{}';
ALTER TABLE knowledge_update_items ADD COLUMN IF NOT EXISTS target_name text NOT NULL DEFAULT '';
ALTER TABLE knowledge_update_items ADD COLUMN IF NOT EXISTS target_score double precision;
ALTER TABLE knowledge_document_features ADD COLUMN IF NOT EXISTS hash_retry_at timestamptz NOT NULL DEFAULT now();
CREATE INDEX IF NOT EXISTS idx_feature_hash_retry ON knowledge_document_features(hash_retry_at,knowledge_id);

-- 先登记新索引，版本提交时原子切换为清理旧索引。进程退出后由维护任务继续。
CREATE TABLE IF NOT EXISTS knowledge_version_maintenance (
    id uuid PRIMARY KEY, knowledge_base_id varchar(36) NOT NULL, knowledge_id varchar(36) NOT NULL,
    vector_store_id varchar(36), dimension integer NOT NULL, kb_type text NOT NULL,
    chunk_ids text[] NOT NULL, version_number integer NOT NULL DEFAULT 0,
    source_id varchar(36) NOT NULL DEFAULT '', enrich boolean NOT NULL DEFAULT false,
    next_run_at timestamptz NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_version_maintenance_due ON knowledge_version_maintenance(next_run_at);
CREATE INDEX IF NOT EXISTS idx_detection_target ON knowledge_detection_tasks(target_id) WHERE target_id<>'';

-- 已有文档只登记一次。解析完成或人工修订后，下一次检测按库、按页补齐失效特征。
CREATE INDEX IF NOT EXISTS idx_feature_dirty ON knowledge_document_features(knowledge_base_id,knowledge_id) WHERE revision='';
CREATE INDEX IF NOT EXISTS idx_update_candidate_document ON knowledge_update_candidates(knowledge_id,item_id);
CREATE INDEX IF NOT EXISTS idx_detection_batch_items ON knowledge_detection_tasks(knowledge_base_id,batch_id,created_at DESC);
CREATE INDEX IF NOT EXISTS idx_update_document ON knowledge_update_items(knowledge_id) WHERE status='pending';
INSERT INTO knowledge_document_features(knowledge_id,knowledge_base_id,revision,content_hash,signature)
SELECT id,knowledge_base_id,'','','{}' FROM knowledges
WHERE deleted_at IS NULL AND type='file' AND NOT version_stage AND parse_status='completed'
AND coalesce(metadata->>'datasource_id','')='' ON CONFLICT DO NOTHING;

CREATE OR REPLACE FUNCTION document_feature_changed() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF TG_TABLE_NAME='chunks' THEN
        UPDATE knowledge_document_features SET revision='',content_hash='',signature='{}'
        WHERE knowledge_id=NEW.knowledge_id AND revision<>'';
        RETURN NEW;
    END IF;
    IF NEW.deleted_at IS NOT NULL THEN
        DELETE FROM knowledge_versions WHERE knowledge_id=NEW.id;
    END IF;
    IF NEW.deleted_at IS NOT NULL OR NEW.type<>'file' OR NEW.version_stage OR NEW.parse_status<>'completed'
       OR coalesce(NEW.metadata->>'datasource_id','')<>'' THEN
        DELETE FROM knowledge_document_features WHERE knowledge_id=NEW.id;
    ELSE
        INSERT INTO knowledge_document_features(knowledge_id,knowledge_base_id,revision,content_hash,signature)
        VALUES(NEW.id,NEW.knowledge_base_id,'','','{}') ON CONFLICT(knowledge_id) DO UPDATE
        SET revision='',content_hash='',signature='{}',knowledge_base_id=excluded.knowledge_base_id;
    END IF;
    IF TG_OP='UPDATE' AND (NEW.deleted_at IS NOT NULL OR OLD.knowledge_base_id<>NEW.knowledge_base_id) THEN
        IF NEW.knowledge_base_id<>OLD.knowledge_base_id THEN
            UPDATE knowledge_versions SET knowledge_base_id=NEW.knowledge_base_id WHERE knowledge_id=NEW.id;
            UPDATE chunk_revisions SET knowledge_base_id=NEW.knowledge_base_id WHERE knowledge_id=NEW.id;
        END IF;
        UPDATE knowledge_update_items SET status='superseded',revision=revision+1,processed_at=now()
        WHERE status='pending' AND knowledge_base_id=OLD.knowledge_base_id AND
          (knowledge_id=NEW.id OR id IN (SELECT item_id FROM knowledge_update_candidates WHERE knowledge_id=NEW.id));
    END IF;
    RETURN NEW;
END $$;
CREATE OR REPLACE TRIGGER document_features_insert AFTER INSERT ON knowledges
    FOR EACH ROW WHEN (NEW.type='file' AND NEW.parse_status='completed') EXECUTE FUNCTION document_feature_changed();
CREATE OR REPLACE TRIGGER document_features_change AFTER UPDATE OF knowledge_base_id,deleted_at,parse_status,file_path ON knowledges
    FOR EACH ROW WHEN (NEW.type='file' AND (OLD.parse_status IS DISTINCT FROM NEW.parse_status OR OLD.deleted_at IS DISTINCT FROM NEW.deleted_at
    OR OLD.knowledge_base_id IS DISTINCT FROM NEW.knowledge_base_id OR OLD.file_path IS DISTINCT FROM NEW.file_path)) EXECUTE FUNCTION document_feature_changed();
CREATE OR REPLACE TRIGGER document_features_edit AFTER UPDATE OF content_revision,content,deleted_at ON chunks
    FOR EACH ROW WHEN (NEW.chunk_type IN ('text','image_ocr') AND (OLD.content_revision IS DISTINCT FROM NEW.content_revision
    OR OLD.content IS DISTINCT FROM NEW.content OR OLD.deleted_at IS DISTINCT FROM NEW.deleted_at)) EXECUTE FUNCTION document_feature_changed();
CREATE INDEX IF NOT EXISTS idx_version_owner ON knowledge_versions(knowledge_base_id,knowledge_id);
CREATE INDEX IF NOT EXISTS idx_detection_upload ON knowledge_detection_tasks(knowledge_base_id,uploaded_at DESC);
CREATE INDEX IF NOT EXISTS idx_detection_abandoned ON knowledge_detection_tasks(updated_at) WHERE target_id<>'' AND status IN ('cancelled','failed');
CREATE INDEX IF NOT EXISTS idx_update_submitting ON knowledge_update_items(processed_at) WHERE status='submitting';
