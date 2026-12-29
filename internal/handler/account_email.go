package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
)

func resendCodeSender(endpoint, key, from string) func(context.Context, string, string) error {
	if strings.TrimSpace(key) == "" || strings.TrimSpace(from) == "" {
		return nil
	}
	client := &http.Client{Timeout: 8 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return func(ctx context.Context, address, code string) error {
		body, err := json.Marshal(map[string]any{
			"from": from, "to": []string{address},
			"subject": "[스쿠잇] 회원가입 인증 코드",
			"text":    "스쿠잇 회원가입 인증 코드: " + code + "\n10분 동안 유효합니다. 가입을 요청한 적이 없다면 이 메일을 무시하세요.",
		})
		if err != nil {
			return err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+key)
		req.Header.Set("Content-Type", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return errors.New("email delivery declined")
		}
		return nil
	}
}
