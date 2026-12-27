package runtime

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/somnifex/wekbgo/internal/models"
	"github.com/somnifex/wekbgo/internal/models/catalog"
)

// LegacyCatalog reconstructs the pre-upgrade defaults in isolation. Neither
// the migration file nor deployment models are registered on the live runtime.
func LegacyCatalog(path, configDir string) (*Runtime, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var file struct {
		Version   int                           `json:"version"`
		Providers map[string][]models.ModelSpec `json:"providers"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, err
	}
	if file.Version != 1 {
		return nil, fmt.Errorf("unsupported legacy catalog version %d", file.Version)
	}
	rt := New()
	for id, entries := range file.Providers {
		if v, ok := rt.Get(id); ok {
			rt.Register(v.Definition, entries...)
		}
	}
	if configDir == "" {
		return rt, nil
	}
	deployment, dir, err := readDeployment(configDir, true)
	if err != nil {
		return nil, err
	}
	if deployment != nil {
		if err := rt.Reload(deployment, dir); err != nil {
			return nil, err
		}
	}
	return rt, nil
}

// ExpandCatalog retains only IDs explicitly present in an administrator revision.
// The old overlay compiler preserves omitted values, explicit false and typed IDs.
func (rt *Runtime) ExpandCatalog(raw []byte) ([]byte, error) {
	legacy, err := rt.WithOverlay(raw, "")
	if err != nil {
		return nil, err
	}
	var doc struct {
		Providers map[string]map[string]json.RawMessage `json:"providers"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	for id, fields := range doc.Providers {
		provider, ok := legacy.Get(id)
		if !ok {
			return nil, fmt.Errorf("missing provider %s", id)
		}
		var entries []models.ModelSpec
		if v := fields["models"]; v != nil {
			if err := json.Unmarshal(v, &entries); err != nil {
				return nil, err
			}
		}
		var patches map[string]json.RawMessage
		if v := fields["model_overrides"]; v != nil {
			if err := json.Unmarshal(v, &patches); err != nil {
				return nil, err
			}
		}
		for key := range patches {
			entries = append(entries, models.ModelSpec{ID: key})
		}
		kept := []models.ModelSpec{}
		for _, m := range provider.Models() {
			if m.ID == "" {
				continue
			}
			for _, entry := range entries {
				if strings.EqualFold(entry.ID, m.ID) && (entry.Type == "" || catalog.EntryType(entry.Type) == catalog.EntryType(m.Type)) {
					kept = append(kept, m)
					break
				}
			}
		}
		delete(fields, "model_overrides")
		if len(entries) > 0 {
			fields["models"], err = json.Marshal(kept)
			if err != nil {
				return nil, err
			}
		}
	}
	return json.Marshal(doc)
}
