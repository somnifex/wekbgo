package types

import "time"

// ModelCatalogConfig is the singleton published platform catalog. Version is
// an optimistic lock; History contains previous catalogs, never the
// deployment file (which can contain secrets).
type ModelCatalogConfig struct {
	Standalone bool      `json:"-"`
	ID         uint      `gorm:"primaryKey" json:"-"`
	Version    uint64    `json:"version"`
	Overlay    JSON      `gorm:"type:jsonb" json:"overlay"`
	History    JSON      `gorm:"type:jsonb" json:"-"`
	UpdatedBy  string    `json:"updated_by"`
	UpdatedAt  time.Time `json:"updated_at"`
}
