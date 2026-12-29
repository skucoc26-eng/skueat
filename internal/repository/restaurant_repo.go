package repository

import (
	"gorm.io/gorm"

	"restaurant-api/internal/model"
)

// RestaurantRepository 맛집 데이터 접근 인터페이스
type RestaurantRepository interface {
	FindAll(category, search string) ([]model.Restaurant, error)
	FindByID(id uint) (*model.Restaurant, error)
	FindByIDWithTx(tx *gorm.DB, id uint) (*model.Restaurant, error)
	FindRandom() (*model.Restaurant, error)
	UpdateStatsWithTx(tx *gorm.DB, id uint, avgRating float64, count int) error
}

type restaurantRepository struct {
	db *gorm.DB
}

// NewRestaurantRepository RestaurantRepository 구현체 생성
func NewRestaurantRepository(db *gorm.DB) RestaurantRepository {
	return &restaurantRepository{db: db}
}

func (r *restaurantRepository) FindAll(category, search string) ([]model.Restaurant, error) {
	var list []model.Restaurant
	query := r.db.Model(&model.Restaurant{})

	if category != "" && category != "all" {
		// Accept the previous filter names, including requests from cached pages.
		legacy := category
		switch category {
		case "고기", "고기·구이":
			category, legacy = "고기·구이", "고기"
		case "국수", "면요리":
			category, legacy = "면요리", "국수"
		case "카페", "카페·디저트":
			category, legacy = "카페·디저트", "카페"
		}
		query = query.Where("food IN (?, ?) OR EXISTS (SELECT 1 FROM json_each(restaurants.tags) WHERE value = ?)", category, legacy, category)
	}
	if search != "" {
		keyword := "%" + search + "%"
		query = query.Where("title LIKE ? OR addr LIKE ? OR food LIKE ? OR EXISTS (SELECT 1 FROM json_each(restaurants.tags) WHERE value LIKE ?)", keyword, keyword, keyword, keyword)
	}

	if err := query.Find(&list).Error; err != nil {
		return nil, err
	}
	return list, nil
}

func (r *restaurantRepository) FindByID(id uint) (*model.Restaurant, error) {
	return r.FindByIDWithTx(nil, id)
}

func (r *restaurantRepository) FindByIDWithTx(tx *gorm.DB, id uint) (*model.Restaurant, error) {
	var res model.Restaurant
	db := r.db
	if tx != nil {
		db = tx
	}
	if err := db.First(&res, id).Error; err != nil {
		return nil, err
	}
	return &res, nil
}

func (r *restaurantRepository) FindRandom() (*model.Restaurant, error) {
	var pick model.Restaurant
	if err := r.db.Order("RANDOM()").First(&pick).Error; err != nil {
		return nil, err
	}
	return &pick, nil
}

func (r *restaurantRepository) UpdateStatsWithTx(tx *gorm.DB, id uint, avgRating float64, count int) error {
	db := r.db
	if tx != nil {
		db = tx
	}
	return db.Model(&model.Restaurant{}).Where("id = ?", id).Updates(map[string]any{
		"AvgRating":   avgRating,
		"RatingCount": count,
	}).Error
}
