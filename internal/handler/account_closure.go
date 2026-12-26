package handler

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/somnifex/wekbgo/internal/types"
)

func (h *AuthHandler) closureSession(c *gin.Context, body any) string {
	c.Header("Cache-Control", "no-store")
	ctx := c.Request.Context()
	p, ok := types.PrincipalFromContext(ctx)
	parts := strings.Fields(c.GetHeader("Authorization"))
	if !ok || p.Type != types.PrincipalWebUser || p.ActingVia != "" || types.PrincipalAuthSourceFromContext(ctx) != types.AuthSourceWeb || len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		c.AbortWithStatus(401)
		return ""
	}
	session, err := h.userService.GetAccessTokenByValue(ctx, parts[1])
	if err != nil || session == nil || session.UserID != p.ID || session.TokenType != "access_token" || session.IsRevoked {
		c.AbortWithStatus(401)
		return ""
	}
	decoder := json.NewDecoder(http.MaxBytesReader(c.Writer, c.Request.Body, 4096))
	decoder.DisallowUnknownFields()
	if decoder.Decode(body) != nil || decoder.Decode(&struct{}{}) != io.EOF {
		c.AbortWithStatus(400)
		return ""
	}
	return session.ID
}

// VerifyClosure godoc
// @Summary 重新验证本人身份
// @Tags 认证与账号
// @Accept json
// @Param request body object{password=string} true "本地密码或空对象"
// @Success 200 {object} object{proof=string,authorization_url=string}
// @Security Bearer
// @Router /auth/me/close/verify [post]
func (h *AuthHandler) VerifyClosure(c *gin.Context) {
	var body struct {
		Password string `json:"password"`
	}
	session := h.closureSession(c, &body)
	if session == "" {
		return
	}
	challenge, err := h.userService.PrepareClosure(c.Request.Context(), session, body.Password, oidcCallbackURL(c, h.configInfo))
	if err != nil {
		c.AbortWithStatus(401)
		return
	}
	if oidc := challenge.OIDC; oidc != nil {
		setOIDCNonceCookie(c, oidc.Nonce)
		setOIDCPKCECookie(c, oidc.PKCEVerifier)
		c.JSON(200, gin.H{"authorization_url": oidc.AuthorizationURL})
		return
	}
	c.JSON(200, challenge)
}

// CloseAccount godoc
// @Summary 注销本人账号
// @Tags 认证与账号
// @Accept json
// @Param request body object{proof=string,confirm=boolean} true "注销确认"
// @Success 204
// @Failure 409 {object} types.ClosureBlockers
// @Security Bearer
// @Router /auth/me/close [post]
func (h *AuthHandler) CloseAccount(c *gin.Context) {
	var body struct {
		Proof   string `json:"proof"`
		Confirm bool   `json:"confirm"`
	}
	session := h.closureSession(c, &body)
	if session == "" {
		return
	}
	if !body.Confirm {
		c.AbortWithStatus(400)
		return
	}
	err := h.userService.CloseAccount(c.Request.Context(), types.AccountClosure{SessionID: session, Proof: body.Proof})
	var blockers *types.ClosureBlockers
	switch {
	case err == nil:
		c.Status(204)
	case errors.As(err, &blockers):
		c.JSON(409, blockers)
	case errors.Is(err, types.ErrReauthentication):
		c.AbortWithStatus(401)
	default:
		c.AbortWithStatus(500)
	}
}
