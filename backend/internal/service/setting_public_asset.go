package service

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	neturl "net/url"
	"strings"
)

// Public image settings that are stored as data URIs but should be exposed to
// browsers as cacheable asset URLs instead of inflating the injected HTML.
const (
	PublicAssetSiteLogo      = "site-logo"
	PublicAssetSupportQRCode = "support-qr-code"
)

// ErrPublicAssetNotFound is returned when a requested public image setting does
// not exist or no longer holds a data URI image.
var ErrPublicAssetNotFound = errors.New("public asset not found")

// PublicImageAsset is a decoded public image ready to be served over HTTP.
type PublicImageAsset struct {
	ContentType string
	Data        []byte
}

// PublicAssetURL converts a data URI image setting into a stable, cacheable
// asset URL. Non data URI values (empty, relative paths, absolute URLs) are
// returned unchanged so existing deployments keep working.
func PublicAssetURL(name, raw string) string {
	trimmed := strings.TrimSpace(raw)
	if !strings.HasPrefix(strings.ToLower(trimmed), "data:image/") {
		return raw
	}
	sum := sha256.Sum256([]byte(trimmed))
	return "/api/v1/settings/assets/" + name + "?v=" + hex.EncodeToString(sum[:8])
}

// GetPublicImageAsset returns the decoded bytes for a supported public image
// setting, or ErrPublicAssetNotFound when it is unset or not a data URI image.
func (s *SettingService) GetPublicImageAsset(ctx context.Context, name string) (*PublicImageAsset, error) {
	var key string
	switch name {
	case PublicAssetSiteLogo:
		key = SettingKeySiteLogo
	case PublicAssetSupportQRCode:
		key = SettingEnterpriseQRCodeURL
	default:
		return nil, ErrPublicAssetNotFound
	}

	values, err := s.settingRepo.GetMultiple(ctx, []string{key})
	if err != nil {
		return nil, err
	}

	contentType, data, ok := decodeDataImageURI(values[key])
	if !ok {
		return nil, ErrPublicAssetNotFound
	}
	return &PublicImageAsset{ContentType: contentType, Data: data}, nil
}

func decodeDataImageURI(raw string) (string, []byte, bool) {
	trimmed := strings.TrimSpace(raw)
	if !strings.HasPrefix(strings.ToLower(trimmed), "data:") {
		return "", nil, false
	}
	comma := strings.IndexByte(trimmed, ',')
	if comma < 0 {
		return "", nil, false
	}

	meta := trimmed[len("data:"):comma]
	payload := trimmed[comma+1:]
	parts := strings.Split(meta, ";")
	contentType := strings.ToLower(strings.TrimSpace(parts[0]))
	if !strings.HasPrefix(contentType, "image/") {
		return "", nil, false
	}

	isBase64 := false
	for _, part := range parts[1:] {
		if strings.EqualFold(strings.TrimSpace(part), "base64") {
			isBase64 = true
			break
		}
	}

	if isBase64 {
		decoded, err := base64.StdEncoding.DecodeString(payload)
		if err != nil {
			return "", nil, false
		}
		return contentType, decoded, true
	}

	decoded, err := neturl.PathUnescape(payload)
	if err != nil {
		return "", nil, false
	}
	return contentType, []byte(decoded), true
}
