package stream

import (
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/stretchr/testify/require"
)

func TestStreamManagerMatchesQueueMode(t *testing.T) {
	server := miniredis.RunT(t)
	for _, key := range []string{"REDIS_USERNAME", "REDIS_PASSWORD", "REDIS_USE_TLS", "REDIS_DB"} {
		t.Setenv(key, "")
	}
	for _, mode := range []string{TypeMemory, TypeRedis} {
		for _, explicit := range []string{"", TypeMemory, TypeRedis, "other"} {
			t.Run(mode+"/"+explicit, func(t *testing.T) {
				addr := ""
				if mode == TypeRedis {
					addr = server.Addr()
				}
				t.Setenv("REDIS_ADDR", addr)
				t.Setenv("STREAM_MANAGER_TYPE", explicit)
				manager, err := NewStreamManager()
				if explicit != "" && explicit != mode {
					require.ErrorContains(t, err, "STREAM_MANAGER_TYPE")
					require.Nil(t, manager)
					return
				}
				require.NoError(t, err)
				if mode == TypeRedis {
					require.IsType(t, &RedisStreamManager{}, manager)
					require.NoError(t, manager.(*RedisStreamManager).Close())
				} else {
					require.IsType(t, &MemoryStreamManager{}, manager)
				}
			})
		}
	}
}
