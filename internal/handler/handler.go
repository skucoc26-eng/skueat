package handler

import (
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/gin-contrib/sessions"
	"github.com/gin-contrib/sessions/cookie"
	"github.com/gin-gonic/gin"

	"restaurant-api/internal/config"
	"restaurant-api/internal/model"
	"restaurant-api/internal/service"
)

// Handler 모든 HTTP 서브 핸들러를 집약한 통합 핸들러 구조체
type Handler struct {
	cfg        *config.Config
	Page       *PageHandler
	Restaurant *RestaurantHandler
	Review     *ReviewHandler
	Auth       *AuthHandler
	Admin      *AdminHandler
	Account    *AccountHandler
}

// NewHandler 통합 Handler 생성
func NewHandler(
	cfg *config.Config,
	page *PageHandler,
	rest *RestaurantHandler,
	rev *ReviewHandler,
	auth *AuthHandler,
) *Handler {
	return &Handler{
		cfg:        cfg,
		Page:       page,
		Restaurant: rest,
		Review:     rev,
		Auth:       auth,
	}
}

// SetupRouter 미들웨어, 정적 파일 서빙, 세션 및 라우트를 등록합니다.
func (h *Handler) SetupRouter(r *gin.Engine) {
	// 1. 세션 미들웨어 설정
	store := cookie.NewStore([]byte(h.cfg.SessionSecret))
	store.Options(sessions.Options{
		Path:     "/",
		MaxAge:   config.SessionDuration,
		HttpOnly: true,
		Secure:   h.cfg.IsHTTPS(),
		SameSite: http.SameSiteLaxMode,
	})
	r.Use(sessions.Sessions("mysession", store))

	// 2. 정적 파일 캐시 무효화 헤더 미들웨어
	r.Use(func(c *gin.Context) {
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("X-Frame-Options", "DENY")
		c.Header("Referrer-Policy", "strict-origin-when-cross-origin")
		if strings.HasPrefix(c.Request.URL.Path, "/static/") {
			c.Header("Cache-Control", "no-cache, must-revalidate")
		}
		c.Next()
	})

	// 3. 정적 파일 및 템플릿 로드
	r.Static("/static", "./static")
	r.StaticFile("/privacy", "./static/privacy.html")
	r.LoadHTMLGlob("index.html")

	// 4. 라우트 등록
	r.GET("/", func(c *gin.Context) {
		canManage := false
		if h.Admin != nil {
			actor, _ := h.Admin.access(c)
			canManage = actor != ""
		}
		h.Page.Index(c, canManage, sessionUser(c, h.Auth.users))
	})

	api := r.Group("/api")
	{
		api.GET("/restaurants", h.Restaurant.GetRestaurants)
		api.GET("/restaurants/random", h.Restaurant.GetRandomRestaurant)
		api.GET("/reviews", h.Review.GetReviews)
		api.POST("/rate", h.requireOrigin, func(c *gin.Context) {
			h.Review.AddReview(c, sessionUser(c, h.Auth.users))
		})
	}

	auth := r.Group("")
	{
		auth.GET("/login/kakao", h.Auth.LoginKakao)
		auth.GET("/auth/kakao/callback", h.Auth.AuthKakaoCallback)
		auth.POST("/logout", h.requireOrigin, h.Auth.Logout)
	}
	if h.Admin != nil {
		h.Admin.Register(r)
	}
	if h.Account != nil {
		h.Account.Register(r)
	}
}

// 카카오와 이메일 모두 현재 요청에서 유효한 서버 세션의 회원만 사용합니다.
func sessionUser(c *gin.Context, svc *service.ManagementService) model.User {
	if cached, ok := c.Get("sessionUser"); ok {
		return cached.(model.User)
	}
	token, _ := sessions.Default(c).Get("userToken").(string)
	user := svc.SessionUser(c.Request.Context(), token)
	c.Set("sessionUser", user)
	return user
}

func sessionTokens(s sessions.Session) []string {
	var tokens []string
	for _, key := range []string{"adminToken", "userToken"} {
		if token, ok := s.Get(key).(string); ok && token != "" {
			tokens = append(tokens, token)
		}
	}
	return tokens
}

func sameOrigin(c *gin.Context, domain string) bool {
	expected, err := url.Parse(domain)
	if err != nil || expected.Host == "" || expected.User != nil {
		return false
	}
	origins := c.Request.Header.Values("Origin")
	return len(origins) == 1 && strings.EqualFold(origins[0], expected.Scheme+"://"+expected.Host)
}

func (h *Handler) requireOrigin(c *gin.Context) {
	if !sameOrigin(c, h.cfg.AppDomain) {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "사이트에서 다시 요청해 주세요."})
		return
	}
	c.Next()
}

func clientIP(c *gin.Context) string {
	// Fly 프록시를 거치는 배포에서만 Fly-Client-IP를 사용합니다.
	if os.Getenv("FLY_APP_NAME") != "" {
		if ip := net.ParseIP(c.GetHeader("Fly-Client-IP")); ip != nil {
			return ip.String()
		}
	}
	return c.RemoteIP()
}
