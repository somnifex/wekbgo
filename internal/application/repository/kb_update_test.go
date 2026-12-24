package repository

import (
	"context"
	"strings"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

func TestEditorUpdateOnly(t *testing.T) {
	var updates []string
	matcher := sqlmock.QueryMatcherFunc(func(expected, actual string) error {
		if strings.HasPrefix(actual, "UPDATE") {
			updates = append(updates, actual)
		}
		return sqlmock.QueryMatcherRegexp.Match(expected, actual)
	})
	conn, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(matcher))
	require.NoError(t, err)
	defer conn.Close()
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: conn}), &gorm.Config{})
	require.NoError(t, err)
	repo := NewKnowledgeBaseRepository(db)
	kb := &types.KnowledgeBase{TenantID: 7}
	require.ErrorIs(t, repo.UpdateKnowledgeBase(context.Background(), kb), ErrKnowledgeBaseNotFound)
	kb.ID = "example"
	for _, rows := range []int64{0, 1} {
		mock.ExpectBegin()
		mock.ExpectExec(`UPDATE "knowledge_bases" SET .*"chunking_config"=.* WHERE tenant_id = .* AND .*"id" = `).WillReturnResult(sqlmock.NewResult(0, rows))
		mock.ExpectCommit()
		err = repo.UpdateKnowledgeBase(context.Background(), kb)
		if rows == 0 {
			require.ErrorIs(t, err, ErrKnowledgeBaseNotFound)
		} else {
			require.NoError(t, err)
		}
	}
	require.Len(t, updates, 2)
	for _, query := range updates {
		setClause, whereClause, found := strings.Cut(query, " WHERE ")
		require.True(t, found)
		for _, column := range []string{"id", "tenant_id", "created_at", "creator_id", "deleted_at", "generated_profile", "vector_store_id"} {
			require.NotContains(t, setClause, `"`+column+`"=`, column)
		}
		require.Contains(t, whereClause, "tenant_id = ")
		require.Contains(t, whereClause, `"id" = `)
		require.Contains(t, whereClause, `"knowledge_bases"."deleted_at" IS NULL`)
	}
	require.NoError(t, mock.ExpectationsWereMet())
}
