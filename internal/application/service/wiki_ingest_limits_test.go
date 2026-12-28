package service

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/somnifex/wekbgo/internal/application/repository"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/stretchr/testify/require"
)

func TestWikiSlugLease(t *testing.T) {
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr(), MaxRetries: -1})
	t.Cleanup(func() { client.Close() })
	s := &wikiIngestService{redisClient: client}
	ctx := t.Context()
	const ttl = 150 * time.Millisecond
	key := wikiSlugLockPrefix + "kb:station"
	unexpected := func(context.Context) error {
		t.Fatal("unexpected page write")
		return nil
	}
	acquired, err := s.withSlugLease(ctx, "kb", "station", ttl, func(lock context.Context) error {
		owner, err := server.Get(key)
		require.NoError(t, err)
		for range 2 {
			server.FastForward(2 * ttl / 3)
			require.Eventually(t, func() bool { return server.TTL(key) == ttl }, time.Second, 5*time.Millisecond)
		}
		require.Equal(t, owner, client.Get(ctx, key).Val())
		short, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
		defer cancel()
		ok, err := s.withSlugLock(short, "kb", "station", unexpected)
		require.NoError(t, err)
		require.False(t, ok)
		ok, err = s.withSlugLock(ctx, "elsewhere", "station", func(context.Context) error { return nil })
		require.NoError(t, err)
		require.True(t, ok)
		require.False(t, server.Exists(wikiSlugLockPrefix+"elsewhere:station"))
		require.NoError(t, client.Set(ctx, key, "next", time.Minute).Err())
		select {
		case <-lock.Done():
		case <-time.After(time.Second):
			t.Fatal("lost lease did not cancel work")
		}
		return nil
	})
	require.True(t, acquired)
	require.ErrorIs(t, err, context.Canceled)
	require.Equal(t, "next", client.Get(ctx, key).Val())
	require.Equal(t, time.Minute, server.TTL(key))
	server.SetError("ERR unavailable")
	acquired, err = s.withSlugLock(ctx, "kb", "other", unexpected)
	require.False(t, acquired)
	require.Error(t, err)
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	acquired, err = (&wikiIngestService{}).withSlugLock(canceled, "kb", "station", unexpected)
	require.False(t, acquired)
	require.ErrorIs(t, err, context.Canceled)
}

func TestWikiRewritePreservesPublishedPage(t *testing.T) {
	ctx := t.Context()
	db := recoverySQLite(t)
	svc, ops := wikiTestClaim(t, db)
	svc.knowledgeSvc = &knowledgeService{repo: repository.NewKnowledgeRepository(db)}
	pages := repository.NewWikiPageRepository(db)
	svc.wikiService = NewWikiPageService(pages, nil, nil, svc.pendingRepo, nil)
	const slug = "concept/tide"
	original := &types.WikiPage{ID: "tide", KnowledgeBaseID: "kb", Slug: slug, Title: "潮汐", PageType: types.WikiPageTypeConcept,
		Content: "保留已有正文", SourceRefs: types.StringArray{"other|旧资料"}, Version: 1, Status: types.WikiPageStatusPublished}
	require.NoError(t, pages.Create(ctx, original))
	run := newWikiRun(svc, ops)
	require.NoError(t, run.docs["doc"].prepare(ctx, "kb", "zh"))
	updates := []SlugUpdate{{Type: types.WikiPageTypeConcept, KnowledgeID: "doc", SourceRef: "doc|新资料", Slug: slug}}
	model := &wikiScriptedModel{}
	check := func(c context.Context, want error, attempts int) {
		t.Helper()
		pageCtx, active, err := run.page(c, slug, updates)
		require.NoError(t, err)
		var result *types.WikiPage
		changed, _, _, _, err := svc.reduceSlugUpdatesOnce(pageCtx, model, "kb", slug, active, svc.newWikiBatchContext("kb", nil), &result)
		require.ErrorIs(t, err, want)
		if want == errRewriteBudget {
			require.ErrorIs(t, err, errWikiContributionContentMissing)
			work := &wikiWork{}
			work.noteFailure(err)
			require.Equal(t, "wiki_rewrite_budget_exceeded", work.resultFailureReason())
			require.Empty(t, model.formats)
		}
		require.False(t, changed)
		current, err := pages.GetByID(ctx, original.ID)
		require.NoError(t, err)
		require.Equal(t, original.Content, current.Content)
		require.Equal(t, original.SourceRefs, current.SourceRefs)
		require.Equal(t, original.Version, current.Version)
		var count int64
		require.NoError(t, db.Model(&types.WikiPageRevision{}).Where("page_id=?", original.ID).Count(&count).Error)
		require.Zero(t, count)
		var progress types.WikiPageProgress
		require.NoError(t, db.Where("slug=?", slug).Take(&progress).Error)
		require.False(t, progress.Applied)
		require.EqualValues(t, attempts, progress.Attempts)
	}
	t.Setenv("WEKBGO_WIKI_REWRITE_MAX_INPUT_BYTES", "1")
	check(ctx, errRewriteBudget, 0)
	t.Setenv("WEKBGO_WIKI_REWRITE_MAX_INPUT_BYTES", "0")
	server := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: server.Addr(), MaxRetries: -1})
	defer client.Close()
	svc.redisClient = client
	acquired, err := svc.withSlugLease(ctx, "kb", slug, 150*time.Millisecond, func(lock context.Context) error {
		model.cancel = func() {
			_ = server.Set(wikiSlugLockPrefix+"kb:"+slug, "another-worker")
			select {
			case <-lock.Done():
			case <-time.After(2 * time.Second):
			}
		}
		check(lock, context.Canceled, 1)
		return nil
	})
	require.True(t, acquired)
	require.ErrorIs(t, err, context.Canceled)
}

func TestWikiManualRetractWithAdditionPreservesProse(t *testing.T) {
	ctx := t.Context()
	db := recoverySQLite(t)
	svc, ops := wikiTestClaim(t, db)
	svc.knowledgeSvc = &knowledgeService{repo: repository.NewKnowledgeRepository(db)}
	pages := repository.NewWikiPageRepository(db)
	svc.wikiService = NewWikiPageService(pages, nil, nil, svc.pendingRepo, nil)
	const slug = "concept/manual"
	page := &types.WikiPage{ID: "manual", KnowledgeBaseID: "kb", Slug: slug, Title: "人工页", PageType: types.WikiPageTypeConcept,
		Content: "人工正文", LastEditSource: types.WikiEditSourceUser, SourceRefs: types.StringArray{"other|旧资料", "kept|保留"},
		Version: 3, Status: types.WikiPageStatusPublished}
	require.NoError(t, pages.Create(ctx, page))
	run := newWikiRun(svc, ops)
	w := run.docs["doc"]
	require.NoError(t, w.prepare(ctx, "kb", "zh"))
	updates := []SlugUpdate{
		{Type: "retract", KnowledgeID: "other", Slug: slug, ExpectedPageID: page.ID},
		{Type: types.WikiPageTypeConcept, KnowledgeID: "doc", SourceRef: "doc|新资料", DocTitle: "新资料", DocSummary: "新贡献", Slug: slug},
	}
	model := &wikiScriptedModel{}
	var result *types.WikiPage
	changed, _, failed, _, err := svc.reduceSlugUpdatesOnce(run.context(ctx, slug, w), model, "kb", slug, updates, svc.newWikiBatchContext("kb", nil), &result)
	require.NoError(t, err)
	require.True(t, changed)
	require.False(t, failed)
	require.Empty(t, model.formats)
	saved, err := pages.GetByID(ctx, page.ID)
	require.NoError(t, err)
	require.Equal(t, page.Content, saved.Content)
	require.Equal(t, page.Version, saved.Version)
	require.Equal(t, types.WikiEditSourceUser, saved.LastEditSource)
	require.ElementsMatch(t, []string{"doc|新资料", "kept|保留"}, saved.SourceRefs)
	var rows []types.WikiPageContribution
	require.NoError(t, db.Where("page_id=?", page.ID).Find(&rows).Error)
	require.Len(t, rows, 1)
	require.Equal(t, "doc", rows[0].KnowledgeID)
	require.Equal(t, w.plan.SourceRevision, rows[0].SourceRevision)
	require.Equal(t, "新贡献", rows[0].Content)
}

func TestWikiLimitPagesAfterCitations(t *testing.T) {
	for _, limit := range []int{0, 1, 2, 3, 4} {
		for _, doc := range []string{"first", "second"} {
			a := extractedItem{Name: doc, Slug: "entity/a"}
			b := extractedItem{Name: "b", Slug: "entity/b"}
			added := newSlugFromCitation{Name: "c", Slug: "concept/c"}
			e, c, _ := mergeCitationsIntoItems([]extractedItem{b, a, b}, []extractedItem{a}, nil, []newSlugFromCitation{added, added})
			e, c, extra, capped := wikiLimitPages(e, c, limit)
			want := []string{"concept/c", "entity/a", "entity/b"}
			n := len(want)
			if limit > 0 {
				n = limit - 1 // reserve the summary page
			}
			var selected []string
			for _, slug := range want[:n] {
				selected = append(selected, slug)
			}
			var actualSelected []string
			for _, item := range append(e, c...) {
				actualSelected = append(actualSelected, item.Slug)
			}
			require.ElementsMatch(t, selected, actualSelected)
			require.Equal(t, want[n:], append([]string{}, extra...))
			require.Equal(t, n < len(want), capped)
			if slices.Contains(selected, "entity/a") {
				require.Equal(t, doc, e[0].Name)
			}
		}
	}
}

func TestWikiExcessLinksSQLite(t *testing.T) {
	db := recoverySQLite(t)
	require.NoError(t, db.Exec("INSERT INTO wiki_pages(id,knowledge_base_id,slug,title,page_type) VALUES ('p','kb','concept/a','A','concept'),('q','elsewhere','concept/b','B','concept')").Error)
	store := repository.NewTaskPendingOpsRepository(db).(wikiStore)
	code := "\n~~~md\n[[concept/b|B]]\n~~~\n"
	got, err := wikiFilterExcessLinks(t.Context(), store, "kb", []string{"concept/a", "concept/b"}, "[[concept/a|A]] [[concept/b|B]] [[concept/c]]"+code)
	require.NoError(t, err)
	require.Equal(t, "[[concept/a|A]] B [[concept/c]]"+code, got)
}
