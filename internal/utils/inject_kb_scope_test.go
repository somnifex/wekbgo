package utils

import (
	"database/sql"
	"reflect"

	"testing"

	_ "github.com/mattn/go-sqlite3"
)

func authorizedKBFixture(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite3", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	_, err = db.Exec(`
CREATE TABLE knowledge_bases (id TEXT, name TEXT);
CREATE TABLE knowledges (id TEXT, knowledge_base_id TEXT, title TEXT);
CREATE TABLE chunks (id TEXT, knowledge_base_id TEXT, knowledge_id TEXT);
CREATE TABLE knowledge_tag_relations (knowledge_id TEXT, tag_id TEXT);
INSERT INTO knowledge_bases VALUES
 ('own-kb', 'own'), ('granted-kb', 'permitted'),
 ('private-kb', 'private');
INSERT INTO knowledges VALUES
 ('own-doc', 'own-kb', 'own'), ('permitted-doc', 'granted-kb', 'permitted'),
 ('private-doc', 'private-kb', 'private'),
 ('other-doc', 'granted-kb', 'outside-document'),
 ('untagged-doc', 'granted-kb', 'outside-tag');
INSERT INTO chunks VALUES
 ('own', 'own-kb', 'own-doc'), ('permitted', 'granted-kb', 'permitted-doc'),
 ('private', 'private-kb', 'private-doc'),
 ('outside-document', 'granted-kb', 'other-doc'),
 ('outside-tag', 'granted-kb', 'untagged-doc');
INSERT INTO knowledge_tag_relations VALUES
 ('own-doc', 'own-tag'), ('permitted-doc', 'permitted-tag'), ('other-doc', 'permitted-tag');
`)
	if err != nil {
		t.Fatal(err)
	}
	return db
}

func assertScopedKBQuery(t *testing.T, db *sql.DB, query string, want []string, opts ...SQLValidationOption) {
	t.Helper()
	secured, validation, err := ValidateAndSecureSQL(query, opts...)
	if err != nil || !validation.Valid {
		t.Fatalf("secure query %q: validation=%+v, err=%v", query, validation, err)
	}
	rows, err := db.Query(secured)
	if err != nil {
		t.Fatalf("execute secured SQL %s: %v", secured, err)
	}
	defer func() { _ = rows.Close() }()
	var got []string
	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			t.Fatal(err)
		}
		got = append(got, value)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("results = %v, want %v; secured SQL: %s", got, want, secured)
	}
}

func TestStructuredScopeKBPairing(t *testing.T) {
	db := authorizedKBFixture(t)
	scopes := []SearchScope{
		{KnowledgeBaseID: "own-kb", KnowledgeIDs: []string{"own-doc"}, TagIDs: []string{"own-tag"}},
		{
			KnowledgeBaseID: "granted-kb",
			KnowledgeIDs:    []string{"permitted-doc", "untagged-doc"}, TagIDs: []string{"permitted-tag"},
		},
	}
	for _, query := range []string{
		"SELECT name FROM knowledge_bases ORDER BY name",
		"SELECT k.title FROM knowledges k ORDER BY k.title",
		"SELECT c.id FROM chunks c ORDER BY c.id",
		`SELECT "Permitted Rows".id FROM chunks "Permitted Rows" ORDER BY "Permitted Rows".id`,
		"SELECT c.id FROM chunks c JOIN knowledges k ON k.id = c.knowledge_id ORDER BY c.id",
		"SELECT c.id FROM chunks c JOIN chunks d ON c.knowledge_id = d.knowledge_id ORDER BY c.id",
		"SELECT c.id FROM chunks c JOIN knowledge_bases kb ON kb.id = c.knowledge_base_id ORDER BY c.id",
		"SELECT c.id FROM chunks c WHERE c.id IN (SELECT c.id FROM chunks c) ORDER BY c.id",
	} {
		t.Run(query, func(t *testing.T) {
			assertScopedKBQuery(t, db, query, []string{"own", "permitted"},
				WithSearchScopes(scopes))
		})
	}
}

func TestStructuredScopeKBTagOnly(t *testing.T) {
	db := authorizedKBFixture(t)
	assertScopedKBQuery(t, db, "SELECT c.id FROM chunks c ORDER BY c.id", []string{"outside-document", "permitted"},
		WithSearchScopes([]SearchScope{
			{KnowledgeBaseID: "granted-kb", TagIDs: []string{"permitted-tag"}},
		}))
}

func TestSearchScopeEmpty(t *testing.T) {
	for _, opt := range []SQLValidationOption{WithSearchScopes(nil), WithSearchScopes([]SearchScope{{}}), WithSearchScopeFilter(nil, nil)} {
		assertScopedKBQuery(t, authorizedKBFixture(t), "SELECT id FROM chunks", nil, opt)
	}
}
