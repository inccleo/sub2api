package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAccountServesRequestPlatformOpenCodeDeepSeek(t *testing.T) {
	t.Parallel()

	require.True(t, accountServesRequestPlatform(PlatformOpenCodeGo, PlatformDeepseek))
	require.True(t, accountServesRequestPlatform(PlatformOpenCodeGo, PlatformOpenCodeGo))
	require.True(t, accountServesRequestPlatform(PlatformDeepseek, PlatformDeepseek))
	require.False(t, accountServesRequestPlatform(PlatformDeepseek, PlatformOpenCodeGo))
	require.False(t, accountServesRequestPlatform(PlatformOpenCodeGo, PlatformKimi))
}

func TestRequestPlatformAccountPlatforms(t *testing.T) {
	t.Parallel()

	require.Equal(t, []string{PlatformDeepseek, PlatformOpenCodeGo}, requestPlatformAccountPlatforms(PlatformDeepseek))
	require.Equal(t, []string{PlatformOpenCodeGo}, requestPlatformAccountPlatforms(PlatformOpenCodeGo))
	require.Equal(t, []string{PlatformKimi}, requestPlatformAccountPlatforms(PlatformKimi))
}

func TestServedRequestPlatforms(t *testing.T) {
	t.Parallel()

	require.Equal(t, []string{PlatformOpenCodeGo, PlatformDeepseek}, servedRequestPlatforms(PlatformOpenCodeGo))
	require.Equal(t, []string{PlatformDeepseek}, servedRequestPlatforms(PlatformDeepseek))
	require.Equal(t, []string{PlatformKimi}, servedRequestPlatforms(PlatformKimi))
}

func TestOpenAIEligibilityAllowsOpenCodeOnDeepSeekOnly(t *testing.T) {
	t.Parallel()

	groupID := int64(1)
	account := &Account{
		ID:          1,
		Platform:    PlatformOpenCodeGo,
		Type:        AccountTypeAPIKey,
		Status:      StatusActive,
		Schedulable: true,
		GroupIDs:    []int64{groupID},
		Credentials: map[string]any{"api_key": "sk-test"},
	}
	require.NotEqual(t,
		"platform_mismatch",
		openAICompatibleAccountEligibilityFailureReasonBeforeProfit(
			context.Background(), account, &groupID, PlatformDeepseek, "", false, ""),
	)

	deepseek := *account
	deepseek.Platform = PlatformDeepseek
	require.Equal(t,
		"platform_mismatch",
		openAICompatibleAccountEligibilityFailureReasonBeforeProfit(
			context.Background(), &deepseek, &groupID, PlatformOpenCodeGo, "", false, ""),
	)
}
