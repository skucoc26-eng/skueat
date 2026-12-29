package service

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"math/big"
	"time"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"restaurant-api/internal/model"
)

const (
	EmailCodeLifetime   = 10 * time.Minute
	emailResendInterval = time.Minute
	emailCodeAttempts   = 5
)

type AccountService struct {
	db        *gorm.DB
	secret    []byte
	dummyHash []byte
	Now       func() time.Time
}

func NewAccountService(db *gorm.DB, secret string) *AccountService {
	dummy, err := bcrypt.GenerateFromPassword([]byte("missing-account"), bcrypt.DefaultCost)
	if err != nil {
		panic(err)
	}
	return &AccountService{db: db, secret: []byte(secret), dummyHash: dummy, Now: time.Now}
}

func (s *AccountService) codeDigest(email, code string) []byte {
	mac := hmac.New(sha256.New, s.secret)
	mac.Write([]byte("email-signup\x00" + email + "\x00" + code))
	return mac.Sum(nil)
}

var (
	ErrEmailTaken         = errors.New("email already registered")
	ErrEmailCooldown      = errors.New("email resend cooldown")
	ErrEmailDelivery      = errors.New("email delivery failed")
	ErrEmailChanged       = errors.New("email challenge changed")
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrAccountLookup      = errors.New("account lookup failed")
)

func (s *AccountService) SendCode(ctx context.Context, email string, send func(context.Context, string, string) error) (time.Time, error) {
	now := s.Now().UTC()
	var code string
	var row model.EmailChallenge
	retryAt := now.Add(emailResendInterval)
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var existing int64
		if err := tx.Model(&model.EmailAccount{}).Where("email = ?", email).Count(&existing).Error; err != nil {
			return err
		}
		if existing != 0 {
			return ErrEmailTaken
		}
		if err := tx.Where("expires_at <= ?", now).Delete(&model.EmailChallenge{}).Error; err != nil {
			return err
		}
		var previous model.EmailChallenge
		err := tx.Where("email = ?", email).Take(&previous).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		if err == nil && now.Before(previous.IssuedAt.Add(emailResendInterval)) {
			retryAt = previous.IssuedAt.Add(emailResendInterval)
			return ErrEmailCooldown
		}
		row = model.EmailChallenge{Email: email, IssuedAt: now, ExpiresAt: now.Add(EmailCodeLifetime), PendingDelivery: true}
		for {
			random, err := rand.Int(rand.Reader, big.NewInt(100000000))
			if err != nil {
				return err
			}
			code = fmt.Sprintf("%08d", random.Int64())
			row.Digest = s.codeDigest(email, code)
			if !hmac.Equal(previous.Digest, row.Digest) {
				break
			}
		}
		return tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "email"}},
			DoUpdates: clause.AssignmentColumns([]string{"digest", "issued_at", "expires_at", "attempts", "pending_delivery"}),
		}).Create(&row).Error
	})
	if err != nil {
		return retryAt, err
	}
	if send(ctx, email, code) != nil {
		return retryAt, ErrEmailDelivery
	}
	sent := s.db.WithContext(ctx).Model(&model.EmailChallenge{}).
		Where("email = ? AND issued_at = ? AND digest = ? AND pending_delivery = ?", email, row.IssuedAt, row.Digest, true).
		Update("pending_delivery", false)
	if sent.Error != nil || sent.RowsAffected != 1 {
		return retryAt, ErrEmailChanged
	}
	return retryAt, nil
}

func (s *AccountService) Register(ctx context.Context, input RegistrationInput) (string, error) {
	now := s.Now().UTC()
	var codeError string
	const exhausted = "코드를 5회 잘못 입력했습니다. 새 코드를 받아 주세요."
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var existing int64
		if err := tx.Model(&model.EmailAccount{}).Where("email = ?", input.Email).Count(&existing).Error; err != nil {
			return err
		}
		if existing != 0 {
			return ErrEmailTaken
		}
		var challenge model.EmailChallenge
		found := tx.Where("email = ?", input.Email).Find(&challenge)
		if found.Error != nil {
			return found.Error
		}
		switch {
		case found.RowsAffected == 0 || challenge.PendingDelivery:
			codeError = "이 주소로 인증 코드를 받은 뒤 입력해 주세요."
			return nil
		case !s.Now().Before(challenge.ExpiresAt):
			codeError = "인증 코드가 만료됐습니다. 새 코드를 받아 주세요."
			return nil
		case challenge.Attempts >= emailCodeAttempts:
			codeError = exhausted
			return nil
		}
		if !hmac.Equal(challenge.Digest, s.codeDigest(input.Email, input.Code)) {
			codeError = "인증 코드가 일치하지 않습니다. 최신 메일의 코드를 확인해 주세요."
			if challenge.Attempts+1 == emailCodeAttempts {
				codeError = exhausted
			}
			return tx.Model(&challenge).UpdateColumn("attempts", gorm.Expr("attempts + ?", 1)).Error
		}
		hash, errHash := bcrypt.GenerateFromPassword([]byte(input.Password), bcrypt.DefaultCost)
		if errHash != nil {
			return errHash
		}
		user := model.User{Nickname: input.Name, Role: "user", CreatedAt: now}
		if err := tx.Create(&user).Error; err != nil {
			return err
		}
		account := model.EmailAccount{UserID: user.ID, Email: input.Email, PasswordHash: string(hash), BirthDate: input.BirthDate,
			Department: input.Department, StudentNumber: input.StudentNumber}
		created := tx.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "email"}}, DoNothing: true}).Create(&account)
		if created.Error != nil {
			return created.Error
		}
		if created.RowsAffected != 1 {
			return ErrEmailTaken
		}
		return tx.Delete(&challenge).Error
	})
	return codeError, err
}

func (s *AccountService) Login(ctx context.Context, email, password, token string, oldTokens ...string) error {
	now := s.Now().UTC()
	var account model.EmailAccount
	if err := s.db.WithContext(ctx).Where("email = ?", email).Find(&account).Error; err != nil {
		return ErrAccountLookup
	}
	hash := s.dummyHash
	if account.UserID != 0 {
		hash = []byte(account.PasswordHash)
	}
	if bcrypt.CompareHashAndPassword(hash, []byte(password)) != nil || account.UserID == 0 {
		return ErrInvalidCredentials
	}
	return s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		updated := tx.Model(&model.User{}).Where("id = ?", account.UserID).Update("last_login_at", now)
		if updated.Error != nil {
			return updated.Error
		}
		if updated.RowsAffected != 1 {
			return gorm.ErrRecordNotFound
		}
		return replaceMemberSession(tx, account.UserID, token, now, oldTokens)
	})
}
