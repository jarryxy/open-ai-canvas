package model

import "time"

// ExternalAuthChallenge never stores the device secret or browser CSRF secret.
type ExternalAuthChallenge struct {
	ID           string `gorm:"primaryKey;size:64"`
	DeviceHash   string `gorm:"uniqueIndex;size:64"`
	UserCode     string `gorm:"uniqueIndex;size:16"`
	ClientID     string `gorm:"size:80"`
	DeviceLabel  string `gorm:"size:160"`
	ScopesJSON   string
	SelectorJSON string
	Status       string    `gorm:"size:20"`
	UserID       string    `gorm:"size:36"`
	GrantID      string    `gorm:"size:64"`
	ExchangeID   string    `gorm:"size:80"`
	ExpiresAt    time.Time `gorm:"index"`
	LastPolledAt *time.Time
	CreatedAt    time.Time
}

type ExternalClientGrant struct {
	ID           string     `json:"id" gorm:"primaryKey;size:64"`
	UserID       string     `json:"-" gorm:"index;size:36"`
	ClientID     string     `json:"clientId" gorm:"size:80"`
	DeviceLabel  string     `json:"deviceLabel" gorm:"size:160"`
	ScopesJSON   string     `json:"-"`
	SelectorJSON string     `json:"-"`
	ExpiresAt    time.Time  `json:"expiresAt" gorm:"index"`
	LastUsedAt   *time.Time `json:"lastUsedAt"`
	RevokedAt    *time.Time `json:"revokedAt"`
	CreatedAt    time.Time  `json:"createdAt"`
}

type ExternalClientToken struct {
	Hash      string    `gorm:"primaryKey;size:64"`
	GrantID   string    `gorm:"index;size:64"`
	Kind      string    `gorm:"size:12"`
	UsedBy    string    `gorm:"size:80"`
	ExpiresAt time.Time `gorm:"index"`
	CreatedAt time.Time
}

// Short-lived encrypted receipts recover a lost exchange/refresh response.
type ExternalAuthExchange struct {
	ID         string `gorm:"primaryKey;size:64"`
	GrantID    string `gorm:"index;size:64"`
	Ciphertext string
	ExpiresAt  time.Time `gorm:"index"`
}
