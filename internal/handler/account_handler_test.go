package handler

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/http/httptest"
	"net/mail"
	"net/url"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
	"restaurant-api/internal/config"
	"restaurant-api/internal/model"
	"restaurant-api/internal/repository"
	"restaurant-api/internal/service"
)

const accountTestOrigin = "http://example.test"

func newAccountFixture(t *testing.T) (*adminFixture, *AccountHandler) {
	t.Helper()
	t.Chdir("../../cmd")
	gin.SetMode(gin.TestMode)
	db, err := repository.InitDB(filepath.Join(t.TempDir(), "account.sqlite"), nil)
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	t.Cleanup(func() { sqlDB.Close() })
	cfg := &config.Config{AppDomain: accountTestOrigin, SessionSecret: "test signup session key"}
	restaurants := repository.NewRestaurantRepository(db)
	reviews := service.NewReviewService(db, restaurants, repository.NewReviewRepository(db))
	h := NewHandler(cfg, NewPageHandler(cfg), NewRestaurantHandler(service.NewRestaurantService(restaurants)), NewReviewHandler(reviews), NewAuthHandler(&stubAuthService{}, db))
	h.Admin = NewAdminHandler(cfg, db)
	h.Account = NewAccountHandler(cfg, service.NewAccountService(db, cfg.SessionSecret))
	r := gin.New()
	h.SetupRouter(r)
	return &adminFixture{router: r, db: db, cfg: cfg, admin: h.Admin}, h.Account
}

func TestPublicPrivacyPolicy(t *testing.T) {
	f, _ := newAccountFixture(t)
	for _, path := range []string{"/", "/account"} {
		w := f.request(http.MethodGet, path, "", "")
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `href="/privacy"`) {
			t.Errorf("%s missing privacy link (status %d)", path, w.Code)
		}
	}
	w := f.request(http.MethodGet, "/privacy", "", "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "스쿠잇 개인정보처리방침") || !strings.Contains(w.Body.String(), "mailto:skucoc26@gmail.com") {
		t.Errorf("public privacy policy or contact unavailable (status %d)", w.Code)
	}
}

func (f *adminFixture) postAccount(t *testing.T, route string, input any, status int) *httptest.ResponseRecorder {
	t.Helper()
	body, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	w := f.request("POST", "/api/account/"+route, string(body), accountTestOrigin)
	if w.Code != status {
		t.Fatalf("%s: %d want %d; %s", route, w.Code, status, w.Body.String())
	}
	return w
}

func TestEmailAccountLifecycleAndReviewIsolation(t *testing.T) {
	f, h := newAccountFixture(t)
	sent := map[string]string{}
	h.send = func(_ context.Context, email, code string) error { sent[email] = code; return nil }
	email := "d'angelo@example.com"
	info := map[string]any{"email": email}
	input := service.RegistrationInput{Name: "D'Angelo", Email: "D'Angelo@Example.COM", Password: "Abcd1234", BirthDate: "2003-04-05", Department: "컴퓨터공학", StudentNumber: "001"}
	if w := f.request("GET", "/account", "", ""); w.Code != 200 || !strings.Contains(w.Body.String(), "이메일 회원가입") {
		t.Fatal("entry point missing")
	}
	if w := f.request("POST", "/api/account/email-code", `{"email":"d'angelo@example.com"}`, "https://another.example"); w.Code != 403 {
		t.Fatal("foreign origin accepted")
	}
	f.postAccount(t, "register", input, 400)
	f.postAccount(t, "email-code", info, 204)
	f.postAccount(t, "email-code", info, 429)
	if len(sent[email]) != 8 {
		t.Fatal("code was not delivered")
	}
	login := map[string]string{"email": input.Email, "password": input.Password}
	f.postAccount(t, "login", login, 401)
	var challenge model.EmailChallenge
	if err := f.db.First(&challenge, "email = ?", email).Error; err != nil || bytes.Equal(challenge.Digest, []byte(sent[email])) {
		t.Fatal("code not stored as digest")
	}
	input.Code = sent[email]
	f.postAccount(t, "register", input, 201)
	f.postAccount(t, "register", input, 409)
	f.postAccount(t, "email-code", map[string]string{"email": "D'ANGELO@EXAMPLE.COM"}, 409)
	f.postAccount(t, "login", map[string]string{"email": email, "password": "wrongpassword"}, 401)
	f.postAccount(t, "login", login, 204)
	var account model.EmailAccount
	if err := f.db.Where("email = ?", email).First(&account).Error; err != nil || account.PasswordHash == input.Password ||
		bcrypt.CompareHashAndPassword([]byte(account.PasswordHash), []byte(input.Password)) != nil || account.StudentNumber != "001" ||
		account.Department != "컴퓨터공학" || account.BirthDate != "2003-04-05" {
		t.Fatalf("account fields/hash not persisted correctly: %v", err)
	}
	if w := f.request("GET", "/", "", ""); w.Code != 200 || !strings.Contains(w.Body.String(), "D&#39;Angelo") {
		t.Fatal("email user session missing on home")
	}
	if w := f.request("GET", "/admin", "", ""); w.Code != 404 {
		t.Fatal("email registration received admin access")
	}
	if state := refreshVisitorCSRF(t, f); state["logged_in"] != true {
		t.Fatal("email session status missing")
	}
	var restaurant model.Restaurant
	if err := f.db.First(&restaurant).Error; err != nil {
		t.Fatal(err)
	}
	review := func() *httptest.ResponseRecorder {
		form := url.Values{"restaurant_id": {fmt.Sprint(restaurant.ID)}, "score": {"4"}, "comment": {"D'Angelo review"}}
		req := httptest.NewRequest("POST", "/api/rate", strings.NewReader(form.Encode()))
		req.Header.Set("Origin", f.cfg.AppDomain)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		for _, c := range f.cookies {
			req.AddCookie(c)
		}
		w := httptest.NewRecorder()
		f.router.ServeHTTP(w, req)
		return w
	}
	if w := review(); w.Code != 200 {
		t.Fatalf("email review: %d %s", w.Code, w.Body.String())
	}
	if w := review(); w.Code != 409 {
		t.Fatalf("duplicate email review: %d", w.Code)
	}
	var saved model.Rating
	if err := f.db.Where("member_id = ?", account.UserID).First(&saved).Error; err != nil || saved.KakaoUserID != nil || saved.Comment != "D'Angelo review" {
		t.Fatal("email review attribution wrong")
	}
	svc := service.NewManagementService(f.db)
	members, _, err := svc.Users("D'Angelo", 1)
	if err != nil || len(members) != 1 || members[0].ReviewCount != 1 || members[0].LoginMethod != "email" || members[0].Role != "user" {
		t.Fatalf("admin list did not include email user: %+v", members)
	}
	copied := append([]*http.Cookie(nil), f.cookies...)
	if w := f.request("POST", "/logout", "", f.cfg.AppDomain); w.Code != 302 {
		t.Fatal("logout failed")
	}
	f.cookies = copied
	if w := review(); w.Code != 401 {
		t.Fatalf("revoked email session: %d", w.Code)
	}
	second := input
	second.Email = "another@example.com"
	second.Department = ""
	second.StudentNumber = ""
	f.postAccount(t, "email-code", map[string]string{"email": second.Email}, 204)
	second.Code = sent[second.Email]
	f.postAccount(t, "register", second, 201)
	var localUsers int64
	if err := f.db.Model(&model.User{}).Where("kakao_user_id IS NULL").Count(&localUsers).Error; err != nil || localUsers != 2 {
		t.Fatal("local users do not have independent identities")
	}
}

func TestEmailVerificationExpiryGuessLimitsAndDeliveryFailure(t *testing.T) {
	f, h := newAccountFixture(t)
	now := time.Now().UTC()
	h.svc.Now = func() time.Time { return now }
	var delivered string
	req := service.RegistrationInput{Name: "박스쿠", Email: "first@example.com", Password: "Abcd123!", BirthDate: "2000-01-01"}
	f.postAccount(t, "email-code", req, 503)
	h.send = func(_ context.Context, email, code string) error {
		delivered = code
		return fmt.Errorf("mock delivery rejected")
	}
	if retry := f.postAccount(t, "email-code", req, 502).Header().Get("Retry-After"); retry != "60" {
		t.Fatalf("failed delivery retry after %s", retry)
	}
	req.Code = delivered
	f.postAccount(t, "register", req, 400)
	h.send = func(_ context.Context, email, code string) error { delivered = code; return nil }
	now = now.Add(time.Minute)
	f.postAccount(t, "email-code", req, 204)
	req.Code = delivered
	now = now.Add(service.EmailCodeLifetime)
	if w := f.postAccount(t, "register", req, 400); !strings.Contains(w.Body.String(), "만료") {
		t.Fatal("missing expiration feedback")
	}
	f.postAccount(t, "email-code", req, 204)
	wrong := "01234567"
	if delivered == wrong {
		wrong = "76543210"
	}
	req.Code = wrong
	for i := 0; i < 5; i++ {
		w := f.postAccount(t, "register", req, 400)
		if i == 4 && !strings.Contains(w.Body.String(), "5회") {
			t.Fatal("missing retry limit feedback")
		}
	}
	req.Code = delivered
	f.postAccount(t, "register", req, 400)
	now = now.Add(time.Minute)
	f.postAccount(t, "email-code", req, 204)
	req.Code = delivered
	f.postAccount(t, "register", req, 201)
}

func TestSignupWaitsForDelivery(t *testing.T) {
	f, h := newAccountFixture(t)
	req := service.RegistrationInput{Name: "학생", Email: "waiting@example.test", Password: "Abcd1234", BirthDate: "2000-01-01"}
	h.send = func(_ context.Context, email, code string) error {
		req.Code = code
		// The mail service has the code but has not accepted the delivery request yet.
		f.postAccount(t, "register", req, 400)
		f.postAccount(t, "email-code", map[string]string{"email": email}, 429)
		return nil
	}
	f.postAccount(t, "email-code", req, 204)
	f.postAccount(t, "register", req, 201)
}

func TestGmailSignupThroughMailAPI(t *testing.T) {
	f, h := newAccountFixture(t)
	now := time.Now().UTC()
	h.svc.Now = func() time.Time { return now }
	const from = "sender@example.test"
	const address = "student@example.test"
	inbox := make(chan string, 2)
	tokens := 0
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/token" {
			tokens++
			if r.Method != "POST" || r.PostFormValue("grant_type") != "refresh_token" ||
				r.PostFormValue("client_id") != "test-id" || r.PostFormValue("client_secret") != "test-secret" ||
				r.PostFormValue("refresh_token") != "test-refresh" {
				t.Error("invalid OAuth refresh request")
				w.WriteHeader(400)
				return
			}
			fmt.Fprint(w, `{"access_token":"test-access","token_type":"Bearer","expires_in":3600}`)
			return
		}
		var payload struct{ Raw string }
		if r.Method != http.MethodPost || r.URL.Path != "/gmail/v1/users/me/messages/send" || r.Header.Get("Authorization") != "Bearer test-access" ||
			r.Header.Get("Content-Type") != "application/json" || json.NewDecoder(r.Body).Decode(&payload) != nil {
			t.Error("invalid Gmail request")
			w.WriteHeader(400)
			return
		}
		raw, err := base64.RawURLEncoding.DecodeString(payload.Raw)
		if err != nil {
			t.Error(err)
			w.WriteHeader(400)
			return
		}
		msg, err := mail.ReadMessage(bytes.NewReader(raw))
		if err != nil || msg.Header.Get("From") != from || msg.Header.Get("To") != address {
			t.Error("invalid MIME headers")
			w.WriteHeader(400)
			return
		}
		subject, err := new(mime.WordDecoder).DecodeHeader(msg.Header.Get("Subject"))
		if err != nil || subject != "[스쿠잇] 회원가입 인증 코드" {
			t.Error("invalid subject")
		}
		body, err := io.ReadAll(msg.Body)
		code := regexp.MustCompile(`인증 코드: ([0-9]{8})\r\n`).FindSubmatch(body)
		if err != nil || len(code) != 2 || !bytes.Contains(body, []byte("10분")) {
			t.Error("verification code or expiration missing from email")
			w.WriteHeader(400)
			return
		}
		inbox <- string(code[1])
		fmt.Fprint(w, `{"id":"message-id"}`)
	}))
	defer provider.Close()
	cfg := &config.Config{GmailSender: from, GmailClientID: "test-id", GmailClientSecret: "test-secret", GmailRefreshToken: "test-refresh"}
	h.send = gmailCodeSender(cfg, provider.URL+"/token", provider.URL+"/gmail/v1/users/me/messages/send")
	req := service.RegistrationInput{Name: "박스쿠", Email: "Student@Example.test", Password: "Abcd1234", BirthDate: "2000-01-01"}
	f.postAccount(t, "email-code", req, 204)
	req.Code = <-inbox
	other := req
	other.Email = "other@example.test"
	f.postAccount(t, "register", other, 400)
	now = now.Add(59 * time.Second)
	if retry := f.postAccount(t, "email-code", req, 429).Header().Get("Retry-After"); retry != "1" {
		t.Fatalf("remaining cooldown: %s", retry)
	}
	now = now.Add(time.Second)
	f.postAccount(t, "email-code", req, 204)
	f.postAccount(t, "register", req, 400)
	req.Code = <-inbox
	if tokens != 1 {
		t.Fatalf("expected one token refresh for two sends, got %d", tokens)
	}
	body, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	// Two independent browser requests submit the same valid code.
	start := make(chan struct{})
	results := make(chan int, 2)
	for range 2 {
		go func() {
			browser := adminFixture{router: f.router}
			<-start
			results <- browser.request("POST", "/api/account/register", string(body), accountTestOrigin).Code
		}()
	}
	close(start)
	counts := map[int]int{}
	for range 2 {
		counts[<-results]++
	}
	if counts[201] != 1 || counts[409] != 1 {
		t.Fatalf("concurrent signup results: %v", counts)
	}
	for _, check := range []struct {
		table any
		want  int64
	}{
		{&model.EmailChallenge{}, 0}, {&model.EmailAccount{}, 1}, {&model.User{}, 1},
	} {
		var count int64
		if err := f.db.Model(check.table).Count(&count).Error; err != nil || count != check.want {
			t.Fatalf("%T count %d want %d: %v", check.table, count, check.want, err)
		}
	}
	f.postAccount(t, "login", req, 204)
}

func TestGmailDeliveryFailure(t *testing.T) {
	f, h := newAccountFixture(t)
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/token":
			fmt.Fprint(w, `{"access_token":"test-access","expires_in":3600}`)
		case "/revoked":
			w.WriteHeader(400)
			fmt.Fprint(w, `{"error":"invalid_grant"}`)
		case "/denied":
			w.WriteHeader(403)
		case "/empty":
			fmt.Fprint(w, `{}`)
		default:
			t.Error("unexpected Gmail call")
			w.WriteHeader(500)
		}
	}))
	defer provider.Close()
	cfg := &config.Config{GmailSender: "sender@example.test", GmailClientID: "id", GmailClientSecret: "secret", GmailRefreshToken: "refresh"}
	for i, paths := range [][2]string{{"/revoked", "/unexpected"}, {"/token", "/denied"}, {"/token", "/empty"}} {
		h.send = gmailCodeSender(cfg, provider.URL+paths[0], provider.URL+paths[1])
		email := fmt.Sprintf("student%d@example.test", i)
		f.postAccount(t, "email-code", map[string]string{"email": email}, 502)
		var challenge model.EmailChallenge
		if err := f.db.Where("email = ?", email).Take(&challenge).Error; err != nil || !challenge.PendingDelivery {
			t.Fatal("failed delivery must leave the code inactive")
		}
	}
}
