package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"restaurant-api/internal/model"
	"restaurant-api/internal/repository"
)

func TestAccessLogOmitsQuery(t *testing.T) {
	var logs bytes.Buffer
	original, errors := gin.DefaultWriter, gin.DefaultErrorWriter
	gin.DefaultWriter, gin.DefaultErrorWriter = &logs, &logs
	t.Cleanup(func() { gin.DefaultWriter, gin.DefaultErrorWriter = original, errors })
	router := newRouter()
	router.GET("/auth/kakao/callback", func(c *gin.Context) { panic("private") })
	req := httptest.NewRequest(http.MethodGet, "/auth/kakao/callback?code=secret&state=private", nil)
	req.Header.Set("Cookie", "mysession=secret")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != 500 {
		t.Fatalf("recovery returned %d", rec.Code)
	}
	if !strings.Contains(logs.String(), "GET /auth/kakao/callback ") || strings.Contains(logs.String(), "secret") || strings.Contains(logs.String(), "private") {
		t.Fatalf("unexpected access log: %q", logs.String())
	}
}

func TestCatalogFallbackOnlySeedsEmptyDatabase(t *testing.T) {
	t.Chdir(t.TempDir())
	db, err := repository.InitDB(":memory:", bundledCatalog)
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer sqlDB.Close()
	var expected []model.Restaurant
	if err := json.Unmarshal(bundledCatalog, &expected); err != nil {
		t.Fatal(err)
	}
	var count int64
	if err := db.Model(&model.Restaurant{}).Count(&count).Error; err != nil || count == 0 || count != int64(len(expected)) {
		t.Fatalf("embedded catalog: count=%d want %d err=%v", count, len(expected), err)
	}
}
