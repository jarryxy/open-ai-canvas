package model

import "time"

// AuthoringOperation retains request identity even after the client loses its response.
type AuthoringOperation struct {
	UserID      string    `gorm:"primaryKey;size:36" json:"-"`
	ID          string    `gorm:"primaryKey;size:160" json:"operationId"`
	GrantID     string    `gorm:"size:80;index" json:"-"`
	ClientID    string    `gorm:"size:120" json:"clientId"`
	CanvasID    string    `gorm:"size:80;index" json:"canvasId,omitempty"`
	Kind        string    `gorm:"size:64" json:"kind"`
	RequestHash string    `gorm:"size:64" json:"requestHash"`
	Status      string    `gorm:"size:24" json:"status"`
	ReceiptJSON string    `gorm:"type:text" json:"-"`
	CreatedAt   time.Time `gorm:"index" json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type CanvasObjectKey struct {
	UserID          string `gorm:"primaryKey;size:36"`
	CanvasID        string `gorm:"primaryKey;size:80"`
	Key             string `gorm:"primaryKey;size:240"`
	ObjectID        string `gorm:"size:160;index"`
	ObjectType      string `gorm:"size:32"`
	BindingRevision int64
	DeletedAt       *time.Time
}

type ExternalUploadSession struct {
	ID             string `gorm:"primaryKey;size:80"`
	UserID         string `gorm:"index;size:36;uniqueIndex:idx_external_upload_operation,priority:1"`
	OperationID    string `gorm:"size:160;uniqueIndex:idx_external_upload_operation,priority:2"`
	GrantID        string `gorm:"size:80"`
	CanvasID       string `gorm:"size:80"`
	RequestHash    string `gorm:"size:64"`
	FileName       string `gorm:"size:255"`
	Kind           string `gorm:"size:24"`
	Size           int64
	SHA256         string `gorm:"size:64"`
	ChunkSize      int64
	ChunkCount     int
	ResourceID     string `gorm:"size:80"`
	SpoolCleanedAt *time.Time
	ExpiresAt      time.Time `gorm:"index"`
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

type ExternalUploadChunk struct {
	UploadID  string `gorm:"primaryKey;size:80"`
	Index     int    `gorm:"primaryKey"`
	SHA256    string `gorm:"size:64"`
	Size      int64
	CreatedAt time.Time
}
