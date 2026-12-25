package types

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"log"
	"github.com/google/uuid"
	"github.com/somnifex/wekbgo/internal/utils"
	"gorm.io/gorm"
	"maps"
	"time"
)

type ModelChannel struct {
	ID            string            `gorm:"primaryKey" json:"id" yaml:"id"`
	Name          string            `json:"name" yaml:"name"`
	Provider      string            `json:"provider" yaml:"provider"`
	Source        ModelSource       `json:"source" yaml:"source"`
	BaseURL       string            `json:"base_url" yaml:"base_url"`
	InterfaceType string            `json:"interface_type" yaml:"interface_type"`
	ExtraConfig   map[string]string `gorm:"serializer:json" json:"extra_config,omitempty" yaml:"extra_config"`
	Secrets       ChannelSecrets    `gorm:"type:text" json:"-" yaml:",inline"`
	Status        string            `json:"status" yaml:"status"`
	IsBuiltin     bool              `json:"is_builtin" yaml:"-"`
	ManagedBy     string            `json:"-" yaml:"-"`
	CreatedAt     time.Time         `json:"created_at" yaml:"-"`
	UpdatedAt     time.Time         `json:"updated_at" yaml:"-"`
	DeletedAt     gorm.DeletedAt    `json:"-" yaml:"-"`
	ModelCount    int64             `gorm:"->;-:migration" json:"model_count" yaml:"-"`
}

func (c *ModelChannel) BeforeCreate(*gorm.DB) error {
	if c.ID == "" {
		c.ID = uuid.NewString()
	}
	return nil
}

type ChannelSecrets struct {
	APIKey        string            `json:"api_key" yaml:"api_key"`
	AppSecret     string            `json:"app_secret" yaml:"app_secret"`
	CustomHeaders map[string]string `json:"custom_headers" yaml:"custom_headers"`
}

func (s ChannelSecrets) Value() (driver.Value, error) {
	if s.APIKey == "" && s.AppSecret == "" && len(s.CustomHeaders) == 0 {
		return "", nil
	}
	key := utils.GetAESKey()
	if key == nil {
		return nil, utils.ErrEncryptedDataMissingKey
	}
	data, err := json.Marshal(s)
	if err != nil {
		return nil, err
	}
	return utils.EncryptAESGCM(string(data), key)
}
func (s *ChannelSecrets) Scan(value any) error {
	var raw string
	switch v := value.(type) {
	case nil:
		return nil
	case string:
		raw = v
	case []byte:
		raw = string(v)
	default:
		return fmt.Errorf("invalid channel credentials %T", value)
	}
	if raw == "" {
		*s = ChannelSecrets{}
		return nil
	}
	plain, ok := utils.DecryptStoredSecretLenient(raw)
	if !ok {
		log.Printf("[crypto] model channel secrets: decrypt failed (SYSTEM_AES_KEY missing/rotated?), treating as unconfigured")
		*s = ChannelSecrets{}
		return nil
	}
	var out ChannelSecrets
	if err := json.Unmarshal([]byte(plain), &out); err != nil {
		return err
	}
	if plainKey, ok := utils.DecryptStoredSecretLenient(out.APIKey); ok {
		out.APIKey = plainKey
	} else {
		log.Printf("[crypto] model channel api_key: decrypt failed, treating as unconfigured")
		out.APIKey = ""
	}
	if plainSecret, ok := utils.DecryptStoredSecretLenient(out.AppSecret); ok {
		out.AppSecret = plainSecret
	} else {
		log.Printf("[crypto] model channel app_secret: decrypt failed, treating as unconfigured")
		out.AppSecret = ""
	}
	*s = out
	return nil
}

// BindChannel builds the effective runtime view without aliasing shared maps.
func (m *Model) BindChannel(c *ModelChannel) {
	m.ChannelID, m.Channel, m.Source = c.ID, c, c.Source
	p := m.Parameters.ModelOnly()
	p.BaseURL, p.Provider, p.InterfaceType = c.BaseURL, c.Provider, c.InterfaceType
	p.APIKey, p.AppSecret = c.Secrets.APIKey, c.Secrets.AppSecret
	p.CustomHeaders = maps.Clone(c.Secrets.CustomHeaders)
	extra := map[string]string{}
	maps.Copy(extra, c.ExtraConfig)
	maps.Copy(extra, p.ExtraConfig)
	p.ExtraConfig = extra
	m.Parameters = p
}
