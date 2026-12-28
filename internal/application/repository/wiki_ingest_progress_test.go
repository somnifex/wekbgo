package repository

import (
	"path/filepath"
	"testing"

	"github.com/somnifex/wekbgo/internal/database"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func TestWikiSnapshotRecreation(t *testing.T) {
	db, closeDB, err := database.OpenSQLite(filepath.Join(t.TempDir(), "wiki.db"), false, true, &gorm.Config{})
	require.NoError(t, err)
	defer closeDB()
	r := &wikiPageRepository{db: db}
	ctx := t.Context()
	require.NoError(t, db.Exec(`INSERT INTO knowledge_bases(id,name,embedding_model_id,summary_model_id) VALUES('kb','test','','')`).Error)
	require.NoError(t, db.Exec(`INSERT INTO knowledges(id,knowledge_base_id,type,title,source,parse_status,enable_status) VALUES('a','kb','file','a','file','completed','enabled'),('b','kb','file','b','file','completed','enabled')`).Error)
	create := func(id string) *types.WikiPage {
		t.Helper()
		require.NoError(t, db.Exec(`INSERT INTO wiki_pages(id,knowledge_base_id,slug,source_refs) VALUES(?,'kb','concept/tide','["a","b"]')`, id).Error)
		var p types.WikiPage
		require.NoError(t, db.Take(&p, "id=?", id).Error)
		require.NoError(t, applyWikiContributions(db, &p, []types.WikiPageContribution{{KnowledgeID: "a", Content: "first"}, {KnowledgeID: "b", Content: "second"}}))
		return &p
	}
	old := create("old")
	require.NoError(t, r.DeleteWikiSnapshot(ctx, old))
	current := create("new")
	require.ErrorIs(t, r.DeleteWikiSnapshot(ctx, old), ErrWikiPageNotFound)
	require.NoError(t, r.LoadContributions(ctx, current))
	require.Len(t, current.Contributions, 2)
	require.NoError(t, db.Delete(&types.Knowledge{}, "id=?", "a").Error)
	for range 2 {
		require.NoError(t, applyWikiContributions(db, current, []types.WikiPageContribution{{KnowledgeID: "a"}}))
		require.NoError(t, r.LoadContributions(ctx, current))
		require.Len(t, current.Contributions, 1)
		require.Equal(t, "second", current.Contributions[0].Content)
	}
	current.SourceRefs = nil
	require.NoError(t, r.LoadContributions(ctx, current))
	require.Empty(t, current.Contributions)
}
