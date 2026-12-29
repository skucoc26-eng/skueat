package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"restaurant-api/internal/config"
	"restaurant-api/internal/model"
)

// AuthService 카카오 소셜 인증 비즈니스 로직 인터페이스
type AuthService interface {
	GetAuthURL(state string) string
	GetToken(ctx context.Context, code string) (*model.KakaoTokenResponse, error)
	GetUserInfo(ctx context.Context, token string) (*model.KakaoUserResponse, error)
}

type authService struct {
	clientID   string
	callback   string
	httpClient *http.Client
}

// NewAuthService AuthService 구현체 생성
func NewAuthService(cfg *config.Config) AuthService {
	return &authService{
		clientID: cfg.RestAPIKey,
		callback: cfg.AppDomain + "/auth/kakao/callback",
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
}

func (s *authService) GetAuthURL(state string) string {
	params := url.Values{
		"client_id":     {s.clientID},
		"redirect_uri":  {s.callback},
		"response_type": {"code"},
	}
	if state != "" {
		params.Set("state", state)
	}
	return "https://kauth.kakao.com/oauth/authorize?" + params.Encode()
}

func (s *authService) GetToken(ctx context.Context, code string) (*model.KakaoTokenResponse, error) {
	params := url.Values{
		"grant_type":   {"authorization_code"},
		"client_id":    {s.clientID},
		"redirect_uri": {s.callback},
		"code":         {code},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://kauth.kakao.com/oauth/token", strings.NewReader(params.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	var tokenRes model.KakaoTokenResponse
	if err := s.doJSON(req, &tokenRes); err != nil {
		return nil, err
	}
	if tokenRes.AccessToken == "" {
		return nil, fmt.Errorf("missing Kakao access token")
	}
	return &tokenRes, nil
}

func (s *authService) GetUserInfo(ctx context.Context, token string) (*model.KakaoUserResponse, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://kapi.kakao.com/v2/user/me", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	var userRes model.KakaoUserResponse
	if err := s.doJSON(req, &userRes); err != nil {
		return nil, err
	}
	return &userRes, nil
}

func (s *authService) doJSON(req *http.Request, out any) error {
	resp, err := s.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("kakao %s returned status %d", req.URL.Path, resp.StatusCode)
	}

	return json.NewDecoder(resp.Body).Decode(out)
}
