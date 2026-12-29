package handler

import (
	"crypto/rand"
	"encoding/hex"
	"log"
	"net/http"
	"time"

	"github.com/gin-contrib/sessions"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"restaurant-api/internal/service"
)

// AuthHandler 카카오 OAuth 및 세션 제어 HTTP 핸들러
type AuthHandler struct {
	svc   service.AuthService
	users *service.ManagementService
}

// NewAuthHandler AuthHandler 생성
func NewAuthHandler(svc service.AuthService, db *gorm.DB) *AuthHandler {
	return &AuthHandler{svc: svc, users: service.NewManagementService(db)}
}

// LoginKakao 카카오 간편 로그인 시작 엔드포인트 (GET /login/kakao)
func (h *AuthHandler) LoginKakao(c *gin.Context) {
	var b [16]byte
	rand.Read(b[:])
	state := hex.EncodeToString(b[:])

	session := sessions.Default(c)
	session.Set("oauth_state", state)
	session.Delete("oauth_next")
	if c.Query("next") == "/admin" {
		session.Set("oauth_next", "/admin")
	}
	if err := session.Save(); err != nil {
		c.Status(500)
		return
	}

	authURL := h.svc.GetAuthURL(state)
	c.Redirect(http.StatusFound, authURL)
}

// AuthKakaoCallback 카카오 인가 코드 수신 및 세션 저장 (GET /auth/kakao/callback)
func (h *AuthHandler) AuthKakaoCallback(c *gin.Context) {
	code := c.Query("code")
	if code == "" {
		c.String(http.StatusBadRequest, "인가 코드가 없습니다.")
		return
	}

	state := c.Query("state")
	session := sessions.Default(c)
	savedState, _ := session.Get("oauth_state").(string)

	// CSRF 방어를 위한 state 일치 검증
	if state == "" || savedState != state {
		c.String(http.StatusBadRequest, "유효하지 않거나 만료된 요청입니다 (CSRF 검증 실패).")
		return
	}
	session.Delete("oauth_state")
	next, _ := session.Get("oauth_next").(string)
	session.Delete("oauth_next")

	ctx := c.Request.Context()
	tokenRes, err := h.svc.GetToken(ctx, code)
	if err != nil {
		log.Printf("ERROR 카카오 토큰 발급 실패: %v", err)
		c.String(http.StatusInternalServerError, "토큰 발급 실패")
		return
	}

	userInfo, err := h.svc.GetUserInfo(ctx, tokenRes.AccessToken)
	if err != nil {
		log.Printf("ERROR 카카오 사용자 정보 조회 실패: %v", err)
		c.String(http.StatusInternalServerError, "사용자 정보 조회 실패")
		return
	}

	if userInfo.ID <= 0 {
		c.String(http.StatusBadGateway, "유효하지 않은 카카오 사용자 정보입니다.")
		return
	}
	nickname := userInfo.Properties.Nickname
	if nickname == "" {
		nickname = userInfo.KakaoAccount.Profile.Nickname
	}
	token := randomToken()
	_, err = h.users.LoginUser(userInfo.ID, nickname, token, time.Now(), sessionTokens(session)...)
	if err != nil {
		log.Printf("ERROR 사용자 저장 실패: %v", err)
		c.String(http.StatusInternalServerError, "사용자 정보를 저장하지 못했습니다.")
		return
	}
	session.Clear()
	session.Set("userToken", token)
	session.Set("adminCSRF", randomToken())
	if err := session.Save(); err != nil {
		log.Printf("ERROR 세션 저장 실패: %v", err)
		c.String(http.StatusInternalServerError, "세션 저장 실패")
		return
	}

	if next == "/admin" {
		c.Redirect(http.StatusFound, "/admin")
		return
	}
	c.Redirect(http.StatusFound, "/")
}

// Logout 세션 파기 및 로그아웃 (POST /logout)
func (h *AuthHandler) Logout(c *gin.Context) {
	session := sessions.Default(c)
	if err := h.users.RevokeSessions(c.Request.Context(), sessionTokens(session)); err != nil {
		c.Status(http.StatusInternalServerError)
		return
	}
	session.Clear()
	if err := session.Save(); err != nil {
		c.Status(500)
		return
	}
	c.Redirect(http.StatusFound, "/")
}
