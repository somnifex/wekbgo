package handler

import (
	stderrors "errors"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/somnifex/wekbgo/internal/application/service"
	apperrors "github.com/somnifex/wekbgo/internal/errors"
	"github.com/somnifex/wekbgo/internal/logger"
	"github.com/somnifex/wekbgo/internal/types"
	"github.com/somnifex/wekbgo/internal/types/interfaces"
)

type UserResourceFavoriteHandler struct {
	service interfaces.UserResourceFavoriteService
}

func NewUserResourceFavoriteHandler(svc interfaces.UserResourceFavoriteService) *UserResourceFavoriteHandler {
	return &UserResourceFavoriteHandler{service: svc}
}

func favoriteContext(c *gin.Context) (string, bool) {
	uidVal, ok := c.Get(types.UserIDContextKey.String())
	if !ok {
		c.Error(apperrors.NewUnauthorizedError("user ID not found"))
		return "", false
	}
	userID, _ := uidVal.(string)
	if userID == "" {
		c.Error(apperrors.NewUnauthorizedError("user ID not found"))
		return "", false
	}

	return userID, true
}

// ListFavorites godoc
// @Summary 列出我的收藏
// @Tags 收藏
// @Description  Lists this user's starred resources for a given type
// @Param        type  query     string  true  "Resource type (kb | agent)"
// @Success      200   {object}  handler.DataResponse{data=[]types.UserResourceFavorite}
// @Security Bearer
// @Router       /user/favorites [get]
func (h *UserResourceFavoriteHandler) ListFavorites(c *gin.Context) {
	ctx := c.Request.Context()
	userID, ok := favoriteContext(c)
	if !ok {
		return
	}
	resourceType := c.Query("type")

	list, err := h.service.List(ctx, userID, resourceType)
	if err != nil {
		if stderrors.Is(err, service.ErrFavoriteInvalidType) {
			c.Error(apperrors.NewBadRequestError(err.Error()))
			return
		}
		logger.ErrorWithFields(ctx, err, nil)
		c.Error(apperrors.NewInternalServerError(err.Error()))
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "data": list})
}

// AddFavoriteRequest is the body for POST /user/favorites — kept symmetric
// with the DELETE path parameters so the frontend can build a single API
// helper that switches verb on toggle.
type AddFavoriteRequest struct {
	ResourceType string `json:"type"`
	ResourceID   string `json:"id"`
}

// AddFavorite godoc
// @Summary 收藏资源
// @Tags 收藏
// @Param        body  body      AddFavoriteRequest  true  "Type + id"
// @Success      200   {object}  handler.SuccessResponse
// @Security Bearer
// @Failure      404   {object}  handler.ErrorResponse "知识库不存在或不可见"
// @Router       /user/favorites [post]
func (h *UserResourceFavoriteHandler) AddFavorite(c *gin.Context) {
	ctx := c.Request.Context()
	userID, ok := favoriteContext(c)
	if !ok {
		return
	}
	var req AddFavoriteRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.Error(apperrors.NewBadRequestError("invalid request body").WithDetails(err.Error()))
		return
	}
	if err := h.service.Add(ctx, userID, req.ResourceType, req.ResourceID); err != nil {
		if stderrors.Is(err, service.ErrFavoriteKBUnavailable) {
			c.Error(apperrors.NewNotFoundError(err.Error()))
			return
		}
		if stderrors.Is(err, service.ErrFavoriteInvalidType) || stderrors.Is(err, service.ErrFavoriteEmptyID) {
			c.Error(apperrors.NewBadRequestError(err.Error()))
			return
		}
		logger.ErrorWithFields(ctx, err, nil)
		c.Error(apperrors.NewInternalServerError(err.Error()))
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true})
}

// RemoveFavorite godoc
// @Summary 取消收藏
// @Tags 收藏
// @Param        type  path      string  true  "Resource type"
// @Param        id    path      string  true  "Resource id"
// @Success      200   {object}  handler.SuccessResponse
// @Security Bearer
// @Router       /user/favorites/{type}/{id} [delete]
func (h *UserResourceFavoriteHandler) RemoveFavorite(c *gin.Context) {
	ctx := c.Request.Context()
	userID, ok := favoriteContext(c)
	if !ok {
		return
	}
	resourceType := c.Param("type")
	resourceID := c.Param("id")

	if err := h.service.Remove(ctx, userID, resourceType, resourceID); err != nil {
		if stderrors.Is(err, service.ErrFavoriteInvalidType) || stderrors.Is(err, service.ErrFavoriteEmptyID) {
			c.Error(apperrors.NewBadRequestError(err.Error()))
			return
		}
		logger.ErrorWithFields(ctx, err, nil)
		c.Error(apperrors.NewInternalServerError(err.Error()))
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true})
}
