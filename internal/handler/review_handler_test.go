package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	"restaurant-api/internal/model"
	"restaurant-api/internal/repository"
	"restaurant-api/internal/service"
)

func TestRateEndpointValidationAndPublicReview(t *testing.T) {
	f := newAdminFixture(t)
	db, router := f.db, f.router
	restaurant := model.Restaurant{Title: "테스트 식당"}
	if err := db.Create(&restaurant).Error; err != nil {
		t.Fatal(err)
	}
	post := func(values url.Values, cookies []*http.Cookie) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/api/rate", strings.NewReader(values.Encode()))
		req.Header.Set("Origin", f.cfg.AppDomain)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		for _, c := range cookies {
			req.AddCookie(c)
		}
		router.ServeHTTP(rec, req)
		return rec
	}
	form := url.Values{"restaurant_id": {"1"}, "score": {"2"}, "comment": {"맛있어요"}}
	if got := post(form, nil); got.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated rate status=%d, want 401", got.Code)
	}
	if w := loginKakaoVisitor(t, f); w.Code != 302 {
		t.Fatalf("Kakao login: %d", w.Code)
	}
	cookies := append([]*http.Cookie(nil), f.cookies...)
	if len(cookies) == 0 {
		t.Fatal("test login did not set session cookie")
	}
	for _, invalid := range []url.Values{
		{"restaurant_id": {"1"}, "score": {"6"}},
		{"restaurant_id": {"1"}, "score": {"2"}, "padding": {strings.Repeat("x", 8192)}},
		{"restaurant_id": {"1"}, "score": {"2"}, "comment": {strings.Repeat("😀", 301)}},
	} {
		if got := post(invalid, cookies); got.Code != http.StatusBadRequest {
			t.Errorf("invalid rate status=%d, want 400", got.Code)
		}
	}
	var count int64
	db.Model(&model.Rating{}).Count(&count)
	if count != 0 {
		t.Fatalf("invalid requests persisted %d ratings, want 0", count)
	}
	form.Set("comment", strings.Repeat("😀", 300))
	if got := post(form, cookies); got.Code != http.StatusOK {
		t.Fatalf("valid rate status=%d, body=%s", got.Code, got.Body.String())
	}
	if got := post(form, cookies); got.Code != http.StatusConflict {
		t.Fatalf("duplicate rate status=%d, want 409", got.Code)
	}
	if w := f.request("POST", "/logout", "", f.cfg.AppDomain); w.Code != 302 {
		t.Fatalf("logout = %d", w.Code)
	}
	if got := post(form, cookies); got.Code != 401 {
		t.Fatalf("revoked session on review = %d", got.Code)
	}
	f.cookies = cookies
	if w := f.request("GET", "/", "", ""); !strings.Contains(w.Body.String(), `data-logged-in="false"`) {
		t.Fatal("home still shows a revoked member")
	}
	if state := refreshVisitorCSRF(t, f); state["logged_in"] != false {
		t.Fatal("revoked login shown as active")
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/reviews?restaurant_id=1", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("reviews status=%d", rec.Code)
	}
	var reviews []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &reviews); err != nil {
		t.Fatal(err)
	}
	if len(reviews) != 1 || reviews[0]["author_name"] != "테*터" {
		t.Fatalf("public reviews=%v, want one masked review", reviews)
	}
	if _, exposed := reviews[0]["user_id"]; exposed {
		t.Fatal("public review contains user_id")
	}
}

func TestReviewCursorSkipsHiddenAndNewerRows(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	conn, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := db.AutoMigrate(&model.Rating{}); err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 13; i++ {
		if err := db.Create(&model.Rating{RestaurantID: 1, Hidden: i == 11, Score: 4}).Error; err != nil {
			t.Fatal(err)
		}
	}
	h := NewReviewHandler(service.NewReviewService(db, repository.NewRestaurantRepository(db), repository.NewReviewRepository(db)))
	router := gin.New()
	router.GET("/api/reviews", h.GetReviews)
	get := func(query string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/reviews?restaurant_id=1"+query, nil))
		return rec
	}
	page := func(query string, wantCursor string, ids ...uint) {
		t.Helper()
		rec := get(query)
		var rows []model.ReviewResponse
		if rec.Code != 200 || rec.Header().Get("X-Next-Cursor") != wantCursor || json.Unmarshal(rec.Body.Bytes(), &rows) != nil || len(rows) != len(ids) {
			t.Fatalf("unexpected review page: %d %v %s", rec.Code, rec.Header(), rec.Body)
		}
		for i, id := range ids {
			if rows[i].ID != id {
				t.Fatalf("row %d: got %d want %d", i, rows[i].ID, id)
			}
		}
	}
	page("", "3", 13, 12, 10, 9, 8, 7, 6, 5, 4, 3)
	if err := db.Create(&model.Rating{RestaurantID: 1, Score: 5}).Error; err != nil {
		t.Fatal(err)
	}
	page("&before=3", "", 2, 1)
	page("&before=1", "")
	for _, invalid := range []string{"", "-1", "0", "x", "9223372036854775808"} {
		if get("&before="+invalid).Code != 400 {
			t.Errorf("accepted before=%q", invalid)
		}
	}
}

func TestPublicWritesRequireSameOrigin(t *testing.T) {
	f := newAdminFixture(t)
	if w := loginKakaoVisitor(t, f); w.Code != 302 {
		t.Fatalf("login = %d", w.Code)
	}
	if w := f.request("POST", "/api/rate", "{}", f.cfg.AppDomain); w.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("JSON rate request = %d", w.Code)
	}
	for _, path := range []string{"/logout", "/api/rate"} {
		for _, origin := range []string{"", "https://other.test", "null"} {
			if w := f.request("POST", path, "", origin); w.Code != http.StatusForbidden {
				t.Errorf("%s with origin %q returned %d", path, origin, w.Code)
			}
		}
	}
	if w := f.request("GET", "/logout", "", ""); w.Code == 302 {
		t.Fatal("GET must not sign out")
	}
	if state := refreshVisitorCSRF(t, f); state["logged_in"] != true {
		t.Fatal("session was changed")
	}
}
