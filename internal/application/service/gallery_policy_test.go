package service

import "testing"

func TestGalleryPolicySetting(t *testing.T) {
	for _, value := range []string{"", "{}", `{"sources":{"builtin":false},"overrides":{"system:contain.text":{"in_searchfield":true}}}`} {
		if err := validateRegistryEntry("gallery.policy", value); err != nil {
			t.Errorf("%s: %v", value, err)
		}
	}
	for _, value := range []string{"null", "[]", "{}{}", "{", `{"mode":"all"}`, `{"sources":{"builtin":"false"}}`, `{"overrides":{"builtin:page":{"invalid":true}}}`} {
		if err := validateRegistryEntry("gallery.policy", value); err == nil {
			t.Errorf("accepted %s", value)
		}
	}
}
