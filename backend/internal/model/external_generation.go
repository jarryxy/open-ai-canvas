package model

import "time"

type AuthoringGeneration struct {
	ID             string `gorm:"primaryKey;size:80"`
	UserID         string `gorm:"size:80;not null;index"`
	GrantID        string `gorm:"size:80;not null"`
	OperationID    string `gorm:"size:160;not null"`
	CanvasID       string `gorm:"size:80;not null;index"`
	NodeID         string `gorm:"size:80;not null"`
	TaskID         string `gorm:"size:80;not null;uniqueIndex"`
	WritebackState string `gorm:"size:24;not null;index"`
	CreatedAt      time.Time
	UpdatedAt      time.Time
}
