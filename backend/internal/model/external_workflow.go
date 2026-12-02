package model

import "time"

type AuthoringWorkflow struct {
	ID             string     `gorm:"primaryKey;size:80"`
	UserID         string     `gorm:"size:36;index"`
	GrantID        string     `gorm:"size:80;index"`
	ClientID       string     `gorm:"size:120"`
	Status         string     `gorm:"size:32;index"`
	LeaseOwner     string     `gorm:"size:80"`
	LeaseExpiresAt *time.Time `gorm:"index"`
	CreatedAt      time.Time
	UpdatedAt      time.Time
}
type AuthoringWorkflowItem struct {
	WorkflowID  string `gorm:"primaryKey;size:80"`
	Key         string `gorm:"primaryKey;size:240"`
	NodeID      string `gorm:"size:80"`
	SpecHash    string `gorm:"size:64"`
	CanvasID    string `gorm:"size:80"`
	DependsJSON string `gorm:"type:text"`
	OperationID string `gorm:"size:160"`
	TaskID      string `gorm:"size:80;index"`
	Status      string `gorm:"size:32"`
	Reason      string `gorm:"size:80"`
	CreatedAt   time.Time
	UpdatedAt   time.Time
}
