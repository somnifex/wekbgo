package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/utils"
	"golang.org/x/crypto/bcrypt"
	"time"
)

func (s *userService) GrantSystemAdmin(ctx context.Context, id string) error {
	return s.userRepo.GrantSystemAdmin(ctx, id)
}

func closureActor(ctx context.Context) (string, error) {
	p, ok := types.PrincipalFromContext(ctx)
	uid, _ := types.UserIDFromContext(ctx)
	_, key := types.APIKeyScopeFromContext(ctx)
	if !ok || key || p.Type != types.PrincipalWebUser || p.ActingVia != "" || uid == "" || uid != p.ID || types.PrincipalAuthSourceFromContext(ctx) != types.AuthSourceWeb {
		return "", types.ErrReauthentication
	}
	return uid, nil
}
func proofDigest(proof string) string {
	d := sha256.Sum256([]byte(proof))
	return hex.EncodeToString(d[:])
}
func (s *userService) issueClosureProof(ctx context.Context, u *types.User, session string) (string, error) {
	proof, err := generateRandomString(32)
	if err != nil {
		return "", err
	}
	if err = s.userRepo.SaveClosureProof(ctx, u, session, proofDigest(proof)); err != nil {
		return "", err
	}
	return proof, nil
}

type closureSessionKey struct{}

func (s *userService) PrepareClosure(ctx context.Context, session, password, callback string) (*types.ClosureChallenge, error) {
	uid, err := closureActor(ctx)
	if err != nil {
		return nil, err
	}
	u, err := s.userRepo.GetUserByID(ctx, uid)
	if err != nil || !u.IsActive {
		return nil, types.ErrReauthentication
	}
	if u.OIDCSubject != "" {
		result, err := s.GetOIDCAuthorizationURL(context.WithValue(ctx, closureSessionKey{}, session), callback)
		if err != nil {
			return nil, err
		}
		return &types.ClosureChallenge{OIDC: result}, nil
	}
	if password == "" || bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)) != nil {
		return nil, types.ErrReauthentication
	}
	proof, err := s.issueClosureProof(ctx, u, session)
	if err != nil {
		return nil, err
	}
	return &types.ClosureChallenge{Proof: proof}, nil
}
func (s *userService) ConfirmOIDCClosure(ctx context.Context, state, code, verifier string) (string, error) {
	payload, err := utils.VerifyOIDCState(state)
	if err != nil || payload.CloseSession == "" {
		return "", types.ErrReauthentication
	}
	token, err := s.GetAccessTokenByID(ctx, payload.CloseSession)
	if err != nil || token.IsRevoked || token.TokenType != "access_token" || !token.ExpiresAt.After(time.Now()) {
		return "", types.ErrReauthentication
	}
	u, err := s.userRepo.GetUserByID(ctx, token.UserID)
	if err != nil || !u.IsActive || u.OIDCSubject == "" {
		return "", types.ErrReauthentication
	}
	cfg, err := s.getOIDCConfig(ctx)
	if err != nil || cfg.IssuerURL != u.OIDCIssuer {
		return "", types.ErrReauthentication
	}
	resp, err := s.exchangeOIDCCode(ctx, cfg, code, payload.RedirectURI, verifier)
	if err != nil {
		return "", err
	}
	claims, err := s.verifyOIDCIDToken(ctx, cfg, resp.IDToken)
	if err != nil || claims["sub"] != u.OIDCSubject || claims["nonce"] != payload.Nonce {
		return "", types.ErrReauthentication
	}
	authTime, ok := claims["auth_time"].(float64)
	if !ok || int64(authTime) < payload.IssuedAt-30 || int64(authTime) > time.Now().Unix()+30 {
		return "", types.ErrReauthentication
	}
	return s.issueClosureProof(ctx, u, payload.CloseSession)
}
func (s *userService) CloseAccount(ctx context.Context, req types.AccountClosure) error {
	uid, err := closureActor(ctx)
	if err != nil || req.Proof == "" {
		return types.ErrReauthentication
	}
	return s.userRepo.CloseAccount(ctx, types.AccountClosure{UserID: uid, SessionID: req.SessionID, Proof: proofDigest(req.Proof)})
}
