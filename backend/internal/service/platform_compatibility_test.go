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

func TestListingVisibilityAllowsOpenCodeDeepSeekModelsOnly(t *testing.T) {
	t.Parallel()

	account := &Account{Platform: PlatformOpenCodeGo}
	require.True(t, listingAccountServesPlatform(account, PlatformDeepseek))
	require.True(t, listingModelVisibleForPlatform(account, PlatformDeepseek, "deepseek-v4-flash"))
	require.True(t, listingModelVisibleForPlatform(account, PlatformDeepseek, "deepseek/deepseek-v4-pro"))
	require.False(t, listingModelVisibleForPlatform(account, PlatformDeepseek, "grok-4.7"))
	require.False(t, listingModelVisibleForPlatform(account, PlatformDeepseek, "glm-5.3"))

	deepseek := &Account{Platform: PlatformDeepseek}
	require.False(t, listingAccountServesPlatform(deepseek, PlatformOpenCodeGo))
}

func TestGetAvailableModels_OpenCodeAccountBacksDeepSeekGroup(t *testing.T) {
	t.Parallel()

	groupID := int64(21)
	account := Account{
		ID:       1,
		Platform: PlatformOpenCodeGo,
		AccountGroups: []AccountGroup{
			{GroupID: groupID},
		},
		Credentials: map[string]any{"model_mapping": map[string]any{
			"deepseek-v4-pro":              "deepseek-v4-pro",
			"deepseek-v4-flash":            "deepseek-v4-flash",
			"deepseek-v4-flash-vision-exp": "deepseek-v4-flash-vision-exp",
			"grok-4.7":                     "grok-4.7",
			"glm-5.3":                      "glm-5.3",
		}},
	}
	repo := &modelsListAccountRepoStub{byGroup: map[int64][]Account{groupID: {account}}}
	svc := &GatewayService{accountRepo: repo}

	models := svc.GetAvailableModels(context.Background(), &groupID, PlatformDeepseek)
	require.ElementsMatch(t, []string{
		"deepseek-v4-pro",
		"deepseek-v4-flash",
		"deepseek-v4-flash-vision-exp",
	}, models)
}

func TestGetAvailableModels_OpenCodeDeepSeekDefaultsWithoutMapping(t *testing.T) {
	t.Parallel()

	groupID := int64(22)
	account := Account{
		ID:            2,
		Platform:      PlatformOpenCodeGo,
		AccountGroups: []AccountGroup{{GroupID: groupID}},
	}
	repo := &modelsListAccountRepoStub{byGroup: map[int64][]Account{groupID: {account}}}
	svc := &GatewayService{accountRepo: repo}

	models := svc.GetAvailableModels(context.Background(), &groupID, PlatformDeepseek)
	require.ElementsMatch(t, []string{
		"deepseek-v4-pro",
		"deepseek-v4-flash",
		"deepseek-v4-flash-vision-exp",
	}, models)
}
