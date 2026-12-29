package repository

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"restaurant-api/internal/model"
)

func TestUserMigrationPreservesOwnerSessionsAndExistingData(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")
	db, err := gorm.Open(sqlite.Open(path), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.Restaurant{}, &model.Rating{}); err != nil {
		t.Fatal(err)
	}
	restaurant := model.Restaurant{Title: "기존 식당", RatingCount: 1, AvgRating: 3}
	if err := db.Create(&restaurant).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.Rating{RestaurantID: restaurant.ID, Score: 3, Comment: "기존 리뷰"}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Exec("CREATE TABLE admin_sessions (token TEXT PRIMARY KEY, expires_at DATETIME)").Error; err != nil {
		t.Fatal(err)
	}
	expiry := time.Now().UTC().Add(time.Hour).Truncate(time.Second)
	if err := db.Exec("INSERT INTO admin_sessions (token,expires_at) VALUES (?,?)", "existing-owner", expiry).Error; err != nil {
		t.Fatal(err)
	}
	old, _ := db.DB()
	old.Close()
	db, err = InitDB(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, _ := db.DB()
	defer sqlDB.Close()
	var session model.AdminSession
	if err := db.First(&session, "token = ?", "existing-owner").Error; err != nil || session.UserID != 0 || !session.ExpiresAt.Equal(expiry) {
		t.Fatalf("owner session changed: %+v %v", session, err)
	}
	var rating model.Rating
	if err := db.First(&rating).Error; err != nil || rating.Comment != "기존 리뷰" || rating.Score != 3 {
		t.Fatal("legacy review changed")
	}
	var current model.Restaurant
	if err := db.First(&current).Error; err != nil || current.ID != restaurant.ID || current.RatingCount != 1 || current.AvgRating != 3 {
		t.Fatal("legacy restaurant changed")
	}
	for _, table := range []any{&model.User{}, &model.UserRoleChange{}} {
		if !db.Migrator().HasTable(table) {
			t.Fatal("user table missing")
		}
	}
	var count int64
	db.Model(&model.User{}).Count(&count)
	if count != 0 {
		t.Fatal("legacy login dates were invented")
	}
}

func TestEmailAccountMigrationPreservesExistingKakaoMember(t *testing.T) {
	t.Chdir("../../cmd")
	path := filepath.Join(t.TempDir(), "legacy-members.db")
	db, err := gorm.Open(sqlite.Open(path), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		"CREATE TABLE users (id INTEGER PRIMARY KEY AUTOINCREMENT, kakao_user_id INTEGER NOT NULL, nickname TEXT NOT NULL, role TEXT NOT NULL DEFAULT 'user', created_at DATETIME, last_login_at DATETIME)",
		"CREATE UNIQUE INDEX idx_users_kakao_user_id ON users(kakao_user_id)",
		"INSERT INTO users (id, kakao_user_id, nickname, role) VALUES (7, 1234, 'legacy', 'operator')",
	} {
		if err := db.Exec(stmt).Error; err != nil {
			t.Fatal(err)
		}
	}
	before, _ := db.DB()
	before.Close()
	db, err = InitDB(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	after, _ := db.DB()
	defer after.Close()
	var prior model.User
	if err := db.First(&prior, 7).Error; err != nil || prior.Role != "operator" || prior.KakaoUserID != 1234 {
		t.Fatalf("legacy account changed: %+v, %v", prior, err)
	}
	for _, nickname := range []string{"신규 이메일 1", "신규 이메일 2"} {
		user := model.User{Nickname: nickname}
		if err := db.Create(&user).Error; err != nil {
			t.Fatalf("existing DB cannot accept email account: %v", err)
		}
	}
	var count int64
	if err := db.Model(&model.User{}).Where("kakao_user_id IS NULL").Count(&count).Error; err != nil || count != 2 {
		t.Fatalf("nullable Kakao IDs: %d %v", count, err)
	}
}
