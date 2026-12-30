package service

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"github.com/somnifex/wekbgo/internal/application/repository"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"strings"
	"time"
)

type associationGuardKey struct{}
type associationUsageKey struct{}

// Charge a shared page once to the first participating document in ID order.
func (w *associationWorker) recordWikiUsage(id string, response *types.ChatResponse) error {
	var tokens, reported int
	if response != nil {
		tokens = int(max(response.Usage.TotalTokens, response.Usage.PromptTokens+response.Usage.CompletionTokens))
		if tokens > 0 || tokens == 0 && response.Usage.Reported {
			reported = 1
		}
	}
	return w.service.db.WithContext(w.ctx).Exec(`INSERT INTO association_wiki_usage (item_id,model_calls,reported_calls,tokens)
 SELECT ?,1,?,? WHERE EXISTS (SELECT 1 FROM association_runs WHERE id=? AND epoch=? AND state='running' AND lease>?)
 ON CONFLICT(item_id) DO UPDATE SET model_calls=association_wiki_usage.model_calls+1,
 reported_calls=association_wiki_usage.reported_calls+excluded.reported_calls,tokens=association_wiki_usage.tokens+excluded.tokens`,
		id, reported, max(0, tokens), w.run.ID, w.run.Epoch, time.Now().Unix()).Error
}

type associationDraft struct {
	RunID, Slug, Doc                 string
	BaseVersion, ContributionVersion int64
	Data, Fingerprint                string
}

func (associationDraft) TableName() string { return "association_wiki_drafts" }

// The existing extraction pipeline writes to this draft sink. Never feed the
// previous synthetic body to the writer after one of its sources was removed.
type draftPages struct {
	interfaces.WikiPageService
	result *types.WikiPage
}

func (d *draftPages) GetPageBySlug(context.Context, string, string) (*types.WikiPage, error) {
	return nil, repository.ErrWikiPageNotFound
}
func (d *draftPages) GetOrCreatePage(_ context.Context, p *types.WikiPage) (*types.WikiPage, bool, error) {
	d.result = p
	return p, true, nil
}
func (d *draftPages) UpdatePage(_ context.Context, p *types.WikiPage) (*types.WikiPage, error) {
	d.result = p
	return p, nil
}
func (d *draftPages) WritePageContributions(_ context.Context, p *types.WikiPage, rows []types.WikiPageContribution, _ bool) error {
	var content strings.Builder
	for _, row := range rows {
		if row.Content != "" {
			content.WriteString("## " + row.Title + "\n\n" + row.Content + "\n\n")
			p.ChunkRefs = append(p.ChunkRefs, row.ChunkRefs...)
		}
	}
	p.Content = content.String()
	d.result = p
	return nil
}
func (w *associationWorker) wikiPipeline() *wikiIngestService {
	s := w.service
	return &wikiIngestService{wikiService: &wikiPageService{repo: s.wikiRepo, chunkRepo: s.chunkRepo, kbService: s}, knowledgeSvc: &knowledgeService{repo: s.kgRepo, db: s.db}, knowledgeRepo: s.kgRepo, chunkRepo: s.chunkRepo, modelService: s.modelService}
}
func (w *associationWorker) wikiContext(items []types.AssociationRunItem) (context.Context, error) {
	ctx, err := w.authorize()
	if err != nil {
		return nil, err
	}
	guard := func() error {
		if _, err := w.authorize(); err != nil {
			return err
		}
		for _, item := range items {
			if err := w.checkDocument(w.service.db.WithContext(w.ctx), item); err != nil {
				return err
			}
		}
		return nil
	}
	if len(items) > 0 && items[0].ID != "" {
		ctx = context.WithValue(ctx, associationUsageKey{}, func(response *types.ChatResponse) error { return w.recordWikiUsage(items[0].ID, response) })
	}
	return context.WithValue(ctx, associationGuardKey{}, guard), guard()
}
func (w *associationWorker) buildWiki(item types.AssociationRunItem) error {
	if item.Kind != "wiki" {
		return w.repairPage(item)
	}
	ctx, err := w.wikiContext([]types.AssociationRunItem{item})
	if err != nil {
		return err
	}
	updates := map[string]SlugUpdate{}
	if item.Revision != "" {
		pipe := w.wikiPipeline()
		model, err := pipe.wikiModel(ctx, associationWriter(w.kb))
		if err != nil {
			return w.failItem(item, "failed", "wiki_model_unavailable")
		}
		result, mapped, err := pipe.mapOneDocumentRecovered(ctx, model, WikiIngestPayload{KnowledgeBaseID: w.kb.ID}, WikiPendingOp{KnowledgeID: item.ObjectID, Op: WikiOpIngest, Language: types.LanguageFromContextOrDefault(ctx)}, pipe.newWikiBatchContext(w.kb.ID, w.kb.WikiConfig))
		if err != nil || result == nil || len(mapped) == 0 {
			return w.failItem(item, "failed", "wiki_extraction_failed")
		}
		// Reparse emits both an addition and a retraction for the same slug.
		// We replace contributions from scratch and derive removals below.
		for _, u := range mapped {
			if u.Slug != "" && u.Type != "retract" && u.Type != "retractStale" {
				updates[u.Slug] = u
			}
		}
	}
	return w.commit(func(tx *gorm.DB) error {
		if err := w.checkDocument(tx, item); err != nil {
			return err
		}
		var old []string
		if err := tx.Raw(`SELECT p.slug FROM association_dependencies d JOIN wiki_pages p ON p.id=d.page_id AND p.deleted_at IS NULL AND COALESCE(p.last_edit_source,'') NOT IN ('user','agent','revert') WHERE d.kb=? AND d.doc=?`, w.kb.ID, item.ObjectID).Scan(&old).Error; err != nil {
			return err
		}
		for _, slug := range old {
			if _, ok := updates[slug]; !ok {
				updates[slug] = SlugUpdate{Slug: slug, KnowledgeID: item.ObjectID, Type: "retract"}
			}
		}
		for slug, u := range updates {
			data, err := json.Marshal(u)
			if err != nil {
				return err
			}
			draft := associationDraft{RunID: w.run.ID, Doc: item.ObjectID, Slug: slug, Data: string(data), Fingerprint: item.Revision}
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&draft).Error; err != nil {
				return err
			}
			page := types.AssociationRunItem{ID: uuid.NewString(), RunID: w.run.ID, ObjectID: slug, ObjectType: "slug", Kind: "publish", State: "pending"}
			res := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&page)
			if res.Error != nil {
				return res.Error
			}
			if res.RowsAffected == 1 {
				if err := w.owned(tx).Update("total", gorm.Expr("total+1")).Error; err != nil {
					return err
				}
			}
		}
		return tx.Model(&item).Update("state", "mapped").Error
	})
}
func (w *associationWorker) publishWiki() error {
	db := w.service.db.WithContext(w.ctx)
	for {
		var items []types.AssociationRunItem
		if err := db.Where("run_id=? AND kind='publish' AND state='pending'", w.run.ID).Order("object_id").Limit(32).Find(&items).Error; err != nil {
			return err
		}
		if len(items) == 0 {
			break
		}
		for _, item := range items {
			err := w.publishSlug(item)
			if errors.Is(err, errAssociationConflict) {
				err = w.failItem(item, "conflict", "input_changed")
			}
			if err != nil {
				return err
			}
		}
	}
	for {
		var docs []types.AssociationRunItem
		if err := db.Where("run_id=? AND kind='wiki' AND state='mapped'", w.run.ID).Limit(64).Find(&docs).Error; err != nil {
			return err
		}
		if len(docs) == 0 {
			break
		}
		if err := w.commit(func(tx *gorm.DB) error {
			for _, doc := range docs {
				var failed int64
				if err := tx.Raw(`SELECT count(*) FROM association_wiki_drafts d JOIN association_run_items i ON i.run_id=d.run_id AND i.kind='publish' AND i.object_id=d.slug WHERE d.run_id=? AND d.doc=? AND i.state<>'succeeded'`, w.run.ID, doc.ObjectID).Scan(&failed).Error; err != nil {
					return err
				}
				state, reason := "succeeded", ""
				if failed != 0 {
					state, reason = "failed", "page_failed"
				}
				if err := w.checkDocument(tx, doc); err != nil {
					if !errors.Is(err, errAssociationConflict) {
						return err
					}
					state, reason = "conflict", "input_changed"
				}
				if err := w.finishItem(tx, doc, state, reason); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			return err
		}
	}
	return nil
}
func (w *associationWorker) baseline(db *gorm.DB, slug string) (*types.WikiPage, error) {
	var prior []types.AssociationRunItem
	if err := db.Where("run_id=? AND kind='baseline' AND generation=?", w.run.ID, slug).Find(&prior).Error; err != nil {
		return nil, err
	}
	var online []types.WikiPage
	if err := db.Where("knowledge_base_id=? AND slug=?", w.kb.ID, slug).Find(&online).Error; err != nil {
		return nil, err
	}
	if len(online) != len(prior) {
		return nil, errAssociationConflict
	}
	if len(online) == 0 {
		return nil, nil
	}
	if prior[0].Revision != associationPageRevision(online[0]) {
		return nil, errAssociationConflict
	}
	return &online[0], nil
}
func (w *associationWorker) publishSlug(item types.AssociationRunItem) error {
	db := w.service.db.WithContext(w.ctx)
	slug := item.ObjectID
	old, err := w.baseline(db, slug)
	if err != nil {
		return err
	}
	if old != nil && (old.LastEditSource == "user" || old.LastEditSource == "agent" || old.LastEditSource == "revert") {
		return w.failItem(item, "conflict", "manual_page")
	}
	var drafts []associationDraft
	if err := db.Where("run_id=? AND slug=?", w.run.ID, slug).Order("doc").Limit(513).Find(&drafts).Error; err != nil {
		return err
	}
	if len(drafts) > 512 {
		return w.failItem(item, "blocked", "source_limit")
	}
	var items []types.AssociationRunItem
	if err := db.Where("run_id=? AND kind='wiki' AND object_id IN (SELECT doc FROM association_wiki_drafts WHERE run_id=? AND slug=?)", w.run.ID, w.run.ID, slug).Order("object_id").Find(&items).Error; err != nil {
		return err
	}
	var updates []SlugUpdate
	var rows []types.WikiPageContribution
	seen := map[string]bool{}
	revisions := map[string]string{}
	for _, d := range drafts {
		var u SlugUpdate
		if err := json.Unmarshal([]byte(d.Data), &u); err != nil {
			return err
		}
		seen[d.Doc] = true
		if u.Type == "retract" || u.Type == "retractStale" {
			continue
		}
		updates = append(updates, u)
		revisions[d.Doc] = d.Fingerprint
	}
	// Newly extracted slugs can already have unaffected contributors. Reuse their
	// verified contribution, never the obsolete combined text.
	if old != nil {
		for _, doc := range old.SourceKnowledgeIDs() {
			if seen[doc] {
				continue
			}
			var row types.WikiPageContribution
			if err := db.Where("page_id=? AND knowledge_id=?", old.ID, doc).Take(&row).Error; err != nil || row.SourceRevision == "" {
				return errAssociationConflict
			}
			items = append(items, types.AssociationRunItem{Kind: "wiki", ObjectID: doc, Revision: row.SourceRevision})
			revisions[doc] = row.SourceRevision
			updates = append(updates, SlugUpdate{Slug: slug, KnowledgeID: doc, DocTitle: row.Title, DocSummary: row.Content, SourceRef: doc, Type: old.PageType, SourceChunks: row.ChunkRefs, Item: extractedItem{Name: old.Title, Slug: slug, Description: row.Content}})
		}
	}
	ctx, err := w.wikiContext(items)
	if err != nil {
		return err
	}
	var page *types.WikiPage
	var folder []string
	if len(updates) > 0 {
		pipe := w.wikiPipeline()
		model, err := pipe.wikiModel(ctx, associationWriter(w.kb))
		if err != nil {
			return w.failItem(item, "failed", "wiki_model_unavailable")
		}
		batch := pipe.newWikiBatchContext(w.kb.ID, w.kb.WikiConfig)
		if old == nil && updates[0].Type != "summary" {
			folder = pipe.planBatchTaxonomy(ctx, model, w.kb, map[string][]SlugUpdate{slug: updates}, updates[0].Language)[slug]
		}
		sink := &draftPages{WikiPageService: pipe.wikiService}
		pipe.wikiService = sink
		var generated *types.WikiPage
		_, _, failed, deferred, err := pipe.reduceSlugUpdatesOnce(ctx, model, w.kb.ID, slug, updates, batch, &generated)
		if err != nil || failed || deferred || sink.result == nil || strings.TrimSpace(sink.result.Content) == "" {
			return w.failItem(item, "failed", "wiki_generation_failed")
		}
		page = sink.result
		page.LastEditSource = "pipeline"
		page.Status = "published"
		page.SourceRefs = nil
		for _, u := range updates {
			page.SourceRefs = append(page.SourceRefs, types.FormatWikiSourceRef(u.KnowledgeID, u.DocTitle))
		}
		rows, err = pipe.wikiContributionRows(ctx, updates)
		if err != nil {
			return err
		}
		for i := range rows {
			rows[i].SourceRevision = revisions[rows[i].KnowledgeID]
			if page.PageType == "summary" {
				rows[i].Content = page.Content
			}
		}
	}
	var encoded pageEmbedding
	if page != nil && w.kb.EmbeddingModelID != "" {
		encoded, err = w.embedPage(*page)
		if err != nil {
			return err
		}
	}
	return w.commit(func(tx *gorm.DB) error {
		for _, doc := range items {
			if err := w.checkDocument(tx, doc); err != nil {
				return err
			}
		}
		previous, err := w.baseline(tx, slug)
		if err != nil {
			return err
		}
		if page == nil {
			if previous != nil {
				var vectors []types.AssociationRunItem
				if err := tx.Where("run_id=? AND kind='vector' AND object_id=? AND state='pending'", w.run.ID, previous.ID).Find(&vectors).Error; err != nil {
					return err
				}
				for _, vector := range vectors {
					if err := w.finishItem(tx, vector, "succeeded", ""); err != nil {
						return err
					}
				}
				if err := tx.Delete(previous).Error; err != nil {
					return err
				}
			}
		} else if err := w.savePage(tx, page, previous, rows, folder, encoded); err != nil {
			return err
		}
		return w.finishItem(tx, item, "succeeded", "")
	})
}
func (w *associationWorker) savePage(tx *gorm.DB, p, old *types.WikiPage, rows []types.WikiPageContribution, folder []string, encoded pageEmbedding) error {
	ctx := tx.Statement.Context
	repo := repository.NewWikiPageRepository(tx)
	p.OutLinks = wikiOutLinks(p.Content)
	if old != nil {
		p.ID = old.ID
		p.FolderID = old.FolderID
		p.CategoryPath = old.CategoryPath
		p.ParentSlug = old.ParentSlug
		p.InLinks = old.InLinks
		p.Version = old.Version
		p.ContributionVersion = old.ContributionVersion
		p.CreatedAt = old.CreatedAt
		ctx = types.WithWikiPageWriteSnapshot(ctx, old)
	} else if len(folder) > 0 {
		id, path, err := (&wikiPageService{repo: repo}).FindOrCreateFolderPath(ctx, w.kb.ID, folder)
		if err != nil {
			return err
		}
		p.FolderID = id
		p.CategoryPath = path
	}
	if p.CategoryPath == nil {
		p.CategoryPath = types.StringArray{}
	}
	p.Depth = len(p.CategoryPath)
	p.WikiPath = buildWikiPath(p.PageType, p.CategoryPath, p.Title)
	if err := tx.Exec("DELETE FROM association_dependencies WHERE kb=? AND page_id=?", w.kb.ID, p.ID).Error; err != nil {
		return err
	}
	if old == nil {
		if err := repo.Create(ctx, p); err != nil {
			return err
		}
	} else if err := repo.UpdateWithRevision(ctx, p, revisionFromPage(old)); err != nil {
		return err
	}
	if err := tx.Exec("DELETE FROM wiki_page_contributions WHERE page_id=?", p.ID).Error; err != nil {
		return err
	}
	for i := range rows {
		rows[i].PageID = p.ID
		rows[i].KnowledgeBaseID = w.kb.ID
		rows[i].UpdatedAt = time.Now().UTC()
	}
	if len(rows) > 0 {
		if err := tx.CreateInBatches(&rows, 50).Error; err != nil {
			return err
		}
	}
	if err := syncWikiCommitLinks(tx.WithContext(ctx), p); err != nil {
		return err
	}
	if err := w.owned(tx).Update("pages", gorm.Expr("pages+1")).Error; err != nil {
		return err
	}
	if w.kb.EmbeddingModelID == "" {
		return nil
	}
	var persisted types.WikiPage
	if err := tx.Where("id=?", p.ID).Take(&persisted).Error; err != nil {
		return err
	}
	var seq int64
	if err := tx.Raw("SELECT seq FROM association_changes WHERE kb=? AND kind='vector' AND object_id=?", w.kb.ID, p.ID).Scan(&seq).Error; err != nil {
		return err
	}
	item := types.AssociationRunItem{RunID: w.run.ID, ID: uuid.NewString(), ObjectID: p.ID, ObjectType: "page", Kind: "vector", State: "pending", Seq: seq, Revision: associationPageRevision(persisted)}
	res := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&item)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 1 {
		if err := w.owned(tx).Update("total", gorm.Expr("total+1")).Error; err != nil {
			return err
		}
	} else {
		if err := tx.Model(&types.AssociationRunItem{}).Where("run_id=? AND object_id=? AND kind='vector'", w.run.ID, p.ID).Updates(map[string]any{"seq": seq, "revision": item.Revision}).Error; err != nil {
			return err
		}
		if err := tx.Model(&types.AssociationRunItem{}).Where("run_id=? AND object_id=? AND kind='vector'", w.run.ID, p.ID).Pluck("id", &item.ID).Error; err != nil {
			return err
		}
	}
	candidate, err := (retrievalScope{kb: w.kb}).visiblePage(tx, persisted)
	if err != nil {
		return err
	}
	if candidate == nil {
		return errAssociationConflict
	}
	return w.storeEmbedding(tx, item, candidate, encoded)
}
func (w *associationWorker) repairPage(item types.AssociationRunItem) error {
	return w.commit(func(tx *gorm.DB) error {
		var p types.WikiPage
		if err := tx.Where("id=? AND knowledge_base_id=?", item.ObjectID, w.kb.ID).Take(&p).Error; err != nil {
			return errAssociationConflict
		}
		if associationPageRevision(p) != item.Revision {
			return errAssociationConflict
		}
		prev := p
		if item.Kind == "repair_links" {
			p.OutLinks = wikiOutLinks(p.Content)
			if err := repository.NewWikiPageRepository(tx).UpdateLinks(tx.Statement.Context, &prev, &p); err != nil {
				return err
			}
		} else {
			if p.FolderID != "" {
				var f types.WikiFolder
				if err := tx.Where("id=? AND knowledge_base_id=?", p.FolderID, w.kb.ID).Take(&f).Error; err != nil {
					return errAssociationConflict
				}
				p.CategoryPath = types.WikiFolderPathSegments(f.Path)
			} else {
				p.CategoryPath = types.StringArray{}
			}
			if err := tx.Model(&p).Updates(map[string]any{"wiki_path": buildWikiPath(p.PageType, p.CategoryPath, p.Title), "category_path": p.CategoryPath, "depth": len(p.CategoryPath)}).Error; err != nil {
				return err
			}
		}
		return w.finishItem(tx, item, "succeeded", "")
	})
}
