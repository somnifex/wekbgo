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
	pages           map[string]*types.WikiPage
	readableSources map[string]bool
}

func (s wikiScopePages) GetPageBySlug(_ context.Context, _, slug string) (*types.WikiPage, error) {
	return s.pages[slug], nil
}

func (s wikiScopePages) FilterReadablePage(_ context.Context, _ string, page *types.WikiPage) (*types.WikiPage, error) {
	copyPage := *page
	copyPage.SourceRefs = nil
	for _, ref := range page.SourceRefs {
		id := types.WikiSourceKnowledgeID(ref)
		if s.readableSources[id] {
			copyPage.SourceRefs = append(copyPage.SourceRefs, ref)
		}
	}
	copyPage.Contributions = nil
	for _, contribution := range page.Contributions {
		if s.readableSources[contribution.KnowledgeID] {
			copyPage.Contributions = append(copyPage.Contributions, contribution)
		}
	}
	return &copyPage, nil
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
		"concept/other": {Slug: "concept/other", KnowledgeBaseID: "kb", Summary: "禁用来源摘要", SourceRefs: types.StringArray{types.FormatWikiSourceRef("b", "已禁用标题")}},
	}, readableSources: map[string]bool{"a": true}}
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
		require.NotContains(t, res.Output, "禁用来源摘要")
		require.NotContains(t, res.Output, "已禁用标题")
		require.NotContains(t, fmt.Sprint(res.Data), "concept/other")
		require.Equal(t, types.StringArray{"concept/other"}, svc.pages["concept/main"].OutLinks)
	}
}

func TestWikiReadPageHidesNeighborSummaryWithRemovedSources(t *testing.T) {
	svc := wikiScopePages{
		pages: map[string]*types.WikiPage{
			"concept/main": {
				Slug: "concept/main", KnowledgeBaseID: "kb", Title: "主页面", Content: "可读正文",
				SourceRefs: types.StringArray{types.FormatWikiSourceRef("a", "可读来源")},
				OutLinks:   types.StringArray{"concept/other"},
			},
			"concept/other": {
				Slug: "concept/other", KnowledgeBaseID: "kb", Title: "邻页",
				Summary:    "仅来自禁用来源的敏感摘要",
				SourceRefs: types.StringArray{types.FormatWikiSourceRef("b", "禁用来源标题")},
			},
		},
		readableSources: map[string]bool{"a": true},
	}
	tool := NewWikiReadPageTool(svc, nil, []WikiScope{{KnowledgeBaseID: "kb"}}, nil)
	res, err := tool.Execute(t.Context(), []byte(`{"slugs":["concept/main"]}`))
	require.NoError(t, err)
	require.True(t, res.Success, res.Error)
	require.NotContains(t, res.Output, "仅来自禁用来源的敏感摘要")
	require.NotContains(t, res.Output, "禁用来源标题")
	require.Contains(t, res.Output, "[[concept/other]]")
}

func TestWikiReadPageHidesNeighborSummaryWithUnreferencedContribution(t *testing.T) {
	svc := wikiScopePages{
		pages: map[string]*types.WikiPage{
			"concept/main": {
				Slug: "concept/main", KnowledgeBaseID: "kb", Title: "主页面", Content: "可读正文",
				SourceRefs: types.StringArray{types.FormatWikiSourceRef("a", "可读来源")},
				OutLinks:   types.StringArray{"concept/other"},
			},
			"concept/other": {
				Slug: "concept/other", KnowledgeBaseID: "kb", Title: "邻页",
				Summary:       "来源不明的贡献摘要",
				Contributions: []types.WikiPageContribution{{KnowledgeBaseID: "kb", KnowledgeID: "b", Content: "隐藏贡献"}},
			},
		},
		readableSources: map[string]bool{"a": true},
	}
	tool := NewWikiReadPageTool(svc, nil, []WikiScope{{KnowledgeBaseID: "kb"}}, nil)
	res, err := tool.Execute(t.Context(), []byte(`{"slugs":["concept/main"]}`))
	require.NoError(t, err)
	require.True(t, res.Success, res.Error)
	require.NotContains(t, res.Output, "来源不明的贡献摘要")
	require.NotContains(t, res.Output, "隐藏贡献")
}
