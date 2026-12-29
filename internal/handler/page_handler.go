package handler

import (
	"net/http"

	"github.com/gin-gonic/gin"

	"restaurant-api/internal/config"
	"restaurant-api/internal/model"
)

// PageHandler 메인 SPA HTML 페이지 서빙 핸들러
type PageHandler struct {
	cfg *config.Config
}

// NewPageHandler PageHandler 생성
func NewPageHandler(cfg *config.Config) *PageHandler {
	return &PageHandler{cfg: cfg}
}

// Index 메인 페이지 렌더링 (GET /)
func (h *PageHandler) Index(c *gin.Context, canManage bool, user model.User) {
	c.Header("Cache-Control", "private, no-store")
	c.HTML(http.StatusOK, "index.html", gin.H{
		"ReviewCommentLimit": model.ReviewCommentLimit,
		"CanManage":          canManage,
		"ApiKey":             h.cfg.KakaoAPIKey,
		"IsLoggedIn":         user.ID != 0,
		"UserName":           user.Nickname,
		"AppDomain":          h.cfg.AppDomain,
	})
}
