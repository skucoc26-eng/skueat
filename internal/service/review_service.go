package service

import (
	"errors"
	"strings"
	"unicode/utf8"

	"gorm.io/gorm"

	"restaurant-api/internal/model"
	"restaurant-api/internal/repository"
	"restaurant-api/internal/utils"
)

var (
	ErrRestaurantNotFound = errors.New("식당을 찾을 수 없습니다")
	ErrReviewTooLong      = errors.New("한 줄 평이 너무 깁니다")
	ErrInvalidScore       = errors.New("별점은 1점에서 5점 사이여야 합니다")
	ErrAlreadyReviewed    = errors.New("이미 평가한 식당입니다")
	ErrInvalidUserID      = errors.New("유효하지 않은 사용자 ID입니다")
)

// ReviewService 리뷰 및 평점 비즈니스 로직 인터페이스
type ReviewService interface {
	AddReview(req model.RateRequest, userID int64, userName string) (*model.Rating, float64, error)
	AddEmailReview(req model.RateRequest, memberID uint, userName string) (*model.Rating, float64, error)
	GetReviews(restaurantID, before uint) ([]model.ReviewResponse, uint, error)
}

type reviewService struct {
	db             *gorm.DB
	restaurantRepo repository.RestaurantRepository
	reviewRepo     repository.ReviewRepository
}

// NewReviewService ReviewService 구현체 생성
func NewReviewService(db *gorm.DB, restRepo repository.RestaurantRepository, revRepo repository.ReviewRepository) ReviewService {
	return &reviewService{
		db:             db,
		restaurantRepo: restRepo,
		reviewRepo:     revRepo,
	}
}

// AddReview 트랜잭션을 통해 리뷰 등록 및 식당 통계(평균 평점, 참여 수)를 원자적으로 갱신
func (s *reviewService) AddReview(req model.RateRequest, userID int64, userName string) (*model.Rating, float64, error) {
	if userID <= 0 {
		return nil, 0, ErrInvalidUserID
	}
	return s.addReview(req, userName, &userID, nil)
}

func (s *reviewService) AddEmailReview(req model.RateRequest, memberID uint, userName string) (*model.Rating, float64, error) {
	if memberID == 0 {
		return nil, 0, ErrInvalidUserID
	}
	return s.addReview(req, userName, nil, &memberID)
}

func (s *reviewService) addReview(req model.RateRequest, userName string, kakaoID *int64, memberID *uint) (*model.Rating, float64, error) {
	if req.Score < 1 || req.Score > 5 {
		return nil, 0, ErrInvalidScore
	}

	if utf8.RuneCountInString(req.Comment) > model.ReviewCommentLimit {
		return nil, 0, ErrReviewTooLong
	}

	rating := model.Rating{
		RestaurantID: req.RestaurantID,
		KakaoUserID:  kakaoID,
		MemberID:     memberID,
		UserID:       userName,
		AuthorName:   DetermineAuthorName(req.AuthorType, req.CustomName, userName),
		Score:        req.Score,
		Comment:      req.Comment,
	}
	var newAvg float64
	err := s.db.Transaction(func(tx *gorm.DB) error {
		res, err := s.restaurantRepo.FindByIDWithTx(tx, req.RestaurantID)
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return ErrRestaurantNotFound
			}
			return err
		}

		if err := s.reviewRepo.CreateWithTx(tx, &rating); err != nil {
			if errors.Is(err, repository.ErrRatingConflict) {
				return ErrAlreadyReviewed
			}
			return err
		}

		var newCount int
		newAvg, newCount = CalculateNewRating(res.AvgRating, res.RatingCount, req.Score)
		return s.restaurantRepo.UpdateStatsWithTx(tx, req.RestaurantID, newAvg, newCount)
	})

	if err != nil {
		return nil, 0, err
	}

	return &rating, newAvg, nil
}

// GetReviews 식당의 리뷰 목록 조회 (개인정보를 완전히 차단한 ReviewResponse DTO 반환)
func (s *reviewService) GetReviews(restaurantID, before uint) ([]model.ReviewResponse, uint, error) {
	const pageSize = 10
	reviews, err := s.reviewRepo.FindByRestaurantID(restaurantID, before, pageSize+1)
	if err != nil {
		return nil, 0, err
	}
	var next uint
	if len(reviews) > pageSize {
		reviews = reviews[:pageSize]
		next = reviews[pageSize-1].ID
	}

	resList := make([]model.ReviewResponse, len(reviews))
	for i, r := range reviews {
		author := r.AuthorName
		if author == "" {
			author = utils.MaskName(r.UserID)
		}
		resList[i] = model.ReviewResponse{
			ID:           r.ID,
			RestaurantID: r.RestaurantID,
			AuthorName:   author,
			Score:        r.Score,
			Comment:      r.Comment,
			CreatedAt:    r.CreatedAt,
		}
	}

	return resList, next, nil
}

// DetermineAuthorName 옵션에 따른 표시 닉네임 결정
func DetermineAuthorName(authorType, customName, userName string) string {
	switch authorType {
	case "anon":
		return "익명"
	case "custom":
		if name := []rune(strings.TrimSpace(customName)); len(name) > 0 {
			return string(name[:min(len(name), 10)])
		}
	case "real":
		return userName
	}
	return utils.MaskName(userName)
}

// CalculateNewRating 기존 평균과 신규 점수로 새 평균 평점 및 총 개수 계산
func CalculateNewRating(currentAvg float64, currentCount, newScore int) (float64, int) {
	newCount := currentCount + 1
	newAvg := (currentAvg*float64(currentCount) + float64(newScore)) / float64(newCount)
	return newAvg, newCount
}
