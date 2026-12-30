package handler

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"mime"
	"net/http"
	"time"

	"golang.org/x/oauth2"
	"restaurant-api/internal/config"
	"restaurant-api/internal/service"
)

func gmailCodeSender(cfg *config.Config, tokenURL, sendURL string) func(context.Context, string, string) error {
	from, valid := service.NormalizeAccountEmail(cfg.GmailSender)
	if !valid || cfg.GmailClientID == "" || cfg.GmailClientSecret == "" || cfg.GmailRefreshToken == "" {
		return nil
	}
	auth := oauth2.Config{
		ClientID: cfg.GmailClientID, ClientSecret: cfg.GmailClientSecret,
		Endpoint: oauth2.Endpoint{TokenURL: tokenURL, AuthStyle: oauth2.AuthStyleInParams},
	}
	// Share the expiring token across requests without retaining a signup request's context.
	ctx := context.WithValue(context.Background(), oauth2.HTTPClient, &http.Client{
		Timeout:       8 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	})
	client := auth.Client(ctx, &oauth2.Token{RefreshToken: cfg.GmailRefreshToken})
	return func(ctx context.Context, address, code string) error {
		to, valid := service.NormalizeAccountEmail(address)
		if !valid {
			return service.ErrEmailDelivery
		}
		message := "From: " + from + "\r\nTo: " + to + "\r\n" +
			"Date: " + time.Now().UTC().Format(time.RFC1123Z) + "\r\n" +
			"Subject: " + mime.BEncoding.Encode("UTF-8", "[스쿠잇] 회원가입 인증 코드") + "\r\n" +
			"MIME-Version: 1.0\r\nContent-Type: text/plain; charset=UTF-8\r\nContent-Transfer-Encoding: 8bit\r\n\r\n" +
			"스쿠잇 회원가입 인증 코드: " + code + "\r\n10분 동안 유효합니다. 가입을 요청한 적이 없다면 이 메일을 무시하세요.\r\n"
		body, err := json.Marshal(map[string]string{"raw": base64.RawURLEncoding.EncodeToString([]byte(message))})
		if err != nil {
			return err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, sendURL, bytes.NewReader(body))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			return service.ErrEmailDelivery
		}
		defer resp.Body.Close()
		var sent struct{ ID string }
		if resp.StatusCode != http.StatusOK || json.NewDecoder(resp.Body).Decode(&sent) != nil || sent.ID == "" {
			return service.ErrEmailDelivery
		}
		return nil
	}
}
