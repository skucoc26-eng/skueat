package service

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"restaurant-api/internal/config"
)

func TestGetAuthURLCarriesStateAndCallback(t *testing.T) {
	svc := NewAuthService(&config.Config{
		AppDomain:  "https://example.test",
		RestAPIKey: "test+key&x=1",
	})
	authURL, err := url.Parse(svc.GetAuthURL("test-state"))
	if err != nil {
		t.Fatal(err)
	}
	query := authURL.Query()
	if query.Get("state") != "test-state" || query.Get("redirect_uri") != "https://example.test/auth/kakao/callback" || query.Get("client_id") != "test+key&x=1" {
		t.Fatalf("OAuth query missing state, callback, or client ID: %v", query)
	}
}

type kakaoTransport func(*http.Request) (*http.Response, error)

func (f kakaoTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestKakaoRequests(t *testing.T) {
	type requestKey struct{}
	ctx := context.WithValue(t.Context(), requestKey{}, "login")
	svc := NewAuthService(&config.Config{AppDomain: "https://example.test", RestAPIKey: "test-key"}).(*authService)
	body := `{"access_token":"test-token"}`
	svc.httpClient.Transport = kakaoTransport(func(r *http.Request) (*http.Response, error) {
		if r.Context().Value(requestKey{}) != "login" {
			t.Fatal("lost request context")
		}
		switch r.URL.Path {
		case "/oauth/token":
			if r.Method != http.MethodPost || r.PostFormValue("code") != "a+b&c" || r.PostFormValue("redirect_uri") != svc.callback {
				t.Fatal("invalid token form")
			}
		case "/v2/user/me":
			if r.Method != http.MethodGet || r.Header.Get("Authorization") != "Bearer test-token" {
				t.Fatal("invalid user request")
			}
		default:
			t.Fatalf("unexpected path %s", r.URL.Path)
		}
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
	})
	token, err := svc.GetToken(ctx, "a+b&c")
	if err != nil {
		t.Fatal(err)
	}
	body = `{"id":123}`
	user, err := svc.GetUserInfo(ctx, token.AccessToken)
	if err != nil || user.ID != 123 {
		t.Fatalf("user=%v, err=%v", user, err)
	}
	body = "{}"
	if _, err := svc.GetToken(ctx, "a+b&c"); err == nil {
		t.Fatal("accepted missing token")
	}
}
