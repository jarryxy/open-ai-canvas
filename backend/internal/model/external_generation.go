package model

import "time"

// AuthoringQuote contains only credential-free inputs and pricing fingerprints.
type AuthoringQuote struct {
	ID                 string    `gorm:"primaryKey;size:80"`
	UserID             string    `gorm:"size:80;not null;index"`
	GrantID            string    `gorm:"size:80;not null"`
	CanvasID           string    `gorm:"size:80;not null;index"`
	NodeID             string    `gorm:"size:80;not null"`
	RequestJSON        string    `gorm:"type:text;not null"`
	SourceHash         string    `gorm:"size:64;not null"`
	PriceHash          string    `gorm:"size:64;not null"`
	AmountMicrocredits int64     `gorm:"not null"`
	TaskID             string    `gorm:"size:80"`
	ExpiresAt          time.Time `gorm:"not null;index"`
	CreatedAt          time.Time
}

type AuthoringGeneration struct {
	ID             string `gorm:"primaryKey;size:80"`
	UserID         string `gorm:"size:80;not null;index"`
	GrantID        string `gorm:"size:80;not null"`
	QuoteID        string `gorm:"size:80;not null;uniqueIndex"`
	OperationID    string `gorm:"size:160;not null"`
	CanvasID       string `gorm:"size:80;not null;index"`
	NodeID         string `gorm:"size:80;not null"`
	TaskID         string `gorm:"size:80;not null;uniqueIndex"`
	WritebackState string `gorm:"size:24;not null;index"`
	CreatedAt      time.Time
	UpdatedAt      time.Time
}
