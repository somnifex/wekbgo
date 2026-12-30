package service

import (
	"fmt"
	"github.com/somnifex/wekbgo/internal/database"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
	"path/filepath"
	"testing"
)

func associationDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, closeDB, err := database.OpenSQLite(filepath.Join(t.TempDir(), "association.db"), false, true, &gorm.Config{})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, closeDB()) })
	require.NoError(t, db.Exec("INSERT INTO knowledge_bases(id,name,embedding_model_id,summary_model_id,indexing_strategy) VALUES('kb','验收','','','{}')").Error)
	return db
}
func TestAssociationRecallAllPages(t *testing.T) {
	db := associationDB(t)
	for i := 1; i <= 201; i++ {
		id := fmt.Sprintf("%03d", i)
		require.NoError(t, db.Exec("INSERT INTO wiki_pages(id,knowledge_base_id,slug,title,last_edit_source) VALUES(?,'kb',?,?,'user')", id, id, "测站"+id).Error)
	}
	require.NoError(t, db.Exec("UPDATE wiki_pages SET out_links='[\"001\"]' WHERE id='201'").Error)
	s := knowledgeBaseService{db: db}
	scope := retrievalScope{kb: &types.KnowledgeBase{ID: "kb", IndexingStrategy: types.IndexingStrategy{WikiEnabled: true}}}
	search := func() []types.WikiHit {
		t.Helper()
		q := types.UnifiedQuery{Query: "测站201", KBs: []string{"kb"}, Mode: "wiki"}
		require.NoError(t, q.Normalize())
		var out types.UnifiedResult
		_, state, e := s.wikiRecall(t.Context(), scope, q, &out)
		require.NoError(t, e)
		require.Equal(t, "text_only", state)
		require.False(t, out.Truncated)
		return out.Pages
	}
	hits := search()
	require.Len(t, hits, 2)
	require.Equal(t, "201", hits[0].ID)
	require.Equal(t, "001", hits[1].ID)
	require.Equal(t, 1, hits[1].Depth)
	require.NoError(t, db.Exec("INSERT INTO association_dependencies(kb,doc,page_id,stale) VALUES('kb','removed','201',true)").Error)
	require.Empty(t, search())
	var count int64
	require.NoError(t, db.Table("wiki_retrieval_vectors").Count(&count).Error)
	require.Zero(t, count)
}
