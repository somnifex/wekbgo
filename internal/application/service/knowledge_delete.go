package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/hibiken/asynq"
	"github.com/somnifex/wekbgo/internal/application/repository"
	"github.com/somnifex/wekbgo/internal/application/service/retriever"
	apperrors "github.com/somnifex/wekbgo/internal/errors"
	"github.com/somnifex/wekbgo/internal/logger"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
	"golang.org/x/sync/errgroup"
)

// collectImageURLs extracts unique provider:// image URLs from image_info JSON strings.
func collectImageURLs(ctx context.Context, imageInfos []string) []string {
	seen := make(map[string]struct{})
	var urls []string
	for _, info := range imageInfos {
		if info == "" {
			continue
		}
		var images []*types.ImageInfo
		if err := json.Unmarshal([]byte(info), &images); err != nil {
			logger.Warnf(ctx, "Failed to parse image_info JSON: %v", err)
			continue
		}
		for _, img := range images {
			if img.URL != "" {
				if _, exists := seen[img.URL]; !exists {
					seen[img.URL] = struct{}{}
					urls = append(urls, img.URL)
				}
			}
		}
	}
	return urls
}

// mergeKnowledgeReleaseURLs unions ImageInfo URLs with derived catalog
// bindings for the knowledge entries being removed. Parsed documents often
// embed resource:// handles only in markdown; multimodal ImageInfo is empty
// until (or unless) those tasks finish, so attachment/extracted-image rows
// are the complete claim set. Source files stay out of this list: reparse
// and manual cleanup must keep the original document, and knowledge delete
// already removes FilePath separately.
//
// Never release this list before re-indexing. Manual publication filters out
// retained handles and rechecks references after the new chunks commit.
func mergeKnowledgeReleaseURLs(
	ctx context.Context,
	catalog interfaces.ResourceCatalog,
	knowledgeIDs []string,
	imageURLs []string,
) []string {
	seen := make(map[string]struct{}, len(imageURLs))
	out := make([]string, 0, len(imageURLs))
	add := func(url string) {
		url = strings.TrimSpace(url)
		if url == "" {
			return
		}
		if _, exists := seen[url]; exists {
			return
		}
		seen[url] = struct{}{}
		out = append(out, url)
	}
	for _, url := range imageURLs {
		add(url)
	}
	if catalog == nil || len(knowledgeIDs) == 0 {
		return out
	}
	refs, err := catalog.ListReferencesByOwner(ctx, types.ResourceOwnerKnowledge, knowledgeIDs...)
	if err != nil {
		logger.Warnf(ctx, "Failed to list knowledge resource bindings for release: %v", err)
		return out
	}
	for _, ref := range refs {
		add(ref)
	}
	return out
}

// knowledgeResourceOwners builds the releaser for a set of knowledge entries
// being deleted. A nil catalog (no resource registry) yields nil, which
// deleteExtractedImages treats as "delete unconditionally", i.e. the behaviour
// from before bindings were tracked.
func knowledgeResourceOwners(catalog interfaces.ResourceCatalog, knowledgeIDs ...string) *resourceReleaser {
	if catalog == nil || len(knowledgeIDs) == 0 {
		return nil
	}
	return &resourceReleaser{catalog: catalog, ownerType: types.ResourceOwnerKnowledge, ownerIDs: knowledgeIDs}
}

// resourceReleaser decides whether a stored file's bytes may be deleted along
// with the domain object that referenced them.
//
// A file can be claimed by more than one owner — an answer saved into the
// knowledge base shares the very blob the chat message still shows, and two
// knowledge entries can share an image. Deleting one owner must drop only that
// owner's claim; the bytes go away when the last claim does.
type resourceReleaser struct {
	catalog   interfaces.ResourceCatalog
	ownerType string
	ownerIDs  []string
}

// deletable drops this releaser's claims on ref and reports whether the bytes
// are now unreferenced.
//
// An unreadable binding count keeps the file. The cost of keeping it is an
// orphaned blob that a later delete can still reclaim; the cost of guessing
// wrong the other way is an image vanishing from a conversation or document
// that nobody deleted.
func (r *resourceReleaser) deletable(ctx context.Context, ref string) bool {
	if r == nil || r.catalog == nil {
		return true
	}
	remaining := int64(-1)
	for _, ownerID := range r.ownerIDs {
		count, err := r.catalog.Release(ctx, ref, r.ownerType, ownerID)
		if err != nil {
			logger.Warnf(ctx, "Failed to release resource %s from %s %s: %v",
				ref, r.ownerType, ownerID, err)
			return false
		}
		if count >= 0 {
			remaining = count
		}
	}
	// -1 means the reference is not a catalog handle: no claims to account
	// for, so fall back to deleting it as before.
	return remaining <= 0
}

// deleteExtractedImages deletes all extracted image files from storage.
// Standalone function — callable from both knowledgeService and knowledgeBaseService.
// Errors are logged but do not fail the overall deletion.
//
// releaser may be nil, in which case every file is deleted unconditionally.
func deleteExtractedImages(
	ctx context.Context,
	fileSvc interfaces.FileService,
	releaser *resourceReleaser,
	imageURLs []string,
) {
	if len(imageURLs) == 0 {
		return
	}
	logger.Infof(ctx, "Deleting %d extracted images", len(imageURLs))
	for _, url := range imageURLs {
		if !releaser.deletable(ctx, url) {
			logger.Infof(ctx, "Keeping extracted image %s: another owner may still reference it", url)
			continue
		}
		if fileSvc != nil {
			if err := fileSvc.DeleteFile(ctx, url); err != nil {
				logger.Errorf(ctx, "Failed to delete extracted image %s: %v", url, err)
			}
		}
	}
}

// DeleteKnowledge deletes a knowledge entry and all related resources
func (s *knowledgeService) DeleteKnowledge(ctx context.Context, id string) error {
	plan, err := s.planKnowledgeDelete(ctx, []string{id})
	if err != nil {
		return err
	}
	return s.executeKnowledgeDelete(plan, true)
}

// cleanupWikiOnKnowledgeDelete handles wiki pages when a source document is deleted.
//
// There are three sources of truth we must keep consistent:
//   - The knowledge row (being soft-deleted right now by the caller)
//   - Wiki pages whose source_refs include this knowledge
//   - Pending/in-flight wiki_ingest tasks that may create *new* pages pointing at it
//
// Dependency invalidation is transactional. Cleanup never enqueues model work.
func (s *knowledgeService) cleanupWikiOnKnowledgeDelete(ctx context.Context, knowledge *types.Knowledge) {
	if err := s.cleanupWikiReferences(ctx, knowledge, s.wikiChunkRefsForKnowledge(ctx, knowledge)); err != nil {
		logger.Warnf(ctx, "wiki cleanup failed: %v", err)
	}
}

func (s *knowledgeService) cleanupWikiReferences(
	ctx context.Context,
	knowledge *types.Knowledge,
	sourceChunkRefs map[string]bool,
) error {
	if knowledge == nil {
		return nil
	}
	kbID := knowledge.KnowledgeBaseID
	knowledgeID := knowledge.ID
	if kbID == "" || knowledgeID == "" {
		return nil
	}

	var cleanupErr error

	if s.wikiRepo == nil {
		return nil
	}
	pages, err := s.wikiRepo.ListBySourceRef(ctx, kbID, knowledgeID)
	if err != nil {
		logger.Warnf(ctx, "wiki cleanup: failed to list pages by source ref %s: %v", knowledgeID, err)
		return errors.Join(cleanupErr, err)
	}

	var deletedSlugs []string
	for _, page := range pages {
		if page.PageType == types.WikiPageTypeIndex {
			continue
		}

		deleted, err := s.cleanupWikiPageBySnapshot(ctx, kbID, knowledgeID, sourceChunkRefs, page.ID, page.Slug)
		if err != nil {
			cleanupErr = errors.Join(cleanupErr, fmt.Errorf("wiki cleanup %s: %w", page.ID, err))
		} else if deleted {
			deletedSlugs = append(deletedSlugs, page.Slug)
		}
	}

	if len(deletedSlugs) > 0 {
		logger.Infof(ctx, "wiki cleanup: deleted %d pages after knowledge %s deletion: %v",
			len(deletedSlugs), knowledgeID, deletedSlugs)
	}

	return cleanupErr
}

func (s *knowledgeService) cleanupWikiPageBySnapshot(
	ctx context.Context, kbID, knowledgeID string, sourceChunkRefs map[string]bool, pageID, pageSlug string,
) (bool, error) {
	for attempt := 1; ; attempt++ {
		page, err := s.wikiService.GetPageByIDForMaintenance(ctx, pageID)
		if errors.Is(err, repository.ErrWikiPageNotFound) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		if page == nil || page.KnowledgeBaseID != kbID || page.Slug != pageSlug || page.PageType == types.WikiPageTypeIndex {
			return false, nil
		}
		writeCtx := types.WithWikiPageWriteSnapshot(ctx, page)
		remaining := removeSourceRef(page.SourceRefs, knowledgeID)
		deleting := len(remaining) == 0 && page.LastEditSource != types.WikiEditSourceUser && page.LastEditSource != types.WikiEditSourceRevert
		if deleting {
			err = s.wikiService.DeletePage(writeCtx, kbID, pageSlug)
		} else {
			page.SourceRefs = remaining
			page.ChunkRefs = removeChunkRefs(page.ChunkRefs, sourceChunkRefs)
			if page.ContributionVersion > 0 {
				writeCtx = wikiRemoveContribution(writeCtx, knowledgeID)
			}
			err = s.wikiService.UpdatePageMeta(writeCtx, page)
		}
		if errors.Is(err, repository.ErrWikiPageNotFound) {
			return false, nil
		}
		if !errors.Is(err, repository.ErrWikiPageConflict) || attempt >= wikiPageConflictMaxAttempts {
			return deleting && err == nil, err
		}
		if err := waitWikiPageConflictRetry(ctx, attempt); err != nil {
			return false, err
		}
	}
}

func (s *knowledgeService) wikiChunkRefsForKnowledge(ctx context.Context, knowledge *types.Knowledge) map[string]bool {
	if knowledge == nil || s.chunkRepo == nil {
		return nil
	}
	chunks, err := s.chunkRepo.ListAllChunksByKnowledgeID(ctx, knowledge.ID)
	if err != nil {
		logger.Warnf(ctx, "wiki cleanup: failed to list chunks for knowledge %s: %v", knowledge.ID, err)
		return nil
	}
	refs := make(map[string]bool, len(chunks))
	for _, chunk := range chunks {
		if chunk == nil || chunk.ID == "" {
			continue
		}
		refs[chunk.ID] = true
	}
	return refs
}

// scrubWikiPendingIngest removes only legacy ingest operations for this document.
// Retractions use a different operation and must survive cleanup.
func (s *knowledgeService) scrubWikiPendingIngest(ctx context.Context, kbID, knowledgeID, reason string) {
	if s.taskPendingRepo == nil || kbID == "" || knowledgeID == "" {
		return
	}
	err := s.taskPendingRepo.DeleteByDedupKey(ctx, wikiTaskType, wikiTaskScope, kbID, knowledgeID, WikiOpIngest)
	if err != nil {
		logger.Warnf(ctx, "wiki %s: failed to scrub pending ingest ops for knowledge %s: %v", reason, knowledgeID, err)
		return
	}
	logger.Infof(ctx, "wiki %s: scrubbed pending ingest ops for knowledge %s", reason, knowledgeID)
}

// prepareWikiForReparse clears legacy ingest work before replacing chunks.
// The next manual build reconciles page contributions from the new revision.
func (s *knowledgeService) prepareWikiForReparse(ctx context.Context, knowledge *types.Knowledge) {
	if knowledge == nil {
		return
	}
	kbID := knowledge.KnowledgeBaseID
	knowledgeID := knowledge.ID
	if kbID == "" || knowledgeID == "" {
		return
	}
	s.scrubWikiPendingIngest(ctx, kbID, knowledgeID, "reparse")
}

// removeSourceRef removes entries from source_refs that match a knowledge ID.
// Handles both old format ("knowledgeID") and new format ("knowledgeID|title").
func removeSourceRef(refs types.StringArray, knowledgeID string) types.StringArray {
	var result types.StringArray
	for _, ref := range refs {
		if types.WikiSourceRefMatchesKnowledge(ref, knowledgeID) {
			continue
		}
		result = append(result, ref)
	}
	return result
}

func removeChunkRefs(refs types.StringArray, removed map[string]bool) types.StringArray {
	if len(refs) == 0 || len(removed) == 0 {
		return refs
	}
	result := make(types.StringArray, 0, len(refs))
	for _, ref := range refs {
		if removed[ref] {
			continue
		}
		result = append(result, ref)
	}
	return result
}

type knowledgeVectorDeleteGroup struct {
	VectorStoreID    string
	EmbeddingModelID string
	Type             string
	KnowledgeIDs     []string
}

func buildKnowledgeVectorDeleteGroups(
	knowledges []*types.Knowledge,
	knowledgeBases map[string]*types.KnowledgeBase,
) []knowledgeVectorDeleteGroup {
	type groupKey struct {
		VectorStoreID    string
		EmbeddingModelID string
		Type             string
	}

	grouped := make(map[groupKey][]string)
	for _, knowledge := range knowledges {
		if knowledge == nil {
			continue
		}
		var vectorStoreID string
		if kb := knowledgeBases[knowledge.KnowledgeBaseID]; kb != nil && kb.VectorStoreID != nil {
			vectorStoreID = strings.TrimSpace(*kb.VectorStoreID)
		}
		key := groupKey{
			VectorStoreID:    vectorStoreID,
			EmbeddingModelID: knowledge.EmbeddingModelID,
			Type:             knowledge.Type,
		}
		grouped[key] = append(grouped[key], knowledge.ID)
	}

	groups := make([]knowledgeVectorDeleteGroup, 0, len(grouped))
	for key, knowledgeIDs := range grouped {
		groups = append(groups, knowledgeVectorDeleteGroup{
			VectorStoreID:    key.VectorStoreID,
			EmbeddingModelID: key.EmbeddingModelID,
			Type:             key.Type,
			KnowledgeIDs:     knowledgeIDs,
		})
	}
	return groups
}

// DeleteKnowledgeList deletes a knowledge entry and all related resources
func (s *knowledgeService) DeleteKnowledgeList(ctx context.Context, ids []string) error {
	plan, err := s.planKnowledgeDelete(ctx, ids)
	if err != nil {
		return err
	}
	return s.executeKnowledgeDelete(plan, false)
}

func (s *knowledgeService) executeKnowledgeDelete(plan *knowledgeDeletePlan, single bool) error {
	if len(plan.ids) == 0 {
		return nil
	}
	ctx, ids, knowledgeList := plan.ctx, plan.ids, plan.knowledge
	knowledgeBases, kbFileServices := plan.kbs, plan.files

	// Mark all as deleting first to prevent async task conflicts.
	// Remember which entries still had queued / in-flight downstream tasks
	// so we can dequeue them in one pass after marking.
	limits := make(map[string]types.DocumentTaskLimit)
	seen := make(map[string]bool)
	var markErr error
	for _, k := range knowledgeList {
		if seen[k.ID] {
			continue
		}
		seen[k.ID] = true
		attempt := 0
		if !plan.rowsDeleted {
			attempt, markErr = s.stopDocument(ctx, k, map[string]any{"parse_status": types.ParseStatusDeleting})
			if markErr != nil {
				break
			}
		} else {
			attempt = s.tracker().LatestAttempt(ctx, k.ID)
		}
		if isInFlightParseStatus(k.ParseStatus) {
			limits[k.ID] = types.DocumentTaskLimit{KnowledgeBaseID: k.KnowledgeBaseID, Before: attempt + 1}
		}
		k.ParseStatus = types.ParseStatusDeleting
	}
	s.dequeueBefore(context.WithoutCancel(ctx), limits)
	if markErr != nil {
		return markErr
	}
	chunkImageInfos := plan.imageInfo
	knowledgeToKB := make(map[string]string)
	for _, k := range knowledgeList {
		knowledgeToKB[k.ID] = k.KnowledgeBaseID
	}
	kbImageInfos := make(map[string][]string) // kbID → []imageInfo JSON
	for _, ci := range chunkImageInfos {
		kbID := knowledgeToKB[ci.KnowledgeID]
		kbImageInfos[kbID] = append(kbImageInfos[kbID], ci.ImageInfo)
	}
	kbImageURLs := make(map[string][]string) // kbID → []imageURL (deduplicated)
	for kbID, infos := range kbImageInfos {
		kbImageURLs[kbID] = collectImageURLs(ctx, infos)
	}
	kbKnowledgeIDs := make(map[string][]string) // kbID → knowledge IDs releasing their claims
	for _, k := range knowledgeList {
		kbKnowledgeIDs[k.KnowledgeBaseID] = append(kbKnowledgeIDs[k.KnowledgeBaseID], k.ID)
	}
	archives := make(map[string]map[string]interfaces.FileService)
	for kbID, ids := range kbKnowledgeIDs {
		refs, err := versionPaths(ctx, s.db, ids)
		if err != nil {
			return err
		}
		if len(refs) > 0 {
			kb := knowledgeBases[kbID]
			payload := types.KBDeletePayload{KnowledgeBaseID: kbID, StorageBackendID: storageBackendID(kb.StorageBackendID), StorageProvider: kb.GetStorageProvider()}
			archives[kbID], err = s.storage().resolveKBDeleteFiles(ctx, payload, nil, refs)
			if err != nil {
				return err
			}
		}
		kbImageURLs[kbID] = mergeKnowledgeReleaseURLs(ctx, s.resourceCatalog, ids, kbImageURLs[kbID])
	}

	// Do not discard source chunks, Wiki references or vectors on a graph failure.
	if s.graphEngine != nil {
		spaces := make([]types.NameSpace, 0, len(knowledgeList))
		for _, k := range knowledgeList {
			spaces = append(spaces, types.NameSpace{KnowledgeBase: k.KnowledgeBaseID, Knowledge: k.ID})
		}
		if err := s.graphEngine.DelGraph(ctx, spaces); err != nil {
			return fmt.Errorf("delete knowledge graph: %w", err)
		}
	}
	wg := errgroup.Group{}
	wg.Go(func() error {

		for _, group := range buildKnowledgeVectorDeleteGroups(knowledgeList, knowledgeBases) {
			// Wiki-only knowledge never had embeddings written to the vector store,
			// and its EmbeddingModelID is intentionally empty. Skip the whole group
			// to avoid the spurious "model ID cannot be empty" failure.
			if strings.TrimSpace(group.EmbeddingModelID) == "" {
				logger.Infof(ctx, "Skipping vector store cleanup for %d knowledge entries without embedding model", len(group.KnowledgeIDs))
				continue
			}

			var vectorStoreID *string
			if group.VectorStoreID != "" {
				storeID := group.VectorStoreID
				vectorStoreID = &storeID
			}
			retrieveEngine, err := retriever.CreateRetrieveEngineForKB(
				ctx, s.retrieveEngine, s.ownership, vectorStoreID)
			if err != nil {
				logger.GetLogger(ctx).WithField("error", err).Errorf("DeleteKnowledge delete knowledge embedding failed")
				return err
			}
			embeddingModel, err := s.modelService.GetEmbeddingModel(ctx, group.EmbeddingModelID)
			if err != nil {
				logger.GetLogger(ctx).WithField("error", err).Errorf("DeleteKnowledge get embedding model failed")
				return err
			}
			if err := retrieveEngine.DeleteByKnowledgeIDList(ctx, group.KnowledgeIDs, embeddingModel.GetDimensions(), group.Type); err != nil {
				logger.GetLogger(ctx).
					WithField("error", err).
					Errorf("DeleteKnowledge delete knowledge embedding failed")
				return err
			}
		}
		return nil
	})

	// Wiki cleanup needs the source chunks to resolve chunk_refs before deletion.
	for _, knowledge := range knowledgeList {
		kb := knowledgeBases[knowledge.KnowledgeBaseID]
		if kb != nil && kb.IsWikiEnabled() {
			s.cleanupWikiOnKnowledgeDelete(ctx, knowledge)
		}
	}

	wg.Go(func() error {
		if err := s.chunkRepo.DeleteByKnowledgeList(ctx, ids); err != nil {
			logger.GetLogger(ctx).WithField("error", err).Errorf("DeleteKnowledge delete chunks failed")
			return err
		}
		return nil
	})

	if err := wg.Wait(); err != nil {
		return err
	}
	for _, knowledgeID := range ids {
		if err := s.repo.DeleteKnowledgeTagRelations(ctx, knowledgeID); err != nil {
			logger.Warnf(ctx, "Failed to delete tag relations for knowledge %s: %v", knowledgeID, err)
		}
	}
	// 软删除触发器会移除历史路径，先按归档时的存储绑定释放引用，失败时可重试。
	for kbID, files := range archives {
		if err := s.storage().deleteKBDeleteFiles(ctx, kbKnowledgeIDs[kbID], files); err != nil {
			return err
		}
	}
	// Delete rows before removing non-archived files so failed deletes can be retried
	// without leaving a live document that cannot be reparsed (issue #2192).
	if !plan.rowsDeleted {
		if err := s.repo.DeleteKnowledgeList(ctx, ids); err != nil {
			return err
		}
	}

	for _, knowledge := range knowledgeList {
		if knowledge.FilePath != "" {
			kbID := knowledge.KnowledgeBaseID
			if _, archived := archives[kbID][knowledge.FilePath]; archived {
				continue
			}
			if s.storageResolver != nil && s.resourceCatalog != nil {
				kbImageURLs[kbID] = append(kbImageURLs[kbID], knowledge.FilePath)
				continue
			}
			fSvc := kbFileServices[kbID]
			if err := fSvc.DeleteFile(ctx, knowledge.FilePath); err != nil {
				logger.GetLogger(ctx).WithField("error", err).Errorf("DeleteKnowledge delete file failed")
			}
		}
	}
	// Delete extracted images per KB
	for kbID, urls := range kbImageURLs {
		fSvc := kbFileServices[kbID]
		if fSvc == nil {
			logger.Warnf(ctx, "No file service for KB %s, skipping %d image deletions", kbID, len(urls))
			continue
		}
		if s.storageResolver != nil && s.resourceCatalog != nil {
			seen := map[string]bool{}
			for _, ref := range urls {
				if _, archived := archives[kbID][ref]; archived {
					continue
				}
				if seen[ref] || !isStoredImageURL(ref) {
					continue
				}
				seen[ref] = true
				fs, err := s.resolveFileServiceForPath(ctx, knowledgeBases[kbID], ref)
				if err != nil {
					logger.Warnf(ctx, "resolve archived file: %v", err)
					continue
				}
				deleteExtractedImages(ctx, fs, knowledgeResourceOwners(s.resourceCatalog, kbKnowledgeIDs[kbID]...), []string{ref})
			}
			continue
		}
		deleteExtractedImages(ctx, fSvc, knowledgeResourceOwners(s.resourceCatalog, kbKnowledgeIDs[kbID]...), urls)
	}
	byKB := make(map[string][]*types.Knowledge)
	for i := range knowledgeList {
		knowledge := knowledgeList[i]
		byKB[knowledge.KnowledgeBaseID] = append(byKB[knowledge.KnowledgeBaseID], knowledge)
	}
	for kbID, knowledges := range byKB {
		// Deleted documents simply drop out of the description aggregation;
		// the refresh recomputes counts and topics from what remains.
		_ = requestKnowledgeBaseProfileRefresh(ctx, s.task, knowledgeBases[kbID], false)
		knowledgeIDs := make([]string, 0, len(knowledges))
		titles := make([]string, 0, len(knowledges))
		for _, knowledge := range knowledges {
			knowledgeIDs = append(knowledgeIDs, knowledge.ID)
			titles = append(titles, knowledge.Title)
		}
		details := map[string]any{"count": len(knowledgeIDs)}
		if len(knowledgeIDs) <= 20 {
			details["knowledge_ids"] = knowledgeIDs
		}
		kbActivityAppendSampleTitles(details, titles...)
		if single {
			knowledge := knowledges[0]
			recordKBActivity(ctx, s.audit, kbID, types.AuditActionKnowledgeDeleted,
				"knowledge", knowledge.ID, types.AuditOutcomeSuccess,
				map[string]any{"title": knowledge.Title, "type": knowledge.Type})
			continue
		}
		recordKBActivity(ctx, s.audit, kbID, types.AuditActionKnowledgeBatchDeleted,
			"knowledge", "", types.AuditOutcomeSuccess, details)
	}
	return nil
}

func (s *knowledgeService) cleanupKnowledgeResources(ctx context.Context, knowledge *types.Knowledge) error {
	logger.GetLogger(ctx).Infof("Cleaning knowledge resources before manual update, knowledge ID: %s", knowledge.ID)

	var cleanupErr error

	if knowledge.ParseStatus == types.ManualKnowledgeStatusDraft && knowledge.StorageSize == 0 {
		// Draft without indexed data, skip cleanup.
		return nil
	}

	kb, err := knowledgeWriteKB(ctx, s.kbService, knowledge)
	if err != nil {
		return fmt.Errorf("resolve cleanup knowledge base: %w", err)
	}
	if s.graphEngine != nil {
		if err := s.graphEngine.DelGraph(ctx, []types.NameSpace{{KnowledgeBase: kb.ID, Knowledge: knowledge.ID}}); err != nil {
			return fmt.Errorf("delete manual graph: %w", err)
		}
	}
	if knowledge.EmbeddingModelID != "" {
		retrieveEngine, err := retriever.CreateRetrieveEngineForKB(
			ctx, s.retrieveEngine, s.ownership, kb.VectorStoreID)
		if err != nil {
			logger.GetLogger(ctx).WithField("error", err).Error("Failed to init retrieve engine during cleanup")
			cleanupErr = errors.Join(cleanupErr, err)
		} else {
			embeddingModel, modelErr := s.modelService.GetEmbeddingModel(ctx, knowledge.EmbeddingModelID)
			if modelErr != nil {
				logger.GetLogger(ctx).WithField("error", modelErr).Error("Failed to get embedding model during cleanup")
				cleanupErr = errors.Join(cleanupErr, modelErr)
			} else {
				if err := retrieveEngine.DeleteByKnowledgeIDList(ctx, []string{knowledge.ID}, embeddingModel.GetDimensions(), knowledge.Type); err != nil {
					logger.GetLogger(ctx).WithField("error", err).Error("Failed to delete manual knowledge index")
					cleanupErr = errors.Join(cleanupErr, err)
				}
			}
		}
	}

	// Collect image URLs before chunks are deleted
	chunkImageInfos, imgErr := s.chunkService.GetRepository().ListImageInfoByKnowledgeIDs(ctx, []string{knowledge.ID})
	if imgErr != nil {
		logger.GetLogger(ctx).WithField("error", imgErr).Error("Failed to collect image URLs for cleanup")
		cleanupErr = errors.Join(cleanupErr, imgErr)
	}
	var imageInfoStrs []string
	for _, ci := range chunkImageInfos {
		imageInfoStrs = append(imageInfoStrs, ci.ImageInfo)
	}
	// Release only what ImageInfo accounts for. This cleanup runs before the
	// knowledge is re-indexed (manual update, reparse, move with reparse), not
	// before it goes away, and the re-claim in triggerManualProcessing can only
	// succeed while the object is alive: DeleteFile marks the resource deleted,
	// and Bind resolves through a state=active lookup, so the handle could never
	// be re-bound. Unioning in catalog bindings here would therefore delete
	// markdown-only images that the new body still references. The paths that
	// actually remove a knowledge entry do union -- see mergeKnowledgeReleaseURLs.
	imageURLs := collectImageURLs(ctx, imageInfoStrs)

	if err := s.removeManualChunks(ctx, kb, knowledge.ID, imageURLs); err != nil {
		logger.GetLogger(ctx).WithField("error", err).Error("Failed to delete manual knowledge chunks")
		cleanupErr = errors.Join(cleanupErr, err)
	} else if len(imageURLs) > 0 && s.db != nil {
		s.retryRetiredFiles(ctx, knowledge.ID)
	}

	if knowledge.StorageSize > 0 {
		knowledge.StorageSize = 0
	}

	return cleanupErr
}

// ProcessKnowledgeListDelete handles Asynq knowledge list delete tasks
func (s *knowledgeService) ProcessKnowledgeListDelete(ctx context.Context, t *asynq.Task) error {
	var payload types.KnowledgeListDeletePayload
	if err := json.Unmarshal(t.Payload(), &payload); err != nil {
		logger.Errorf(ctx, "Failed to unmarshal knowledge list delete payload: %v", err)
		return err
	}
	ctx = payload.Initiator.Apply(ctx)
	if payload.Language != "" {
		ctx = context.WithValue(ctx, types.LanguageContextKey, payload.Language)
	}
	taskID, _ := asynq.GetTaskID(ctx)
	ctx = withKBActivityTask(ctx, taskID, kbActivityTrigger(ctx))

	logger.Infof(ctx, "Processing knowledge list delete task for %d knowledge items", len(payload.KnowledgeIDs))

	ids, err := writeResourceIDs(payload.KnowledgeIDs)
	if err != nil {
		return fmt.Errorf("invalid delete task IDs: %w", asynq.SkipRetry)
	}
	if len(ids) == 0 {
		return nil
	}

	kbID := payload.KnowledgeBaseID
	if kbID == "" {
		rows, err := s.repo.GetKnowledgeBatch(ctx, ids)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			return nil
		}
		for _, row := range rows {
			if row == nil || row.KnowledgeBaseID == "" ||
				(kbID != "" && row.KnowledgeBaseID != kbID) {
				return fmt.Errorf("ambiguous legacy delete scope: %w", asynq.SkipRetry)
			}
			kbID = row.KnowledgeBaseID
		}
	}
	bindings := make(map[string]string, len(ids))
	for _, id := range ids {
		bindings[id] = kbID
	}
	ctx = withKnowledgeCleanup(ctx, bindings)
	if err := s.DeleteKnowledgeList(ctx, ids); err != nil {
		var appErr *apperrors.AppError
		if errors.As(err, &appErr) && (appErr.HTTPCode == 403 || appErr.HTTPCode == 400 || appErr.HTTPCode == 409) {
			return fmt.Errorf("invalid delete task scope: %v: %w", err, asynq.SkipRetry)
		}
		return err
	}

	logger.Infof(ctx, "Successfully deleted %d knowledge items", len(payload.KnowledgeIDs))
	return nil
}
