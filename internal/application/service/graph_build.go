package service

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/somnifex/wekbgo/internal/types"
	"gorm.io/gorm"
)

// A generation and its complete manifest are published with the durable extraction jobs.
func seedGraphBuild(tx *gorm.DB, work []types.TaskPendingOp) error {
	var manifest []map[string]any
	for _, row := range work {
		if row.TaskType != types.TypeChunkExtract {
			continue
		}
		var p types.ExtractChunkPayload
		if e := json.Unmarshal(row.Payload, &p); e != nil {
			return e
		}
		if len(manifest) == 0 {
			if e := tx.Exec("DELETE FROM graph_build_chunks WHERE kb=? AND doc=?", p.KnowledgeBaseID, p.KnowledgeID).Error; e != nil {
				return e
			}
		}
		manifest = append(manifest, map[string]any{"kb": p.KnowledgeBaseID, "doc": p.KnowledgeID, "generation": p.Generation, "chunk_id": p.ChunkID})
	}
	if len(manifest) == 0 {
		return nil
	}
	return tx.Table("graph_build_chunks").CreateInBatches(manifest, 100).Error
}
func finishGraphChunk(db *gorm.DB, ctx context.Context, p types.ExtractChunkPayload) error {
	if db == nil || p.Generation == "" {
		return nil
	}
	return db.WithContext(ctx).Exec("UPDATE graph_build_chunks SET done=true WHERE kb=? AND doc=? AND generation=? AND chunk_id=?", p.KnowledgeBaseID, p.KnowledgeID, p.Generation, p.ChunkID).Error
}
func graphBuild(db *gorm.DB, kb, doc string) (string, error) {
	var row struct{ Generation string }
	err := db.Raw(`SELECT b.generation FROM graph_build_chunks b JOIN knowledges k ON k.id=b.doc AND k.knowledge_base_id=b.kb
 WHERE b.kb=? AND b.doc=? AND k.deleted_at IS NULL AND k.parse_status='completed' AND k.enable_status='enabled' AND NOT k.version_stage
 GROUP BY b.generation HAVING count(*)=sum(CASE WHEN b.done THEN 1 ELSE 0 END)`, kb, doc).Scan(&row).Error
	return row.Generation, err
}
func buildProofs(proofs []string, generation string) []string {
	var out []string
	for _, v := range proofs {
		if proof, ok := strings.CutPrefix(v, generation+"/"); ok && generation != "" {
			out = append(out, proof)
		}
	}
	return out
}
