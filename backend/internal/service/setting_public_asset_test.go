//go:build unit

package service

import (
	"context"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

func TestPublicAssetURL_ReplacesDataURIWithStableURL(t *testing.T) {
	data := "data:image/png;base64,AAAA"
	first := PublicAssetURL(PublicAssetSiteLogo, data)

	require.Contains(t, first, "/api/v1/settings/assets/site-logo?v=")
	require.NotContains(t, first, "base64")
	require.Equal(t, first, PublicAssetURL(PublicAssetSiteLogo, data), "URL must be stable for the same value")
	require.NotEqual(t, first, PublicAssetURL(PublicAssetSiteLogo, "data:image/png;base64,BBBB"), "value change must bust cache")
}

func TestPublicAssetURL_LeavesNonDataURIsUnchanged(t *testing.T) {
	for _, value := range []string{"", "/uploads/logo.png", "https://example.com/logo.png"} {
		require.Equal(t, value, PublicAssetURL(PublicAssetSiteLogo, value))
	}
}

func TestGetPublicImageAsset_DecodesBase64DataURI(t *testing.T) {
	repo := &settingPublicRepoStub{values: map[string]string{
		SettingKeySiteLogo: "data:image/png;base64,iVBORw0KGgo=",
	}}
	svc := NewSettingService(repo, &config.Config{})

	asset, err := svc.GetPublicImageAsset(context.Background(), PublicAssetSiteLogo)
	require.NoError(t, err)
	require.Equal(t, "image/png", asset.ContentType)
	require.Equal(t, []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a}, asset.Data)
}

func TestGetPublicImageAsset_NotFound(t *testing.T) {
	repo := &settingPublicRepoStub{values: map[string]string{
		SettingKeySiteLogo: "https://example.com/logo.png",
	}}
	svc := NewSettingService(repo, &config.Config{})

	_, err := svc.GetPublicImageAsset(context.Background(), PublicAssetSiteLogo)
	require.ErrorIs(t, err, ErrPublicAssetNotFound)

	_, err = svc.GetPublicImageAsset(context.Background(), "unknown")
	require.ErrorIs(t, err, ErrPublicAssetNotFound)
}
