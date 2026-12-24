package main

import (
	"context"
	"testing"

	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
	"github.com/stretchr/testify/require"
	"go.uber.org/dig"
)

type startupAdminService struct {
	interfaces.UserService
	user           *types.User
	count          int64
	checks, grants int
}

func (s *startupAdminService) GetUserByEmail(_ context.Context, email string) (*types.User, error) {
	if s.user.Email == email {
		return s.user, nil
	}
	return nil, nil
}
func (s *startupAdminService) ListSystemAdmins(context.Context, int, int) ([]*types.User, int64, error) {
	s.checks++
	return nil, s.count, nil
}
func (s *startupAdminService) GrantSystemAdmin(_ context.Context, id string) error {
	s.grants++
	s.count++
	s.user.IsSystemAdmin = true
	return nil
}
func TestStartupAdminBootstrap(t *testing.T) {
	const email = "owner@example.com"
	for _, tt := range []struct {
		name, configured string
		count            int64
		grants           int
	}{
		{"unset", "", 0, 0},
		{"different account", "missing@example.com", 0, 0},
		{"first admin", email, 0, 1},
		{"another admin exists", email, 1, 0},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv(bootstrapEnvVar, tt.configured)
			svc := &startupAdminService{user: &types.User{ID: "owner", Email: email}, count: tt.count}
			container := dig.New()
			require.NoError(t, container.Provide(func() interfaces.UserService { return svc }))
			runStartupBootstrap(container)
			runStartupBootstrap(container)
			require.Equal(t, tt.grants, svc.grants)
			if tt.configured == "" {
				require.Equal(t, 2, svc.checks)
			}
		})
	}
}
