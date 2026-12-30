package database

import (
	"database/sql"
	_ "embed"
	"fmt"
	"strings"
)

//go:embed associations.sql
var associationDDL string

func prepareAssociations(tx *sql.Tx, dialect string, initialize bool) error {
	if initialize {
		if _, err := tx.Exec(associationDDL); err != nil {
			return fmt.Errorf("association tables: %w", err)
		}
		for _, col := range []string{"left_generation", "right_generation", "basis"} {
			prefix := "IF NOT EXISTS "
			if dialect == "sqlite" {
				var n int
				if err := tx.QueryRow("SELECT count(*) FROM pragma_table_info('graph_entity_mappings') WHERE name=?", col).Scan(&n); err != nil {
					return err
				}
				if n > 0 {
					continue
				}
				prefix = ""
			}
			if _, err := tx.Exec("ALTER TABLE graph_entity_mappings ADD COLUMN " + prefix + col + " text NOT NULL DEFAULT ''"); err != nil {
				return err
			}
		}
		if err := installAssociationTriggers(tx, dialect); err != nil {
			return err
		}
		if _, err := tx.Exec(associationSeed(dialect)); err != nil {
			return fmt.Errorf("seed associations: %w", err)
		}
	}
	for _, q := range []string{"SELECT sequence_no,seeded FROM association_states", "SELECT kind,seq FROM association_changes", "SELECT stale FROM association_dependencies", "SELECT epoch,lease,snapshot FROM association_runs", "SELECT object_id,cursor_value FROM association_run_items", "SELECT model_calls,reported_calls,tokens FROM association_wiki_usage", "SELECT normalized FROM association_entities", "SELECT state,fingerprint FROM graph_entity_candidates", "SELECT data FROM association_wiki_drafts", "SELECT disposition FROM association_legacy_ops", "SELECT left_generation,right_generation,basis FROM graph_entity_mappings"} {
		if _, err := tx.Exec(q + " WHERE false"); err != nil {
			return fmt.Errorf("association schema: %w", err)
		}
	}
	return nil
}

// Source membership is kept independently of editable source_refs. An invalidation
// survives later removals and is cleared only when the page is republished.
func associationSources(dialect, alias string) (string, string) {
	refs := alias + ".source_refs"
	if dialect == "sqlite" {
		return "trim(substr(j.value,1,instr(j.value||'|','|')-1))", "json_each(CASE WHEN json_type(" + refs + ")='array' THEN " + refs + " ELSE '[]' END) j"
	}
	return "btrim(split_part(j.value,'|',1))", "jsonb_array_elements_text(CASE WHEN jsonb_typeof(" + refs + ")='array' THEN " + refs + " ELSE '[]'::jsonb END) j(value)"
}
func associationSeed(dialect string) string {
	doc, refs := associationSources(dialect, "p")
	return `INSERT INTO association_states(kb,sequence_no) SELECT id,1 FROM knowledge_bases WHERE deleted_at IS NULL ON CONFLICT DO NOTHING;
 INSERT INTO association_dependencies(kb,doc,page_id)
 SELECT p.knowledge_base_id,` + doc + `,p.id FROM wiki_pages p JOIN association_states s ON p.knowledge_base_id=s.kb, ` + refs + ` WHERE NOT s.seeded AND p.deleted_at IS NULL ON CONFLICT DO NOTHING;
 UPDATE association_dependencies SET stale=true WHERE kb IN (SELECT kb FROM association_states WHERE NOT seeded) AND NOT EXISTS (SELECT 1 FROM knowledges k WHERE k.knowledge_base_id=association_dependencies.kb AND k.id=association_dependencies.doc AND k.deleted_at IS NULL AND NOT k.version_stage AND k.enable_status='enabled' AND k.parse_status='completed');
 INSERT INTO association_changes(kb,kind,object_id,seq,reason) SELECT d.kb,'wiki',d.doc,s.sequence_no,'removed' FROM association_dependencies d JOIN association_states s ON s.kb=d.kb WHERE NOT s.seeded AND d.stale ON CONFLICT DO NOTHING;
 INSERT INTO association_changes(kb,kind,object_id,seq,reason)
 SELECT s.kb,t.kind,k.id,s.sequence_no,'initial' FROM association_states s JOIN knowledges k ON k.knowledge_base_id=s.kb CROSS JOIN (SELECT 'wiki' AS kind UNION ALL SELECT 'graph') t
 WHERE NOT s.seeded AND k.deleted_at IS NULL AND NOT k.version_stage ON CONFLICT DO NOTHING;
 INSERT INTO association_changes(kb,kind,object_id,seq,reason)
 SELECT s.kb,'vector',p.id,s.sequence_no,'initial' FROM association_states s JOIN wiki_pages p ON p.knowledge_base_id=s.kb
 WHERE NOT s.seeded AND p.deleted_at IS NULL AND p.status='published' AND p.page_type<>'index' ON CONFLICT DO NOTHING;
 UPDATE association_states SET seeded=true WHERE NOT seeded;`
}

// Install equivalent transactional outbox triggers for all mutation paths,
// including bulk sync, direct chunk edits, version swaps and cross-KB moves.
func installAssociationTriggers(tx *sql.Tx, dialect string) error {
	create := func(name, table, event, condition, body string) error {
		name = "association_" + name
		when := ""
		if condition != "" {
			when = " WHEN (" + condition + ")"
		}
		var sqlText string
		if dialect == "sqlite" {
			sqlText = "DROP TRIGGER IF EXISTS " + name + "; CREATE TRIGGER " + name + " AFTER " + event + " ON " + table + when + " BEGIN " + body + " END;"
		} else {
			sqlText = "CREATE OR REPLACE FUNCTION " + name + "() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN " + body + " RETURN NULL; END; $$; DROP TRIGGER IF EXISTS " + name + " ON " + table + "; CREATE TRIGGER " + name + " AFTER " + event + " ON " + table + " FOR EACH ROW" + when + " EXECUTE FUNCTION " + name + "();"
		}
		if _, err := tx.Exec(sqlText); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		return nil
	}
	changed := func(cols string) string {
		var tests []string
		for _, col := range strings.Fields(cols) {
			tests = append(tests, "OLD."+col+" IS DISTINCT FROM NEW."+col)
		}
		return strings.Join(tests, " OR ")
	}
	next := func(kb string) string {
		return `INSERT INTO association_states(kb,sequence_no,seeded) SELECT id,1,true FROM knowledge_bases WHERE id=` + kb + ` AND deleted_at IS NULL ON CONFLICT(kb) DO UPDATE SET sequence_no=association_states.sequence_no+1; `
	}
	mark := func(kb, id, kind, reason string) string {
		return `INSERT INTO association_changes(kb,kind,object_id,seq,reason) SELECT kb,'` + kind + `',` + id + `,sequence_no,'` + reason + `' FROM association_states WHERE kb=` + kb + ` ON CONFLICT(kb,kind,object_id) DO UPDATE SET seq=excluded.seq,reason=excluded.reason; `
	}
	for _, src := range []struct{ name, table, kb, id, cols string }{
		{"doc", "knowledges", "knowledge_base_id", "id", "enable_status deleted_at version_stage file_hash file_path"},
		{"chunk", "chunks", "knowledge_base_id", "knowledge_id", "is_enabled deleted_at content_revision content index_status"},
		{"graph", "graph_build_chunks", "kb", "doc", "generation done"},
	} {
		for _, event := range []string{"INSERT", "UPDATE", "DELETE", "MOVE"} {
			row, op, condition := "NEW.", event, ""
			if event == "DELETE" || event == "MOVE" {
				row = "OLD."
			}
			if event == "UPDATE" {
				condition = changed(src.kb + " " + src.id + " " + src.cols)
				if src.name == "doc" {
					condition += " OR (OLD.parse_status IS DISTINCT FROM NEW.parse_status AND NEW.parse_status IN ('deleting','cancelled','failed','pending','processing'))"
				}
			}
			if event == "MOVE" {
				op = "UPDATE"
				condition = changed(src.kb + " " + src.id)
			}
			kb, id := row+src.kb, row+src.id
			if src.name == "doc" && event != "DELETE" && event != "MOVE" {
				if condition != "" {
					condition = "(" + condition + ") AND "
				}
				condition += "NOT NEW.version_stage"
			}
			if src.name == "chunk" {
				if condition != "" {
					condition = "(" + condition + ") AND "
				}
				condition += row + "chunk_type IN ('text','parent_text','table','image','markdown','image_caption','image_ocr','audio')"
			}
			body := next(kb) + mark(kb, id, "graph", src.name)
			if src.name != "graph" {
				body += mark(kb, id, "wiki", src.name) + "UPDATE association_dependencies SET stale=true WHERE kb=" + kb + " AND doc=" + id + " AND NOT stale; "
			}
			body += "DELETE FROM association_entities WHERE kb=" + kb + " AND doc=" + id + "; UPDATE graph_entity_candidates SET state='stale' WHERE kb=" + kb + " AND state='pending' AND (left_doc=" + id + " OR right_doc=" + id + "); "
			if err := create(src.name+"_"+strings.ToLower(event), src.table, op, condition, body); err != nil {
				return err
			}
		}
	}
	kb := "NEW.knowledge_base_id"
	if err := create("metadata", "knowledges", "UPDATE", "NOT NEW.version_stage AND ("+changed("title folder_path")+")", next(kb)+mark(kb, "NEW.id", "wiki", "metadata")); err != nil {
		return err
	}
	for _, kind := range []string{"wiki", "graph", "vector"} {
		cols := "wiki_config summary_model_id"
		if kind == "graph" {
			cols = "extract_config"
		}
		if kind == "vector" {
			cols = "embedding_model_id"
		}
		body := next("NEW.id") + mark("NEW.id", "''", kind, "config")
		if kind != "vector" {
			body += "UPDATE association_states SET " + kind + "_revision=" + kind + "_revision+1 WHERE kb=NEW.id;"
		}
		condition := changed(cols)
		if kind != "vector" {
			flag := kind + "_enabled"
			value := func(side string) string {
				if dialect == "sqlite" {
					return "json_extract(" + side + ".indexing_strategy,'$." + flag + "')"
				}
				return "(" + side + ".indexing_strategy->>'" + flag + "')"
			}
			condition += " OR " + value("OLD") + " IS DISTINCT FROM " + value("NEW")
		}
		if err := create("config_"+kind, "knowledge_bases", "UPDATE", condition, body); err != nil {
			return err
		}
	}
	doc, refs := associationSources(dialect, "NEW")
	for _, event := range []string{"INSERT", "UPDATE"} {
		condition := ""
		if event == "UPDATE" {
			condition = changed("version contribution_version deleted_at source_refs chunk_refs status content title summary aliases")
		}
		body := next(kb) + mark(kb, "NEW.id", "vector", "page") + `DELETE FROM wiki_retrieval_vectors WHERE page_id=NEW.id;
 DELETE FROM association_dependencies WHERE page_id=NEW.id AND NOT stale;
 INSERT INTO association_dependencies(kb,doc,page_id) SELECT NEW.knowledge_base_id,` + doc + `,NEW.id FROM ` + refs + ` WHERE NEW.deleted_at IS NULL ON CONFLICT DO NOTHING;
 DELETE FROM association_changes WHERE kb=NEW.knowledge_base_id AND kind='vector' AND object_id=NEW.id AND (NEW.deleted_at IS NOT NULL OR NEW.status<>'published' OR NEW.page_type='index');`
		if err := create("page_"+strings.ToLower(event), "wiki_pages", event, condition, body); err != nil {
			return err
		}
	}
	return create("page_delete", "wiki_pages", "DELETE", "", `DELETE FROM association_dependencies WHERE page_id=OLD.id; DELETE FROM association_changes WHERE kb=OLD.knowledge_base_id AND kind='vector' AND object_id=OLD.id;`)
}
