package repository

import (
	"errors"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"restaurant-api/internal/model"
)

var ErrRatingConflict = errors.New("이미 등록된 사용자 평점입니다")

// ReviewRepository 리뷰 및 별점 데이터 접근 인터페이스
type ReviewRepository interface {
	FindByRestaurantID(restaurantID, before uint, limit int) ([]model.Rating, error)
	CreateWithTx(tx *gorm.DB, rating *model.Rating) error
}

type reviewRepository struct {
	db *gorm.DB
}

// NewReviewRepository ReviewRepository 구현체 생성
func NewReviewRepository(db *gorm.DB) ReviewRepository {
	return &reviewRepository{db: db}
}

func (r *reviewRepository) FindByRestaurantID(restaurantID, before uint, limit int) ([]model.Rating, error) {
	var reviews []model.Rating
	query := r.db.Where("restaurant_id = ? AND hidden = ?", restaurantID, false)
	if before != 0 {
		query = query.Where("id < ?", before)
	}
	if err := query.Order("id desc").Limit(limit).Find(&reviews).Error; err != nil {
		return nil, err
	}
	return reviews, nil
}

func (r *reviewRepository) CreateWithTx(tx *gorm.DB, rating *model.Rating) error {
	db := r.db
	if tx != nil {
		db = tx
	}
	identity := "kakao_user_id"
	if rating.MemberID != nil {
		identity = "member_id"
	}
	result := db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "restaurant_id"}, {Name: identity}},
		DoNothing: true,
	}).Create(rating)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrRatingConflict
	}
	return nil
}
