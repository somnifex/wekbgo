CREATE TABLE IF NOT EXISTS association_states (
 kb text PRIMARY KEY REFERENCES knowledge_bases(id) ON DELETE CASCADE,
 sequence_no bigint NOT NULL DEFAULT 0, wiki_revision bigint NOT NULL DEFAULT 0, graph_revision bigint NOT NULL DEFAULT 0,
 last_completed bigint NOT NULL DEFAULT 0, seeded boolean NOT NULL DEFAULT false
);
CREATE TABLE IF NOT EXISTS association_changes (
 kb text NOT NULL REFERENCES knowledge_bases(id) ON DELETE CASCADE, kind text NOT NULL, object_id text NOT NULL,
 seq bigint NOT NULL, reason text NOT NULL, PRIMARY KEY(kb,kind,object_id)
);
CREATE TABLE IF NOT EXISTS association_dependencies (
 kb text NOT NULL REFERENCES knowledge_bases(id) ON DELETE CASCADE, doc text NOT NULL, page_id text NOT NULL,
 stale boolean NOT NULL DEFAULT false, PRIMARY KEY(kb,doc,page_id)
);
CREATE INDEX IF NOT EXISTS association_source_page ON association_dependencies(kb,page_id,stale);
CREATE TABLE IF NOT EXISTS association_runs (
 id text PRIMARY KEY, kb text NOT NULL REFERENCES knowledge_bases(id) ON DELETE CASCADE, creator text NOT NULL,
 mode text NOT NULL, targets text NOT NULL, parent_id text NOT NULL DEFAULT '', request_key text NOT NULL, request_hash text NOT NULL,
 snapshot bigint NOT NULL, config text NOT NULL, state text NOT NULL, epoch bigint NOT NULL DEFAULT 0, lease bigint NOT NULL DEFAULT 0,
 created bigint NOT NULL, completed bigint NOT NULL DEFAULT 0, total integer NOT NULL DEFAULT 0, finished integer NOT NULL DEFAULT 0,
 failed integer NOT NULL DEFAULT 0, pages integer NOT NULL DEFAULT 0, candidates integer NOT NULL DEFAULT 0,
 UNIQUE(kb,creator,request_key)
);
CREATE UNIQUE INDEX IF NOT EXISTS association_single_run ON association_runs(kb) WHERE state IN ('pending','running','canceling');
CREATE INDEX IF NOT EXISTS association_queue ON association_runs(state,lease);
CREATE INDEX IF NOT EXISTS association_history ON association_runs(kb,created,id);
CREATE TABLE IF NOT EXISTS association_run_items (
 id text PRIMARY KEY, run_id text NOT NULL REFERENCES association_runs(id) ON DELETE CASCADE,
 kind text NOT NULL, object_type text NOT NULL, object_id text NOT NULL, revision text NOT NULL DEFAULT '', generation text NOT NULL DEFAULT '',
 seq bigint NOT NULL DEFAULT 0, state text NOT NULL DEFAULT 'pending', reason text NOT NULL DEFAULT '', cursor_value text NOT NULL DEFAULT '',
 UNIQUE(run_id,kind,object_type,object_id)
);
CREATE INDEX IF NOT EXISTS association_items_pending ON association_run_items(run_id,kind,state,id);
CREATE TABLE IF NOT EXISTS association_wiki_usage (
 item_id text PRIMARY KEY REFERENCES association_run_items(id) ON DELETE CASCADE,
 model_calls integer NOT NULL, reported_calls integer NOT NULL, tokens bigint NOT NULL
);
CREATE TABLE IF NOT EXISTS association_entities (
 kb text NOT NULL REFERENCES knowledge_bases(id) ON DELETE CASCADE, doc text NOT NULL, name text NOT NULL, normalized text NOT NULL,
 entity_type text NOT NULL DEFAULT '', revision text NOT NULL, generation text NOT NULL, evidence text NOT NULL,
 PRIMARY KEY(kb,doc,name,normalized)
);
CREATE INDEX IF NOT EXISTS association_entities_match ON association_entities(kb,normalized,doc,name);
CREATE TABLE IF NOT EXISTS graph_entity_candidates (
 id text PRIMARY KEY, kb text NOT NULL REFERENCES knowledge_bases(id) ON DELETE CASCADE,
 left_doc text NOT NULL, left_name text NOT NULL, right_doc text NOT NULL, right_name text NOT NULL,
 fingerprint text NOT NULL, state text NOT NULL, evidence text NOT NULL, run_id text NOT NULL, reviewer text NOT NULL DEFAULT '',
 UNIQUE(kb,left_doc,left_name,right_doc,right_name)
);
CREATE INDEX IF NOT EXISTS association_review ON graph_entity_candidates(kb,state,id);
CREATE TABLE IF NOT EXISTS association_wiki_drafts (
 run_id text NOT NULL REFERENCES association_runs(id) ON DELETE CASCADE, slug text NOT NULL, doc text NOT NULL, base_version bigint NOT NULL,
 contribution_version bigint NOT NULL, data text NOT NULL, fingerprint text NOT NULL, PRIMARY KEY(run_id,slug,doc)
);
CREATE TABLE IF NOT EXISTS association_legacy_ops (
 op_id bigint PRIMARY KEY, kb text NOT NULL, doc text NOT NULL, attempt integer NOT NULL, disposition text NOT NULL, payload text NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS association_released_owner ON association_legacy_ops(kb,doc,attempt) WHERE disposition='released';
CREATE INDEX IF NOT EXISTS wiki_recall_scan ON wiki_pages(knowledge_base_id,status,id);
