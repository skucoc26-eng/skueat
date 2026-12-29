package repository

import (
	"encoding/json"
	"fmt"
	"log"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"restaurant-api/internal/model"
)

// InitDB SQLite DB 연결 및 테이블 마이그레이션, 초기 시드 데이터를 적재합니다.
func InitDB(dbPath string, bundled []byte) (*gorm.DB, error) {
	db, err := gorm.Open(sqlite.Open(dbPath), &gorm.Config{Logger: logger.New(log.Default(), logger.Config{SlowThreshold: 200 * time.Millisecond, LogLevel: logger.Warn, ParameterizedQueries: true})})
	if err != nil {
		return nil, err
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}
	// SQLite has one writer; sharing one connection prevents deferred transaction upgrade conflicts.
	sqlDB.SetMaxOpenConns(1)

	// 테이블 자동 마이그레이션
	if err := db.AutoMigrate(&model.Restaurant{}, &model.Rating{}, &model.ReviewModeration{}, &model.UsageEvent{}, &model.AdminSession{}, &model.User{}, &model.UserRoleChange{}, &model.AdminTOTPUse{}, &model.EmailAccount{}, &model.EmailChallenge{}); err != nil {
		sqlDB.Close()
		return nil, err
	}

	if err := syncRestaurantCatalog(db, bundled); err != nil {
		sqlDB.Close()
		return nil, err
	}

	return db, nil
}

func parseRestaurantCatalog(data []byte) ([]model.Restaurant, error) {
	var samples []model.Restaurant
	if err := json.Unmarshal(data, &samples); err != nil {
		return nil, err
	}
	if len(samples) == 0 {
		return nil, fmt.Errorf("식당 데이터가 비어 있습니다")
	}
	seen := make(map[string]bool, len(samples))
	for _, sample := range samples {
		id := kakaoPlaceID(sample.URL)
		if id == "" || seen[id] {
			return nil, fmt.Errorf("잘못되었거나 중복된 카카오 장소: %q (%s)", sample.Title, sample.URL)
		}
		seen[id] = true
	}
	return samples, nil
}

func syncRestaurantCatalog(db *gorm.DB, bundled []byte) error {
	data, err := os.ReadFile("restaurants.json")
	var samples []model.Restaurant
	if err == nil {
		samples, err = parseRestaurantCatalog(data)
	}
	if err != nil {
		var count int64
		if dbErr := db.Model(&model.Restaurant{}).Count(&count).Error; dbErr != nil {
			return dbErr
		}
		if count > 0 {
			log.Printf("WARN restaurants.json 로드 실패로 기존 DB를 유지합니다: %v", err)
			return nil
		}
		if len(bundled) == 0 {
			return err
		}
		log.Printf("WARN restaurants.json 로드 실패로 빌드 시 포함한 데이터를 사용합니다: %v", err)
		samples, err = parseRestaurantCatalog(bundled)
		if err != nil {
			return err
		}
	}
	return updateRestaurantCatalog(db, samples)
}

// 기존 식당의 ID와 평점은 유지하고 카카오 장소 ID로 정보를 갱신합니다.
func updateRestaurantCatalog(db *gorm.DB, samples []model.Restaurant) error {
	var inserted, updated int
	err := db.Transaction(func(tx *gorm.DB) error {
		var existing []model.Restaurant
		if err := tx.Select("id", "url").Find(&existing).Error; err != nil {
			return err
		}
		byPlaceID := make(map[string][]model.Restaurant, len(existing))
		for _, restaurant := range existing {
			if id := kakaoPlaceID(restaurant.URL); id != "" {
				byPlaceID[id] = append(byPlaceID[id], restaurant)
			}
		}

		for _, sample := range samples {
			id := kakaoPlaceID(sample.URL)
			matches := byPlaceID[id]
			if len(matches) > 1 {
				log.Printf("WARN Kakao 장소 ID %s가 DB에 중복되어 자동 갱신을 건너뜁니다.", id)
				continue
			}
			if len(matches) == 1 {
				err := tx.Model(&model.Restaurant{}).Where("id = ?", matches[0].ID).
					Select("Title", "Addr", "Food", "Tags", "X", "Y", "URL").Updates(&sample).Error
				if err != nil {
					return err
				}
				updated++
				continue
			}
			restaurant := model.Restaurant{
				Title: sample.Title, Addr: sample.Addr, Food: sample.Food, Tags: sample.Tags,
				X: sample.X, Y: sample.Y, URL: sample.URL,
			}
			if err := tx.Create(&restaurant).Error; err != nil {
				return err
			}
			inserted++
		}
		return nil
	})
	if err == nil {
		log.Printf("식당 데이터 동기화 완료: %d개 추가, %d개 갱신", inserted, updated)
	}
	return err
}

func kakaoPlaceID(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || !strings.EqualFold(parsed.Hostname(), "place.map.kakao.com") {
		return ""
	}
	id := strings.Trim(parsed.Path, "/")
	if id == "" || strings.Contains(id, "/") {
		return ""
	}
	if _, err := strconv.ParseUint(id, 10, 64); err != nil {
		return ""
	}
	return id
}
