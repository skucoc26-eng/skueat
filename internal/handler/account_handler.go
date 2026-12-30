package handler

import (
	"context"
	_ "embed"
	"errors"
	"mime"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"

	"restaurant-api/internal/config"
	"restaurant-api/internal/service"
)

//go:embed account.html
var accountHTML string

type AccountHandler struct {
	cfg      *config.Config
	svc      *service.AccountService
	send     func(context.Context, string, string) error
	mu       sync.Mutex
	requests map[string]loginFailures
}

func NewAccountHandler(cfg *config.Config, svc *service.AccountService) *AccountHandler {
	return &AccountHandler{
		cfg: cfg, svc: svc,
		send:     gmailCodeSender(cfg, "https://oauth2.googleapis.com/token", "https://gmail.googleapis.com/gmail/v1/users/me/messages/send"),
		requests: make(map[string]loginFailures),
	}
}

func (h *AccountHandler) Register(r *gin.Engine) {
	r.GET("/account", func(c *gin.Context) {
		adminPageHeaders(c)
		c.Data(http.StatusOK, "text/html; charset=utf-8", []byte(accountHTML))
	})
	api := r.Group("/api/account", h.sameOriginJSON)
	api.POST("/email-code", h.emailCode)
	api.POST("/register", h.register)
	api.POST("/login", h.login)
}

func (h *AccountHandler) sameOriginJSON(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if !sameOrigin(c, h.cfg.AppDomain) {
		c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "사이트에서 다시 요청해 주세요."})
		return
	}
	media, _, _ := mime.ParseMediaType(c.ContentType())
	if media != "application/json" {
		c.AbortWithStatusJSON(http.StatusUnsupportedMediaType, gin.H{"error": "지원하지 않는 요청 형식입니다."})
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
	c.Next()
}

func accountError(c *gin.Context, status int, field, message string) {
	if field == "" {
		c.JSON(status, gin.H{"error": message})
		return
	}
	c.JSON(status, gin.H{"fields": gin.H{field: message}})
}

func (h *AccountHandler) allow(c *gin.Context, operation string, ipLimit, totalLimit int, now time.Time) bool {
	ip := clientIP(c)
	key, global := operation+":ip:"+ip, operation+":all"
	h.mu.Lock()
	defer h.mu.Unlock()
	// shortcut: counters are local to one server; share them before adding instances.
	for k, entry := range h.requests {
		if now.Sub(entry.since) >= time.Minute {
			delete(h.requests, k)
		}
	}
	if len(h.requests) >= 4094 || h.requests[key].count >= ipLimit || h.requests[global].count >= totalLimit {
		c.Header("Retry-After", "60")
		accountError(c, http.StatusTooManyRequests, "", "요청이 너무 많습니다. 잠시 후 다시 시도해 주세요.")
		return false
	}
	for _, k := range []string{key, global} {
		entry := h.requests[k]
		if entry.count == 0 {
			entry.since = now
		}
		entry.count++
		h.requests[k] = entry
	}
	return true
}

func (h *AccountHandler) emailCode(c *gin.Context) {
	if h.send == nil {
		accountError(c, http.StatusServiceUnavailable, "", "이메일 발송 설정이 필요합니다. 현재 카카오 로그인은 이용할 수 있습니다.")
		return
	}
	var input struct {
		Email string `json:"email"`
	}
	if c.ShouldBindJSON(&input) != nil {
		accountError(c, http.StatusBadRequest, "email", "이메일 주소를 확인해 주세요.")
		return
	}
	email, valid := service.NormalizeAccountEmail(input.Email)
	if !valid {
		accountError(c, http.StatusBadRequest, "email", "올바른 이메일 주소를 입력해 주세요.")
		return
	}
	now := h.svc.Now().UTC()
	if !h.allow(c, "send", 5, 40, now) {
		return
	}
	retryAt, err := h.svc.SendCode(c.Request.Context(), email, h.send)
	switch {
	case errors.Is(err, service.ErrEmailTaken):
		accountError(c, http.StatusConflict, "email", "이미 가입된 이메일입니다.")
	case errors.Is(err, service.ErrEmailCooldown):
		h.emailRetryAfter(c, retryAt)
		accountError(c, http.StatusTooManyRequests, "code", "잠시 후 인증 코드를 다시 요청해 주세요.")
	case errors.Is(err, service.ErrEmailDelivery):
		h.emailRetryAfter(c, retryAt)
		accountError(c, http.StatusBadGateway, "code", "이메일을 보내지 못했습니다. 잠시 후 다시 요청해 주세요.")
	case errors.Is(err, service.ErrEmailChanged):
		accountError(c, http.StatusServiceUnavailable, "code", "인증 요청이 변경되었거나 저장되지 않았습니다. 최신 코드를 확인해 주세요.")
	case err != nil:
		accountError(c, http.StatusInternalServerError, "", "인증 요청을 저장하지 못했습니다.")
	default:
		c.Status(http.StatusNoContent)
	}
}

func (h *AccountHandler) emailRetryAfter(c *gin.Context, retryAt time.Time) {
	remaining := retryAt.Sub(h.svc.Now())
	seconds := max(0, int((remaining+time.Second-1)/time.Second))
	c.Header("Retry-After", strconv.Itoa(seconds))
}

func (h *AccountHandler) register(c *gin.Context) {
	var input service.RegistrationInput
	if c.ShouldBindJSON(&input) != nil {
		accountError(c, http.StatusBadRequest, "", "가입 입력 형식을 확인해 주세요.")
		return
	}
	now := h.svc.Now().UTC()
	if fields := input.Validate(now); len(fields) != 0 {
		c.JSON(http.StatusBadRequest, gin.H{"fields": fields})
		return
	}
	if !h.allow(c, "register", 20, 120, now) {
		return
	}
	codeError, err := h.svc.Register(c.Request.Context(), input)
	switch {
	case errors.Is(err, service.ErrEmailTaken):
		accountError(c, http.StatusConflict, "email", "이미 가입된 이메일입니다.")
	case err != nil:
		accountError(c, http.StatusInternalServerError, "", "가입 정보를 저장하지 못했습니다.")
	case codeError != "":
		accountError(c, http.StatusBadRequest, "code", codeError)
	default:
		c.Status(http.StatusCreated)
	}
}

func (h *AccountHandler) login(c *gin.Context) {
	var input struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if c.ShouldBindJSON(&input) != nil {
		accountError(c, http.StatusBadRequest, "", "로그인 입력 형식을 확인해 주세요.")
		return
	}
	email, valid := service.NormalizeAccountEmail(input.Email)
	if !valid {
		accountError(c, http.StatusBadRequest, "email", "올바른 이메일 주소를 입력해 주세요.")
		return
	}
	if len(input.Password) == 0 || len(input.Password) > 72 {
		accountError(c, http.StatusBadRequest, "password", "비밀번호를 확인해 주세요.")
		return
	}
	now := h.svc.Now().UTC()
	if !h.allow(c, "login", 10, 90, now) {
		return
	}
	s := sessions.Default(c)
	token := randomToken()
	err := h.svc.Login(c.Request.Context(), email, input.Password, token, sessionTokens(s)...)
	switch {
	case errors.Is(err, service.ErrInvalidCredentials):
		accountError(c, http.StatusUnauthorized, "", "이메일 또는 비밀번호가 올바르지 않습니다.")
		return
	case errors.Is(err, service.ErrAccountLookup):
		accountError(c, http.StatusInternalServerError, "", "로그인 정보를 확인하지 못했습니다.")
		return
	case err != nil:
		accountError(c, http.StatusInternalServerError, "", "로그인 세션을 저장하지 못했습니다.")
		return
	}
	s.Clear()
	s.Set("userToken", token)
	if err := s.Save(); err != nil {
		accountError(c, http.StatusInternalServerError, "", "로그인 세션을 저장하지 못했습니다.")
		return
	}
	c.Status(http.StatusNoContent)
}
