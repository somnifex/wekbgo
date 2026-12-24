package service

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"github.com/somnifex/wekbgo/internal/application/repository"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

type firstAdminRepo struct {
	interfaces.UserRepository
	count int64
}

func (r firstAdminRepo) ListSystemAdmins(context.Context, int, int) ([]*types.User, int64, error) {
	return nil, r.count, nil
}

func TestBootstrapRegistration(t *testing.T) {
	const email = "first@example.com"
	ctx := context.Background()
	t.Setenv(BootstrapSystemAdminEmailEnv, "")
	require.False(t, shouldPromoteBootstrapSystemAdmin(ctx, firstAdminRepo{}, email))
	t.Setenv(BootstrapSystemAdminEmailEnv, email)
	require.False(t, shouldPromoteBootstrapSystemAdmin(ctx, firstAdminRepo{count: 1}, email))
	require.False(t, shouldPromoteBootstrapSystemAdmin(ctx, firstAdminRepo{}, "First@example.com"))
	require.False(t, shouldPromoteBootstrapSystemAdmin(ctx, firstAdminRepo{}, email+" "))
	require.True(t, shouldPromoteBootstrapSystemAdmin(ctx, firstAdminRepo{}, email))
}

func TestBootstrapConcurrentRegistration(t *testing.T) {
	const email = "first@example.com"
	t.Setenv(BootstrapSystemAdminEmailEnv, email)
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	require.NoError(t, err)
	conn, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	conn.SetMaxOpenConns(1)
	require.NoError(t, db.AutoMigrate(&types.User{}))
	repo := repository.NewUserRepository(db)
	svc := NewUserService(nil, repo, nil, nil)
	candidates := []string{email, email, "First@example.com", "other@example.com"}
	results := make([]error, len(candidates))
	start := make(chan struct{})
	var group sync.WaitGroup
	for i, address := range candidates {
		group.Add(1)
		go func() {
			defer group.Done()
			<-start
			_, results[i] = svc.Register(t.Context(), &types.RegisterRequest{Username: fmt.Sprintf("person%d", i), Email: address, Password: "TestOnly2026!"})
		}()
	}
	close(start)
	group.Wait()
	require.NotEqual(t, results[0] == nil, results[1] == nil, "only one registration of the exact email can succeed")
	require.NoError(t, results[2])
	require.NoError(t, results[3])
	admins, total, err := repo.ListSystemAdmins(t.Context(), 0, 10)
	require.NoError(t, err)
	require.Equal(t, int64(1), total)
	require.Len(t, admins, 1)
	require.Equal(t, email, admins[0].Email)
}
