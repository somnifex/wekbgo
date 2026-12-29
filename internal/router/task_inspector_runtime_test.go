package router

import (
	"strconv"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/stretchr/testify/require"
)

func TestRuntimeQueueSuccessfulExecutionsWithoutRetention(t *testing.T) {
	r := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: r.Addr()})
	defer client.Close()
	_, err := r.SAdd("asynq:queues", types.QueueGraph)
	require.NoError(t, err)
	require.NoError(t, r.Set("asynq:{graph}:processed", "39721"))
	require.NoError(t, r.Set("asynq:{graph}:failed", "2442"))
	inspector := NewAsynqTaskInspector(NewAsynqInspector(client), client)
	stats, supported, err := inspector.QueueStats(t.Context())
	require.NoError(t, err)
	require.True(t, supported)
	for _, stat := range stats {
		if stat.Name == types.QueueGraph {
			require.Equal(t, 37279, stat.SucceededTotal)
			require.Zero(t, stat.Completed)
			return
		}
	}
	t.Fatal("missing graph queue")
}

func TestRetryArchivedRuntimeTasksEntireQueue(t *testing.T) {
	r := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: r.Addr()})
	defer client.Close()
	inspector := &asynqTaskInspector{inspector: NewAsynqInspector(client), redis: client}
	_, err := r.SAdd("asynq:queues", types.QueueGraph, types.QueueWiki)
	require.NoError(t, err)
	const prefix = "asynq:{graph}:"
	const count = 254
	for i := range count {
		id := strconv.Itoa(i)
		_, err := r.ZAdd(prefix+"archived", float64(i), id)
		require.NoError(t, err)
		r.HSet(prefix+"t:"+id, "state", "archived")
	}
	_, err = r.Lpush(prefix+"pending", "existing")
	require.NoError(t, err)
	for _, key := range []string{prefix + "retry", prefix + "scheduled", "asynq:{wiki}:archived"} {
		_, err := r.ZAdd(key, 1, "untouched")
		require.NoError(t, err)
	}
	for _, expected := range []int{count, 0} {
		moved, supported, err := inspector.RetryArchivedRuntimeTasks(t.Context(), types.QueueGraph)
		require.NoError(t, err)
		require.True(t, supported)
		require.Equal(t, expected, moved)
	}
	require.False(t, r.Exists(prefix+"archived"))
	pending, err := r.List(prefix + "pending")
	require.NoError(t, err)
	require.Len(t, pending, count+1)
	require.Equal(t, "existing", pending[count])
	for i := range count {
		require.Equal(t, "pending", r.HGet(prefix+"t:"+strconv.Itoa(i), "state"))
	}
	for _, key := range []string{prefix + "retry", prefix + "scheduled", "asynq:{wiki}:archived"} {
		ids, err := r.ZMembers(key)
		require.NoError(t, err)
		require.Equal(t, []string{"untouched"}, ids)
	}
}
