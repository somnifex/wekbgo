package types

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Logging via stdlib `log` (with a [builtin-models] prefix) instead of the
// project's structured logger because `internal/logger` itself imports
// `internal/types`, creating an import cycle if we use it from here. The
// same constraint forces sibling files in this package (e.g. model.go's
// crypto error logs) to use stdlib log too. The prefix gives grep/Splunk
// users a stable handle even though the lines are unstructured.

// BuiltinModelManagedBy identifies rows whose lifecycle is controlled by YAML.
const BuiltinModelManagedBy = "yaml"

// BuiltinModelEntry mirrors one entry in builtin_models.yaml.
// Each entry becomes a row in the models table with is_builtin=true.
type BuiltinModelEntry struct {
	ChannelID string `yaml:"channel_id"`
	ID        string `yaml:"id"`

	Name        string          `yaml:"name"`
	Type        ModelType       `yaml:"type"`
	Source      ModelSource     `yaml:"source"`
	Description string          `yaml:"description"`
	IsDefault   bool            `yaml:"is_default"`
	Status      ModelStatus     `yaml:"status"`
	Parameters  ModelParameters `yaml:"parameters"`
}

type builtinModelsFile struct {
	Channels      []ModelChannel      `yaml:"model_channels"`
	BuiltinModels []BuiltinModelEntry `yaml:"builtin_models"`
}

// builtinModelEnvPattern matches ${NAME} placeholders. Mirrors the pattern in
// internal/config/config.go so YAML interpolation behaves identically to the
// main config.yaml flow.
var builtinModelEnvPattern = regexp.MustCompile(`\${([^}]+)}`)

// interpolateBuiltinModelEnv substitutes ${NAME} occurrences with the
// corresponding os.Getenv value. Unset vars are left as the literal ${NAME}
// so misconfiguration surfaces visibly in downstream provider calls instead
// of failing silently with an empty token.
func interpolateBuiltinModelEnv(s string) string {
	return builtinModelEnvPattern.ReplaceAllStringFunc(s, func(m string) string {
		name := m[2 : len(m)-1]
		if v := os.Getenv(name); v != "" {
			return v
		}
		return m
	})
}

// LoadBuiltinModelsConfig applies a complete YAML snapshot in one transaction.
// Missing or unreadable files and parse errors leave the database untouched.
// Validation and database errors abort the entire update, including default
// changes and removal of undeclared models. Only an explicit empty model list
// retires all YAML-managed models. Manual overrides retain ownership.
func LoadBuiltinModelsConfig(ctx context.Context, db *gorm.DB, configDir string) error {
	path := os.Getenv("BUILTIN_MODELS_CONFIG")
	if path == "" {
		path = filepath.Join(configDir, "builtin_models.yaml")
	}

	// Treat "missing", "is a directory", and other non-regular-file cases the
	// same way. Docker bind-mounting a non-existent source file silently
	// substitutes a directory; we don't want that to spam WARN logs.
	info, statErr := os.Stat(path)
	if statErr != nil || !info.Mode().IsRegular() {
		log.Printf("[builtin-models] config not present at %s; skipping", path)
		return nil
	}

	raw, err := os.ReadFile(path)
	if err != nil {
		log.Printf("[builtin-models] WARN: read config %s failed: %v; skipping", path, err)
		return nil
	}

	expanded := interpolateBuiltinModelEnv(string(raw))

	var file builtinModelsFile
	if err := yaml.Unmarshal([]byte(expanded), &file); err != nil {
		log.Printf("[builtin-models] WARN: parse config %s failed: %v; skipping reconcile", path, err)
		return nil
	}

	if file.BuiltinModels == nil {
		return fmt.Errorf("builtin_models must be a list (use [] to retire all YAML-managed models)")
	}
	channels := map[string]*ModelChannel{}
	channelIDs := make([]string, 0, len(file.Channels))
	for i := range file.Channels {
		c := &file.Channels[i]
		if c.ID == "" || len(c.ID) > 64 || c.Name == "" || c.Provider == "" || channels[c.ID] != nil {
			return fmt.Errorf("invalid builtin channel %d", i)
		}
		if c.Source == "" {
			c.Source = ModelSourceRemote
		}
		if c.Status == "" {
			c.Status = "active"
		}
		c.IsBuiltin = true
		c.ManagedBy = BuiltinModelManagedBy
		if ValidateBuiltinChannel != nil {
			if err := ValidateBuiltinChannel(c); err != nil {
				return err
			}
		}
		channels[c.ID] = c
		channelIDs = append(channelIDs, c.ID)
	}
	modelIDs := make([]string, 0, len(file.BuiltinModels))
	seen := make(map[string]bool, len(file.BuiltinModels))
	for i := range file.BuiltinModels {
		e := &file.BuiltinModels[i]
		if err := validateBuiltinModelEntry(e, i); err != nil {
			return err
		}
		if seen[e.ID] {
			return fmt.Errorf("duplicate builtin model ID %q", e.ID)
		}
		if channels[e.ChannelID] == nil {
			return fmt.Errorf("missing channel for builtin model %s", e.ID)
		}
		seen[e.ID] = true
		modelIDs = append(modelIDs, e.ID)
	}
	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		savedChannels := make(map[string]*ModelChannel, len(file.Channels))
		for i := range file.Channels {
			c := &file.Channels[i]
			var existingCh ModelChannel
			lookupErr := tx.Unscoped().Select("id", "managed_by", "is_builtin").Where("id = ?", c.ID).First(&existingCh).Error
			if lookupErr == nil && existingCh.ManagedBy != BuiltinModelManagedBy {
				log.Printf("[builtin-models] preserving runtime channel override: id=%s", c.ID)
			} else if lookupErr != nil && lookupErr != gorm.ErrRecordNotFound {
				return lookupErr
			} else {
				if err := tx.Clauses(clause.OnConflict{
					Columns: []clause.Column{{Name: "id"}},
					DoUpdates: clause.AssignmentColumns([]string{
						"name", "source", "provider", "base_url", "interface_type",
						"extra_config", "secrets", "status", "is_builtin", "managed_by", "updated_at", "deleted_at",
					}),
				}).Create(c).Error; err != nil {
					return err
				}
			}
			var saved ModelChannel
			if err := tx.Where("id = ? AND is_builtin = ?", c.ID, true).First(&saved).Error; err != nil {
				return err
			}
			savedChannels[c.ID] = &saved
		}

		applied := 0
		for i := range file.BuiltinModels {
			e := &file.BuiltinModels[i]
			// A system-admin edit clears managed_by to claim the row as a runtime
			// override. Preserve that explicit override on subsequent starts rather
			// than reclaiming and overwriting it from YAML. Unscoped is required so
			// a manually managed soft-deleted collision is not resurrected either.
			var existing Model
			lookupErr := tx.Unscoped().
				Select("id", "managed_by").
				Where("id = ?", e.ID).
				First(&existing).Error
			if lookupErr == nil && existing.ManagedBy != BuiltinModelManagedBy {
				log.Printf("[builtin-models] preserving runtime override: id=%s", e.ID)
				continue
			}
			if lookupErr != nil && lookupErr != gorm.ErrRecordNotFound {
				return fmt.Errorf("inspect builtin model %q: %w", e.ID, lookupErr)
			}

			m := e.toModel()
			channel := savedChannels[e.ChannelID]
			if BindBuiltinModel != nil {
				if err := BindBuiltinModel(channel, &m); err != nil {
					return fmt.Errorf("bind builtin model %q: %w", e.ID, err)
				}
			} else {
				m.BindChannel(channel)
			}

			// The default is unique per type, including manually managed models.
			if m.IsDefault {
				if err := tx.
					Model(&Model{}).
					Where("type = ? AND id <> ? AND is_default = ?",
						m.Type, m.ID, true).
					Update("is_default", false).Error; err != nil {
					return fmt.Errorf("clear previous default for %s: %w", m.Type, err)
				}
			}

			res := tx.Clauses(clause.OnConflict{
				Columns: []clause.Column{{Name: "id"}},
				DoUpdates: clause.AssignmentColumns([]string{
					"name", "type", "source", "description", "channel_id",
					"parameters", "is_default", "status", "is_builtin",
					"managed_by", "deleted_at", "updated_at",
				}),
			}).Omit("Channel").Create(&m)
			if res.Error != nil {
				return fmt.Errorf("save builtin model %q: %w", e.ID, res.Error)
			}
			applied++
		}

		pruned, err := pruneOrphanYAMLManagedModels(ctx, tx, modelIDs)
		if err != nil {
			return fmt.Errorf("prune builtin models: %w", err)
		}
		prunedChannels, err := pruneOrphanYAMLManagedChannels(ctx, tx, channelIDs)
		if err != nil {
			return fmt.Errorf("prune builtin channels: %w", err)
		}
		log.Printf("[builtin-models] applied: %d upserted, %d pruned, %d channels pruned from %s", applied, pruned, prunedChannels, path)
		return nil
	})
}

func pruneOrphanYAMLManagedChannels(ctx context.Context, db *gorm.DB, keepIDs []string) (int64, error) {
	q := db.WithContext(ctx).
		Where("managed_by = ?", BuiltinModelManagedBy).
		Where("NOT EXISTS (SELECT 1 FROM models WHERE models.channel_id = model_channels.id AND models.deleted_at IS NULL)")
	if len(keepIDs) > 0 {
		q = q.Where("id NOT IN ?", keepIDs)
	}
	res := q.Delete(&ModelChannel{})
	return res.RowsAffected, res.Error
}

// pruneOrphanYAMLManagedModels soft-deletes only YAML-owned models absent from the validated list.
func pruneOrphanYAMLManagedModels(ctx context.Context, db *gorm.DB, keepIDs []string) (int64, error) {
	q := db.WithContext(ctx).
		Where("managed_by = ?", BuiltinModelManagedBy)
	if len(keepIDs) > 0 {
		q = q.Where("id NOT IN ?", keepIDs)
	}
	res := q.Delete(&Model{})
	return res.RowsAffected, res.Error
}

var validBuiltinModelTypes = map[ModelType]struct{}{
	ModelTypeKnowledgeQA: {},
	ModelTypeEmbedding:   {},
	ModelTypeRerank:      {},
	ModelTypeVLLM:        {},
	ModelTypeASR:         {},
}

// validBuiltinModelStatuses is the set of statuses the loader accepts.
// Empty is allowed and is normalized to ModelStatusActive in toModel().
var validBuiltinModelStatuses = map[ModelStatus]struct{}{
	ModelStatusActive: {},
}

// Startup wires the same channel and model checks used by the API without
// importing the service package into types.
var ValidateBuiltinChannel func(*ModelChannel) error
var BindBuiltinModel func(*ModelChannel, *Model) error

func validateBuiltinModelEntry(e *BuiltinModelEntry, index int) error {
	if strings.TrimSpace(e.ID) == "" {
		return fmt.Errorf("entry %d has empty id", index)
	}
	if len(e.ID) > ModelIDMaxLen {
		return fmt.Errorf("entry %d id %q exceeds %d-char DB limit (got %d)",
			index, e.ID, ModelIDMaxLen, len(e.ID))
	}
	if e.Type == "" {
		return fmt.Errorf("entry %d (%s) missing required field 'type'", index, e.ID)
	}
	if _, ok := validBuiltinModelTypes[e.Type]; !ok {
		return fmt.Errorf(
			"entry %d (%s) has unknown type %q (expected one of: KnowledgeQA, Embedding, Rerank, VLLM, ASR)",
			index, e.ID, e.Type)
	}
	if e.Status != "" {
		if _, ok := validBuiltinModelStatuses[e.Status]; !ok {
			return fmt.Errorf(
				"entry %d (%s) has unknown status %q (expected: active or empty)",
				index, e.ID, e.Status)
		}
	}
	if strings.TrimSpace(e.Name) == "" {
		return fmt.Errorf("entry %d (%s) missing model name", index, e.ID)
	}
	return nil
}

func (e *BuiltinModelEntry) toModel() Model {
	source := e.Source
	if source == "" {
		source = ModelSourceRemote
	}
	status := e.Status
	if status == "" {
		status = ModelStatusActive
	}
	return Model{
		ID: e.ID,

		Name:        e.Name,
		Type:        e.Type,
		Source:      source,
		Description: e.Description,
		Parameters:  e.Parameters,
		IsDefault:   e.IsDefault,
		IsBuiltin:   true,
		ManagedBy:   BuiltinModelManagedBy,
		Status:      status,
	}
}
