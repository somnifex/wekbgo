package database

import (
	"database/sql"
	"fmt"
)

func prepareRetrieval(tx *sql.Tx, initialize bool) error {
	if initialize {
		if _, e := tx.Exec(`CREATE TABLE IF NOT EXISTS retrieval_datasets(id text NOT NULL,kb text NOT NULL REFERENCES knowledge_bases(id) ON DELETE CASCADE,version integer NOT NULL,name text NOT NULL,questions text NOT NULL,archived boolean NOT NULL DEFAULT false,PRIMARY KEY(kb,id,version));
 CREATE TABLE IF NOT EXISTS retrieval_runs(id text PRIMARY KEY,kb text NOT NULL REFERENCES knowledge_bases(id) ON DELETE CASCADE,dataset text NOT NULL,version integer NOT NULL,config text NOT NULL,corpus text NOT NULL,state text NOT NULL,epoch integer NOT NULL DEFAULT 0,lease bigint NOT NULL DEFAULT 0,created bigint NOT NULL,total integer NOT NULL,finished integer NOT NULL DEFAULT 0);
 CREATE INDEX IF NOT EXISTS retrieval_run_queue ON retrieval_runs(state,lease);
 CREATE TABLE IF NOT EXISTS retrieval_answers(run_id text NOT NULL REFERENCES retrieval_runs(id) ON DELETE CASCADE,position integer NOT NULL,answer text NOT NULL,PRIMARY KEY(run_id,position));
 CREATE TABLE IF NOT EXISTS graph_build_chunks(kb text NOT NULL REFERENCES knowledge_bases(id) ON DELETE CASCADE,doc text NOT NULL REFERENCES knowledges(id) ON DELETE CASCADE, generation text NOT NULL,chunk_id text NOT NULL,done boolean NOT NULL DEFAULT false,PRIMARY KEY(kb,doc,chunk_id));
 CREATE TABLE IF NOT EXISTS graph_entity_mappings(
 id text PRIMARY KEY, kb text NOT NULL REFERENCES knowledge_bases(id) ON DELETE CASCADE,
 left_doc text NOT NULL REFERENCES knowledges(id) ON DELETE CASCADE,left_name text NOT NULL,left_revision text NOT NULL,
 right_doc text NOT NULL REFERENCES knowledges(id) ON DELETE CASCADE,right_name text NOT NULL,right_revision text NOT NULL,
 UNIQUE(kb,left_doc,left_name,right_doc,right_name));
 CREATE INDEX IF NOT EXISTS graph_entity_reverse ON graph_entity_mappings(kb,right_doc,right_name);
 CREATE TABLE IF NOT EXISTS wiki_retrieval_vectors(
 fingerprint text PRIMARY KEY,kb text NOT NULL REFERENCES knowledge_bases(id) ON DELETE CASCADE,
 page_id text NOT NULL REFERENCES wiki_pages(id) ON DELETE CASCADE, vectors text NOT NULL);
 CREATE INDEX IF NOT EXISTS wiki_retrieval_page ON wiki_retrieval_vectors(kb,page_id);`); e != nil {
			return fmt.Errorf("retrieval migration: %w", e)
		}
	}
	for _, query := range []string{"SELECT kb,doc,generation,chunk_id,done FROM graph_build_chunks WHERE false", "SELECT id,kb,version,name,questions,archived FROM retrieval_datasets WHERE false", "SELECT id,kb,dataset,version,config,corpus,state,epoch,lease,created,total,finished FROM retrieval_runs WHERE false", "SELECT run_id,position,answer FROM retrieval_answers WHERE false", "SELECT id,kb,left_doc,left_name,left_revision,right_doc,right_name,right_revision FROM graph_entity_mappings WHERE false", "SELECT fingerprint,kb,page_id,vectors FROM wiki_retrieval_vectors WHERE false"} {
		if _, err := tx.Exec(query); err != nil {
			return fmt.Errorf("retrieval schema: %w", err)
		}
	}
	return nil
}
