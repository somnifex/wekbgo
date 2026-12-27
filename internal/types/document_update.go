package types

import "time"

const TypeDocumentDetection = "document:detect"

type DocumentDetection struct {
	Mode           string     `json:"mode" enums:"off,quick,deep" binding:"required"`
	Threshold      *int       `json:"threshold" minimum:"1" maximum:"100"`
	BatchID        string     `json:"batch_id"`
	ItemID         string     `json:"item_id"`
	KnowledgeIDs   []string   `json:"knowledge_ids"`
	Folder         *string    `json:"folder"`
	From           *time.Time `json:"from"`
	To             *time.Time `json:"to"`
	TargetID       string     `json:"target_id"`
	TargetRevision string     `json:"target_revision"`
	Note           string     `json:"note"`
}

type UpdateFilter struct {
	Status       string     `form:"status"`
	Mode         string     `form:"mode"`
	Kind         string     `form:"kind"`
	Query        string     `form:"q"`
	Folder       string     `form:"folder"`
	Extension    string     `form:"extension"`
	Actor        string     `form:"actor"`
	Processor    string     `form:"processor"`
	BatchID      string     `form:"batch_id"`
	Min          *float64   `form:"min" binding:"omitempty,gte=0,lte=100"`
	Max          *float64   `form:"max" binding:"omitempty,gte=0,lte=100"`
	From         *time.Time `form:"from"`
	To           *time.Time `form:"to"`
	DetectedFrom *time.Time `form:"detected_from"`
	DetectedTo   *time.Time `form:"detected_to"`
	Page         int        `form:"page" binding:"min=0,max=1000000"`
	Size         int        `form:"size" binding:"min=0,max=100"`
}

type UpdateSelection struct {
	SourceID       string `json:"source_id"`
	SourceRevision string `json:"source_revision"`
	ID             string `json:"id"`
	Revision       int    `json:"revision"`
	TargetID       string `json:"target_id"`
	TargetRevision string `json:"target_revision"`
	Note           string `json:"note"`
}

type UpdateDecision struct {
	Action string            `json:"action" enums:"retry,cancel,merge,keep,ignore,redetect" binding:"required"`
	Items  []UpdateSelection `json:"items" binding:"required,min=1,max=100"`
}

type DocumentBlock struct {
	SourceNumber int     `json:"source_number"`
	TargetNumber int     `json:"target_number"`
	Source       string  `json:"source"`
	Target       string  `json:"target"`
	Similarity   float64 `json:"similarity"`
}

type DocumentVersion struct {
	KnowledgeID     string    `json:"knowledge_id" gorm:"primaryKey"`
	KnowledgeBaseID string    `json:"knowledge_base_id"`
	VersionNumber   int       `json:"version_number" gorm:"primaryKey;autoIncrement:false"`
	FileName        string    `json:"file_name"`
	FilePath        string    `json:"-"`
	FileSize        int64     `json:"file_size"`
	Snapshot        []byte    `json:"-"`
	SourceID        string    `json:"source_id"`
	Note            string    `json:"note"`
	CreatedBy       string    `json:"created_by"`
	CreatedAt       time.Time `json:"created_at"`
}

func (DocumentVersion) TableName() string { return "knowledge_versions" }
