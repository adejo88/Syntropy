package fleet

import (
	"encoding/json"

	"github.com/salanium/syntropy/services/api/internal/privacy"
)

var brandingURLKeys = []string{"logo_url", "banner_url", "background_url", "website_url", "facebook_url", "instagram_url", "tiktok_url", "x_url", "terms_url"}

func sanitizeBrandingJSON(raw json.RawMessage) (json.RawMessage, error) {
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	for _, k := range brandingURLKeys {
		v, ok := m[k]
		if !ok || v == nil {
			continue
		}
		s, ok := v.(string)
		if !ok {
			delete(m, k)
			continue
		}
		if IsPublicMediaURL(s) {
			m[k] = s
			continue
		}
		clean, err := privacy.SanitizePublicURL(s)
		if err != nil {
			return nil, err
		}
		if clean == "" {
			m[k] = nil
		} else {
			m[k] = clean
		}
	}
	return json.Marshal(m)
}
