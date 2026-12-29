package handler

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"

	"restaurant-api/internal/model"
	"restaurant-api/internal/service"
)

// ReviewHandler 리뷰 및 평점 관련 HTTP 핸들러
type ReviewHandler struct {
	svc service.ReviewService
}

// NewReviewHandler ReviewHandler 생성
func NewReviewHandler(svc service.ReviewService) *ReviewHandler {
	return &ReviewHandler{svc: svc}
}

// AddReview 별점 평가 및 한 줄 평 등록 API (POST /api/rate)
func (h *ReviewHandler) AddReview(c *gin.Context, user model.User) {
	if user.ID == 0 {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "로그인이 필요하거나 세션이 만료되었습니다."})
		return
	}

	if c.ContentType() != "application/x-www-form-urlencoded" {
		c.JSON(http.StatusUnsupportedMediaType, gin.H{"error": "지원하지 않는 요청 형식입니다."})
		return
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 8192)
	var req model.RateRequest
	if err := c.ShouldBindWith(&req, binding.FormPost); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "입력 형식이 올바르지 않습니다. (별점 1~5점 필수)"})
		return
	}

	var newAvg float64
	var err error
	if user.KakaoUserID == 0 {
		_, newAvg, err = h.svc.AddEmailReview(req, user.ID, user.Nickname)
	} else {
		_, newAvg, err = h.svc.AddReview(req, user.KakaoUserID, user.Nickname)
	}
	if err != nil {
		if errors.Is(err, service.ErrRestaurantNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "식당을 찾을 수 없습니다."})
			return
		}
		if errors.Is(err, service.ErrReviewTooLong) {
			c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("한 줄 평은 %d자까지 입력할 수 있습니다.", model.ReviewCommentLimit)})
			return
		}
		if errors.Is(err, service.ErrInvalidScore) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "별점은 1점에서 5점 사이여야 합니다."})
			return
		}
		if errors.Is(err, service.ErrAlreadyReviewed) {
			c.JSON(http.StatusConflict, gin.H{"error": "이미 평가한 식당입니다."})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "평가를 저장하는 도중 오류가 발생했습니다."})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "평가가 완료되었습니다.",
		"new_avg": newAvg,
	})
}

// GetReviews 특정 식당의 리뷰 목록 조회 API (GET /api/reviews)
func (h *ReviewHandler) GetReviews(c *gin.Context) {
	resIDStr := c.Query("restaurant_id")
	if resIDStr == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "restaurant_id가 필요합니다."})
		return
	}

	resID, err := strconv.ParseUint(resIDStr, 10, 32)
	if err != nil || resID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "유효하지 않은 restaurant_id입니다."})
		return
	}

	var before uint64
	if value, found := c.GetQuery("before"); found {
		before, err = strconv.ParseUint(value, 10, 63)
		if err != nil || before == 0 || uint64(uint(before)) != before {
			c.JSON(http.StatusBadRequest, gin.H{"error": "유효하지 않은 리뷰 위치입니다."})
			return
		}
	}
	reviews, next, err := h.svc.GetReviews(uint(resID), uint(before))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "리뷰를 불러올 수 없습니다."})
		return
	}

	if next != 0 {
		c.Header("X-Next-Cursor", strconv.FormatUint(uint64(next), 10))
	}
	c.JSON(http.StatusOK, reviews)
}
