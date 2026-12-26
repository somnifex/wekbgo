package middleware

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
)

const (
	defaultExternalUserIDHeader    = "X-External-User-ID"
	defaultExternalUserTokenHeader = "X-External-User-Token"
	maxExternalUserIDLen           = 128
	maxExternalUserTokenTTL        = 5 * time.Minute
)

// 无需认证的API列表
var noAuthAPI = map[string][]string{
	"/health":                    {"GET"},
	"/api/v1/auth/register":      {"POST"},
	"/api/v1/auth/login":         {"POST"},
	"/api/v1/auth/auto-setup":    {"POST"},
	"/api/v1/auth/config":        {"GET"},
	"/api/v1/auth/oidc/config":   {"GET"},
	"/api/v1/auth/oidc/url":      {"GET"},
	"/api/v1/auth/oidc/start":    {"GET"},
	"/api/v1/auth/oidc/callback": {"GET"},
	// MCP OAuth provider redirect: the third-party authorization server
	// redirects the browser here without a WeKBGo bearer token. The request
	// is authenticated by the opaque, single-use `state` parameter instead.
	"/api/v1/mcp-oauth/callback": {"GET"},
	"/api/v1/auth/refresh":       {"POST"},
	// IM platforms (Feishu, Slack, etc.) commonly issue a HEAD request
	// before GET to validate Content-Type / Content-Length when rendering
	// image previews — both verbs must be allowed for image links to work.
	"/api/v1/files/presigned": {"GET", "HEAD"},
}

// 检查请求是否在无需认证的API列表中
func isNoAuthAPI(path string, method string) bool {
	for api, methods := range noAuthAPI {
		// 如果以*结尾，按照前缀匹配，否则按照全路径匹配
		if strings.HasSuffix(api, "*") {
			if strings.HasPrefix(path, strings.TrimSuffix(api, "*")) && slices.Contains(methods, method) {
				return true
			}
		} else if path == api && slices.Contains(methods, method) {
			return true
		}
	}
	return false
}
func Auth(userService interfaces.UserService, keys interfaces.APIKeyService, settings interfaces.SystemSettingRepository) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.Method == http.MethodOptions || isNoAuthAPI(c.Request.URL.Path, c.Request.Method) {
			c.Next()
			return
		}
		ctx := c.Request.Context()
		deny := func() {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid or expired credentials"})
		}
		keyValue := c.GetHeader("X-API-Key")
		if token, ok := bearerToken(c); ok {
			if keyValue != "" || c.GetHeader(defaultExternalUserIDHeader) != "" || c.GetHeader(defaultExternalUserTokenHeader) != "" {
				deny()
				return
			}
			u, err := userService.ValidateToken(ctx, token)
			if err != nil || u == nil || !u.IsActive || u.ID == "" {
				deny()
				return
			}
			applyAuthSession(c, authSession{User: u, Principal: types.Principal{Type: types.PrincipalWebUser, ID: u.ID}, SystemAdmin: u.IsSystemAdmin, AuthSource: types.AuthSourceWeb})
		} else {
			if keyValue == "" || keys == nil || c.GetHeader("Authorization") != "" || c.GetHeader(defaultExternalUserIDHeader) != "" {
				deny()
				return
			}
			key, err := keys.AuthenticateAPIKey(ctx, keyValue)
			if err != nil || key == nil || key.ID == 0 || len(key.Capabilities) == 0 {
				deny()
				return
			}
			hasManageIAM := (types.APIKeyScope{Capabilities: key.Capabilities}).HasCapability(types.APIKeyCapabilityManageIAM)
			if !key.IsPlatform() && (key.AuthorizationStatus != types.CredentialRoleBound || (len(key.KnowledgeBaseIDs) == 0 && !hasManageIAM)) {
				deny()
				return
			}
			id := strconv.FormatUint(key.ID, 10)
			holderID := ""
			if key.HolderID != nil {
				holderID = *key.HolderID
			} else if key.HolderUserID != nil {
				holderID = *key.HolderUserID
			}
			scope := types.APIKeyScope{
				KeyID:            key.ID,
				Name:             key.Name,
				ScopeType:        key.ScopeType,
				HolderType:       key.HolderType,
				HolderID:         holderID,
				KnowledgeBaseIDs: key.KnowledgeBaseIDs,
				Capabilities:     key.Capabilities,
				ActionMode:       key.ActionMode,
				AllowedActions:   key.AllowedActions,
			}
			session := authSession{Principal: types.Principal{Type: types.PrincipalApplication, ID: id}, AuthSource: types.AuthSourceApplicationKey, APIKeyScope: &scope}
			if key.IsPlatform() {
				session.Principal.Type = types.PrincipalAPIPlatform
				session.AuthSource = types.AuthSourceAPIPlatformKey
			}
			if signed := c.GetHeader(defaultExternalUserTokenHeader); signed != "" {
				if key.IsPlatform() || settings == nil {
					deny()
					return
				}
				row, err := settings.Get(ctx, types.IdentityMappingKey(key.ID))
				if err != nil || row == nil {
					deny()
					return
				}
				var mapping types.IdentityMapping
				if json.Unmarshal(row.Value, &mapping) != nil {
					deny()
					return
				}
				sub, err := verifyExternalUserJWT(signed, mapping.Secret, id)
				if err != nil || validateExternalUserID(sub) != nil || mapping.Users[sub] == "" {
					deny()
					return
				}
				user, err := userService.GetUserByID(ctx, mapping.Users[sub])
				if err != nil || user == nil || !user.IsActive || user.ID != mapping.Users[sub] {
					deny()
					return
				}
				session.User = user
				session.Extra = map[types.ContextKey]any{types.IdentityMappingVersionKey: row.UpdatedAt.UnixMicro()}
				session.AuthSource = types.AuthSourceAPISignedToken
				session.Principal.ActingVia = "user:" + user.ID
			}
			applyAuthSession(c, session)
		}
		c.Next()
	}
}

func bearerToken(c *gin.Context) (string, bool) {
	authHeader := c.GetHeader("Authorization")
	if authHeader == "" || !strings.HasPrefix(authHeader, "Bearer ") {
		return "", false
	}
	return strings.TrimPrefix(authHeader, "Bearer "), true
}
func verifyExternalUserJWT(tokenString, secret, keyID string) (string, error) {
	tokenString = strings.TrimSpace(tokenString)
	secret = strings.TrimSpace(secret)
	if tokenString == "" {
		return "", errors.New("missing external user token")
	}
	if secret == "" {
		return "", errors.New("external user token secret is not configured")
	}
	claims := jwt.MapClaims{}
	parser := jwt.NewParser(
		jwt.WithAudience("wekbgo:application:"+keyID),
		jwt.WithExpirationRequired(),
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
	)
	token, err := parser.ParseWithClaims(tokenString, claims, func(token *jwt.Token) (interface{}, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return []byte(secret), nil
	})
	if err != nil {
		return "", err
	}
	if token == nil || !token.Valid {
		return "", errors.New("invalid external user token")
	}
	exp, err := claims.GetExpirationTime()
	if err != nil || exp == nil {
		return "", errors.New("missing expiration")
	}
	issued, err := claims.GetIssuedAt()
	if err != nil || issued == nil || issued.Time.After(time.Now()) || !exp.Time.After(issued.Time) || exp.Time.Sub(issued.Time) > maxExternalUserTokenTTL {
		return "", fmt.Errorf("token lifetime exceeds %s", maxExternalUserTokenTTL)
	}
	if nbf, nbfErr := claims.GetNotBefore(); nbfErr == nil && nbf != nil && time.Now().Before(nbf.Time) {
		return "", errors.New("token not yet valid")
	}
	sub, _ := claims["sub"].(string)
	if sub != strings.TrimSpace(sub) || validateExternalUserID(sub) != nil || sub == "" {
		return "", errors.New("missing subject")
	}
	return sub, nil
}

func validateExternalUserID(id string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return errors.New("empty external user id")
	}
	if len(id) > maxExternalUserIDLen {
		return fmt.Errorf("external user id too long (max %d)", maxExternalUserIDLen)
	}
	for _, r := range id {
		if r < 0x20 || r == 0x7f {
			return errors.New("external user id contains invalid characters")
		}
	}
	return nil
}
