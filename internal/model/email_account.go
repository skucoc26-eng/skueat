package model

import "time"

type EmailAccount struct {
	UserID        uint   `gorm:"primaryKey;autoIncrement:false" json:"-"`
	Email         string `gorm:"uniqueIndex;not null" json:"-"`
	PasswordHash  string `gorm:"not null" json:"-"`
	BirthDate     string `gorm:"not null" json:"-"`
	Department    string `json:"-"`
	StudentNumber string `json:"-"`
}

type EmailChallenge struct {
	Email           string `gorm:"primaryKey" json:"-"`
	Digest          []byte `gorm:"not null" json:"-"`
	IssuedAt        time.Time
	ExpiresAt       time.Time `gorm:"index"`
	Attempts        int
	PendingDelivery bool `gorm:"not null;default:false"`
}
