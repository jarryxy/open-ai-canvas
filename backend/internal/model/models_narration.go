package model

import (
	"time"
	"yingce/backend/internal/production"
)

type NarrationSkillRef struct {
	SkillID   string `json:"skillId"`
	SkillName string `json:"skillName,omitempty"`
	Path      string `json:"path,omitempty"`
}

type NarrationModelChoice struct {
	LogicalModelID string         `json:"logicalModelId,omitempty"`
	Provider       string         `json:"provider,omitempty"`
	Model          string         `json:"model,omitempty"`
	Label          string         `json:"label,omitempty"`
	Config         map[string]any `json:"config,omitempty"`
}

type NarrationSettings struct {
	SoundMode       string                          `json:"soundMode,omitempty"`
	Storyboard      *NarrationStoryboard            `json:"storyboard,omitempty"`
	WorldNotes      string                          `json:"worldNotes,omitempty"`
	StoryboardRules string                          `json:"storyboardRules,omitempty"`
	VideoContinuity string                          `json:"videoContinuity,omitempty"`
	VideoResolution string                          `json:"videoResolution,omitempty"`
	ReferenceLimit  int                             `json:"referenceLimit,omitempty"`
	Skills          map[string]*NarrationSkillRef   `json:"skills,omitempty"`
	TextThinking    map[string]string               `json:"textThinking,omitempty"`
	Assets          production.AssetSettings        `json:"assets"`
	Models          map[string]NarrationModelChoice `json:"models"`
	Concurrency     int                             `json:"concurrency"`
}

type NarrationStoryboard struct {
	GenerationStrategy string `json:"generationStrategy,omitempty"`
	SegmentMode        string `json:"segmentMode"`
	SegmentSeconds     int    `json:"segmentSeconds"`
	SegmentMinSeconds  int    `json:"segmentMinSeconds"`
	SegmentMaxSeconds  int    `json:"segmentMaxSeconds"`
	Pacing             string `json:"pacing"`
	Performance        int    `json:"performance"`
	CameraMotion       int    `json:"cameraMotion"`
	Transition         string `json:"transition"`
	TransitionMs       int    `json:"transitionMs"`
}

type NarrationProject struct {
	AssetsJSON  string            `json:"-" gorm:"type:text"`
	ID          string            `json:"id" gorm:"primaryKey;size:36"`
	UserID      string            `json:"-" gorm:"index;size:36;not null"`
	Name        string            `json:"name" gorm:"size:160;not null"`
	Style       string            `json:"style" gorm:"type:text"`
	AspectRatio string            `json:"aspectRatio" gorm:"size:16"`
	Revision    int64             `json:"revision" gorm:"not null;default:1"`
	Status      string            `json:"status" gorm:"size:24;not null;default:idle;index"`
	Settings    NarrationSettings `json:"settings" gorm:"serializer:json;type:text"`
	CanvasID    string            `json:"canvasId,omitempty" gorm:"size:36"`
	LeaseOwner  string            `json:"-" gorm:"size:36"`
	LeaseUntil  *time.Time        `json:"-"`
	CreatedAt   time.Time         `json:"createdAt"`
	UpdatedAt   time.Time         `json:"updatedAt"`
}

type NarrationEpisode struct {
	ID         string    `json:"id" gorm:"primaryKey;size:36"`
	ProjectID  string    `json:"projectId" gorm:"index;size:36;not null"`
	UserID     string    `json:"-" gorm:"index;size:36;not null"`
	Title      string    `json:"title" gorm:"size:160"`
	SortOrder  int       `json:"sortOrder" gorm:"not null;default:0"`
	FileName   string    `json:"fileName" gorm:"size:255"`
	Revision   int64     `json:"revision" gorm:"not null"`
	DurationMs int64     `json:"durationMs"`
	SRT        string    `json:"-" gorm:"type:text"`
	StateJSON  string    `json:"-" gorm:"type:text"`
	Released   bool      `json:"released" gorm:"not null;default:false"`
	CreatedAt  time.Time `json:"createdAt"`
	UpdatedAt  time.Time `json:"updatedAt"`
}

type NarrationAssetBatch struct {
	ID           string     `json:"id" gorm:"primaryKey;size:36"`
	ProjectID    string     `json:"projectId" gorm:"uniqueIndex:idx_narration_batch_request;index;size:36"`
	RequestKey   string     `json:"-" gorm:"uniqueIndex:idx_narration_batch_request;size:80"`
	RequestHash  string     `json:"-"`
	Status       string     `json:"status" gorm:"index;size:24"`
	Mode         string     `json:"mode"`
	Concurrency  int        `json:"concurrency"`
	SettingsJSON string     `json:"-" gorm:"type:text"`
	CreatedAt    time.Time  `json:"createdAt"`
	FinishedAt   *time.Time `json:"finishedAt,omitempty"`
}

// Jobs persist explicit production authorization separately from provider tasks.
// A slot is unique for one episode revision and target; retry advances Attempt.
type NarrationJob struct {
	BatchID         string    `json:"batchId,omitempty" gorm:"index;size:36;not null;default:''"`
	TargetLabel     string    `json:"targetLabel,omitempty" gorm:"-"`
	Wait            string    `json:"wait,omitempty" gorm:"-"`
	ParentID        string    `json:"parentId,omitempty"`
	AssetVersion    int64     `json:"-"`
	AssetName       string    `json:"name,omitempty"`
	CancelRequested bool      `json:"-" gorm:"not null;default:false"`
	ID              string    `json:"id" gorm:"primaryKey;size:36"`
	ProjectID       string    `json:"projectId" gorm:"index;size:36"`
	EpisodeID       string    `json:"episodeId" gorm:"index;size:36"`
	SlotKey         string    `json:"-" gorm:"size:64;uniqueIndex"`
	Revision        int64     `json:"revision"`
	Kind            string    `json:"kind" gorm:"size:16"`
	TargetID        string    `json:"targetId,omitempty" gorm:"size:80"`
	Status          string    `json:"status" gorm:"size:24;index"`
	Attempt         int       `json:"attempt"`
	Regenerate      bool      `json:"regenerate" gorm:"not null;default:false"`
	TaskID          string    `json:"taskId,omitempty" gorm:"size:36"`
	Error           string    `json:"error,omitempty" gorm:"type:text"`
	RequestJSON     string    `json:"-" gorm:"type:text"`
	CreatedAt       time.Time `json:"createdAt"`
	UpdatedAt       time.Time `json:"updatedAt"`
}

// Revisions preserve the exact input and selected media used by earlier tasks.
type NarrationRevision struct {
	ID        string `gorm:"primaryKey;size:36"`
	EpisodeID string `gorm:"size:36;uniqueIndex:idx_narration_revision,priority:1"`
	Revision  int64  `gorm:"uniqueIndex:idx_narration_revision,priority:2"`
	SRT       string `gorm:"type:text"`
	StateJSON string `gorm:"type:text"`
	CreatedAt time.Time
}

// NarrationPromptExport keeps the exact text and target selection outside the paid task queue.
type NarrationPromptExport struct {
	ID           string     `json:"id" gorm:"primaryKey;size:36"`
	UserID       string     `json:"-" gorm:"size:36;not null"`
	ProjectID    string     `json:"-" gorm:"size:36;not null;index"`
	EpisodeID    string     `json:"episodeId" gorm:"size:36;not null;index:idx_narration_exports,priority:1"`
	Kind         string     `json:"kind" gorm:"size:16;not null;index:idx_narration_exports,priority:2"`
	Revision     int64      `json:"revision"`
	Prompt       string     `json:"prompt,omitempty" gorm:"type:text;not null"`
	SnapshotJSON string     `json:"-" gorm:"type:text;not null"`
	InputHash    string     `json:"-" gorm:"size:64;not null"`
	ResultHash   string     `json:"-" gorm:"size:64"`
	CreatedAt    time.Time  `json:"createdAt" gorm:"index:idx_narration_exports,priority:3"`
	AppliedAt    *time.Time `json:"appliedAt,omitempty"`
}

type NarrationTask struct {
	ID          string    `json:"id" gorm:"primaryKey;size:36"`
	EpisodeID   string    `json:"episodeId" gorm:"index;size:36;uniqueIndex:idx_narration_request,priority:1"`
	RequestKey  string    `json:"-" gorm:"size:100;uniqueIndex:idx_narration_request,priority:2"`
	RequestHash string    `json:"-" gorm:"size:64"`
	Revision    int64     `json:"revision"`
	Kind        string    `json:"kind" gorm:"size:16"`
	TargetID    string    `json:"targetId" gorm:"size:80"`
	TaskID      string    `json:"taskId" gorm:"index;size:36"`
	Applied     bool      `json:"applied"`
	ApplyError  string    `json:"applyError,omitempty" gorm:"type:text"`
	CreatedAt   time.Time `json:"createdAt"`
}
