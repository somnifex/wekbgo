package service

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/hibiken/asynq"
	"github.com/somnifex/wekbgo/internal/application/repository"
	"github.com/somnifex/wekbgo/internal/database"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

type detectionQueue struct {
	mu    sync.Mutex
	calls []detectionPayload
}

func (q *detectionQueue) Enqueue(task *asynq.Task, _ ...asynq.Option) (*asynq.TaskInfo, error) {
	q.mu.Lock()
	defer q.mu.Unlock()
	var p detectionPayload
	if err := json.Unmarshal(task.Payload(), &p); err != nil {
		return nil, err
	}
	q.calls = append(q.calls, p)
	if p.Attempt == 1 {
		return nil, errors.New("delivery failed")
	}
	return &asynq.TaskInfo{}, nil
}

func TestSQLiteDetectionLeaseAndRetry(t *testing.T) {
	db := recoverySQLite(t)
	require.NoError(t, db.Exec(`UPDATE knowledges SET parse_status='completed';
 INSERT INTO knowledge_detection_batches(id,knowledge_base_id,initiator_id,client_id,threshold) VALUES('batch','kb','user','request',80);
 INSERT INTO knowledge_detection_tasks(id,batch_id,knowledge_base_id,knowledge_id,item_key,mode,threshold,file_name,file_type,next_run_at)
 VALUES('task','batch','kb','doc','item','quick',80,'潮汐.txt','txt','2000-01-01 00:00:00')`).Error)
	q := &detectionQueue{}
	s := knowledgeService{db: db, task: q}
	dispatch := func() {
		var wg sync.WaitGroup
		for range 8 {
			wg.Go(func() { s.DispatchDocumentDetections(t.Context()) })
		}
		wg.Wait()
	}
	start := time.Now().UTC()
	dispatch()
	require.Equal(t, []detectionPayload{{ID: "task", Attempt: 1}}, q.calls)
	var retry time.Time
	var status string
	require.NoError(t, db.Raw("SELECT status,next_run_at FROM knowledge_detection_tasks WHERE id='task'").Row().Scan(&status, &retry))
	require.Equal(t, "waiting", status)
	require.False(t, retry.Before(start.Add(10*time.Second)))
	require.False(t, retry.After(time.Now().UTC().Add(10*time.Second)))
	dispatch()
	require.Len(t, q.calls, 1)
	require.NoError(t, db.Exec("UPDATE knowledge_detection_tasks SET next_run_at=?", start.Add(-time.Second)).Error)
	dispatch()
	require.Equal(t, []detectionPayload{{ID: "task", Attempt: 1}, {ID: "task", Attempt: 2}}, q.calls)
	require.NoError(t, db.Exec("UPDATE knowledge_detection_tasks SET status='completed', target_id='target'; UPDATE knowledges SET version_stage=true").Error)
	s.recoverDocumentTasks(t.Context())
	require.NoError(t, db.Raw("SELECT status FROM knowledge_detection_tasks WHERE id='task'").Scan(&status).Error)
	require.Equal(t, "completed", status)
	for _, state := range []string{"processing", "finalizing"} {
		require.NoError(t, db.Exec("UPDATE knowledges SET parse_status=? WHERE id='doc'", state).Error)
		require.NoError(t, db.Exec("UPDATE knowledge_detection_tasks SET status='failed', next_run_at='2000-01-01', updated_at='2000-01-01'").Error)
		s.recoverDocumentTasks(t.Context())
		require.NoError(t, db.Raw("SELECT status FROM knowledge_detection_tasks WHERE id='task'").Scan(&status).Error)
		require.Equal(t, "failed", status)
		var count int64
		require.NoError(t, db.Model(&types.Knowledge{}).Where("id='doc' AND parse_status=?", state).Count(&count).Error)
		require.EqualValues(t, 1, count)
	}
}

func TestSQLiteDocumentNameCandidates(t *testing.T) {
	db := recoverySQLite(t)
	for i := range 132 {
		id, kb, name := fmt.Sprintf("doc-%03d", i), "kb", "无关.txt"
		switch i {
		case 0:
			kb, name = "elsewhere", "潮汐观测Report.txt"
		case 130:
			name = "潮汐观测REPORT.TXT"
		case 131:
			name = "潮汐观测Report-2.txt"
		}
		require.NoError(t, db.Exec(`INSERT INTO knowledges(id,knowledge_base_id,type,title,file_name,source,parse_status,updated_at)
 VALUES(?,?,'file',?,?,'file','completed','2026-01-01 00:00:00')`, id, kb, name, name).Error)
	}
	k := &types.Knowledge{ID: "doc", KnowledgeBaseID: "kb", FileName: "潮汐观测Report.txt"}
	names, _, err := documentCandidates(db, k, []int32{1})
	require.NoError(t, err)
	require.Equal(t, []string{"doc-130", "doc-131"}, names)
	k.FileName = ""
	names, _, err = documentCandidates(db, k, nil)
	require.NoError(t, err)
	require.Empty(t, names)
}

func TestSQLiteDocumentRevisionInputs(t *testing.T) {
	db := recoverySQLite(t)
	k := &types.Knowledge{ID: "doc", KnowledgeBaseID: "kb"}
	revision := func() string {
		t.Helper()
		r, err := documentRevision(db, k)
		require.NoError(t, err)
		return r
	}
	initial := revision()
	for _, stmt := range []string{"UPDATE chunks SET is_enabled=false", "UPDATE chunks SET content_revision=1", "DELETE FROM chunks"} {
		require.NoError(t, db.Exec(stmt).Error)
		next := revision()
		require.NotEqual(t, initial, next)
		initial = next
	}
	k.FileHash = "changed"
	require.NotEqual(t, initial, revision())
}

func TestSQLiteConcurrentChunkSequences(t *testing.T) {
	db := recoverySQLite(t)
	repo := repository.NewChunkRepository(db)
	done := make(chan error, 8)
	for i := range 8 {
		go func() {
			var chunks []*types.Chunk
			for j := range 12 {
				chunks = append(chunks, &types.Chunk{ID: fmt.Sprintf("chunk-%d-%d", i, j), KnowledgeBaseID: "kb", KnowledgeID: "doc", ChunkIndex: i*12 + j + 1, ChunkType: types.ChunkTypeText, Content: "sample", IsEnabled: true})
			}
			done <- repo.CreateChunks(t.Context(), chunks)
		}()
	}
	for range 8 {
		require.NoError(t, <-done)
	}
	var count int
	require.NoError(t, db.Raw("SELECT count(DISTINCT seq_id) FROM chunks").Scan(&count).Error)
	require.Equal(t, 97, count)
	var c types.Chunk
	require.NoError(t, db.Take(&c, "id=?", "chunk-0-0").Error)
	want := c.SeqID
	c.IsEnabled = false
	c.SeqID = 0
	require.NoError(t, repo.UpdateChunk(t.Context(), &c))
	require.NoError(t, db.Take(&c, "id=?", "chunk-0-0").Error)
	require.False(t, c.IsEnabled)
	require.Equal(t, want, c.SeqID)
}

func TestSQLiteConcurrentResourceQuota(t *testing.T) {
	db := recoverySQLite(t)
	require.NoError(t, db.Exec("INSERT INTO system_settings(key,value,value_type,category) VALUES('storage.quota_mb','1','int','storage') ON CONFLICT(key) DO UPDATE SET value='1'").Error)
	results := make(chan error, 2)
	for _, id := range []string{"a", "b"} {
		go func() {
			results <- db.Exec(`INSERT INTO resources(id,handle,storage_backend_id,provider,physical_path,location_hash,size) VALUES(?,?,'local','local',?,?,600000)`, id, id, id, id).Error
		}()
	}
	a, b := <-results, <-results
	if a != nil {
		a, b = b, a
	}
	require.NoError(t, a)
	require.ErrorContains(t, b, "Storage quota exceeded")
	var used int64
	for _, want := range []int64{600000, 0, 0} {
		if want == 0 {
			require.NoError(t, db.Exec("UPDATE resources SET deleted_at=CURRENT_TIMESTAMP").Error)
		}
		require.NoError(t, db.Raw("SELECT object_bytes FROM storage_usage").Scan(&used).Error)
		require.Equal(t, want, used)
	}
}

func TestSQLiteStringArrayColumns(t *testing.T) {
	db := recoverySQLite(t)
	aliases := types.StringArray{"潮位,水位", "Tide", "海岸站"}
	page := types.WikiPage{ID: "alias-test", KnowledgeBaseID: "kb", Slug: "concept/tide", Title: "潮位", Aliases: aliases}
	require.NoError(t, db.Create(&page).Error)
	var saved types.WikiPage
	require.NoError(t, db.First(&saved, "id=?", page.ID).Error)
	require.Equal(t, aliases, saved.Aliases)
	permissions := types.StringArray{"ingest", "retrieve"}
	require.NoError(t, db.Exec("INSERT INTO api_keys(name,key_hash,capabilities) VALUES('permissions','permission-sample',?)", permissions).Error)
	var key types.APIKey
	require.NoError(t, db.First(&key, "key_hash=?", "permission-sample").Error)
	require.Equal(t, permissions, key.Capabilities)
	require.NoError(t, db.Model(&key).Update("capabilities", types.StringArray{}).Error)
	require.NoError(t, db.First(&key, key.ID).Error)
	require.Empty(t, key.Capabilities)
}

func TestSQLiteDetectionOffsetMigration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "offset.db")
	db, closeDB, err := database.OpenSQLite(path, false, true, &gorm.Config{})
	require.NoError(t, err)
	defer closeDB()
	require.NoError(t, db.Exec(`ALTER TABLE wekbgo_schema DROP COLUMN utc_times;
 INSERT INTO knowledge_bases(id,name,embedding_model_id,summary_model_id) VALUES('kb','test','','');
 INSERT INTO knowledges(id,knowledge_base_id,type,title,source,parse_status) VALUES('doc','kb','file','title','file','completed');
 INSERT INTO knowledge_detection_batches(id,knowledge_base_id,initiator_id,client_id,threshold) VALUES('batch','kb','user','request',80)`).Error)
	now := time.Now()
	for _, offset := range []int{-8, 8} {
		// Local clock time sorts in the opposite order to the actual deadlines.
		due := now.Add(-time.Duration(offset) * time.Minute).In(time.FixedZone("", offset*3600))
		id := fmt.Sprint(offset)
		require.NoError(t, db.Exec(`INSERT INTO knowledge_detection_tasks(id,batch_id,knowledge_base_id,knowledge_id,item_key,mode,threshold,file_name,file_type,next_run_at)
 VALUES(?,'batch','kb','doc',?,'quick',80,'sample.txt','txt',?)`, id, id, due.Format(time.RFC3339Nano)).Error)
	}
	require.NoError(t, closeDB())
	reopened, closeAgain, err := database.OpenSQLite(path, false, true, &gorm.Config{})
	require.NoError(t, err)
	defer closeAgain()
	q := &detectionQueue{}
	s := knowledgeService{db: reopened, task: q}
	s.DispatchDocumentDetections(t.Context())
	require.Equal(t, []detectionPayload{{ID: "8", Attempt: 1}}, q.calls)
}
