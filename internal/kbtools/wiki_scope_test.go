package kbtools

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
	"github.com/stretchr/testify/require"
)

type wikiScopePages struct {
	interfaces.WikiPageService
	pages map[string]*types.WikiPage
}

func (s wikiScopePages) GetPageBySlug(_ context.Context, _, slug string) (*types.WikiPage, error) {
	return s.pages[slug], nil
}

func TestWikiScopedContributionsAndLinks(t *testing.T) {
	svc := wikiScopePages{pages: map[string]*types.WikiPage{
		"concept/main": {
			Slug: "concept/main", KnowledgeBaseID: "kb", Title: "潮汐", Content: "正文",
			SourceRefs: types.StringArray{types.FormatWikiSourceRef("a", "公开资料"), types.FormatWikiSourceRef("b", "限制资料")},
			OutLinks:   types.StringArray{"concept/other"},
			Contributions: []types.WikiPageContribution{
				{KnowledgeBaseID: "kb", KnowledgeID: "b", Content: "限制片段"},
				{KnowledgeBaseID: "kb", KnowledgeID: "a", Content: "允许片段" + strings.Repeat("潮", 4000)},
			},
		},
		"concept/other": {Slug: "concept/other", KnowledgeBaseID: "kb", Summary: "限制摘要", SourceRefs: types.StringArray{"b"}},
	}}
	for _, budget := range []int{12000, 1800} {
		scope := WikiScope{KnowledgeBaseID: "kb", KnowledgeIDs: []string{"a"}}
		tool := NewWikiReadPageTool(svc, nil, []WikiScope{scope}, nil)
		res, err := tool.Execute(WithOutputBudget(t.Context(), budget), []byte(`{"slugs":["concept/main"]}`))
		require.NoError(t, err)
		require.True(t, res.Success, res.Error)
		require.LessOrEqual(t, len([]rune(res.Output)), budget)
		require.Contains(t, res.Output, "允许片段")
		require.Contains(t, res.Output, "公开资料")
		require.False(t, strings.Contains(res.Output, "限制"), "out-of-scope material in wiki output")
		require.NotContains(t, fmt.Sprint(res.Data), "concept/other")
		require.Equal(t, types.StringArray{"concept/other"}, svc.pages["concept/main"].OutLinks)
	}
}
