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

func TestOpenCodeDeepSeekSchedulingAndDiagnosisRespectCompositeScope(t *testing.T) {
	t.Parallel()

	groupID := int64(23)
	const model = "deepseek-v4-pro"
	account := compositePoolTestAccount(30, PlatformOpenCodeGo, groupID, 0, map[string]any{model: model})
	service := &OpenAIGatewayService{accountRepo: schedulerTestOpenAIAccountRepo{accounts: []Account{account}}}
	ctx := context.Background()
	pool := WithCompositeCandidatePlatforms(ctx, []string{PlatformDeepseek, PlatformOpenCodeGo})
	for _, scenario := range []struct {
		name    string
		ctx     context.Context
		allowed bool
	}{
		{"ordinary group", ctx, true},
		{"explicit pool member", pool, true},
		{"outside pool", WithCompositeCandidatePlatforms(ctx, []string{PlatformDeepseek}), false},
		{"denied member", WithCompositePoolDeniedPlatforms(pool, []string{PlatformOpenCodeGo}), false},
		{"pinned target", WithResolvedTargetPlatform(pool, PlatformDeepseek), false},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			require.Equal(t, scenario.allowed, openAISchedulingPlatformMatchesAccount(scenario.ctx, &account, PlatformDeepseek))
			accounts, err := service.listSchedulableAccounts(scenario.ctx, &groupID, PlatformDeepseek)
			require.NoError(t, err)
			if scenario.allowed {
				require.Len(t, accounts, 1)
				require.Equal(t, account.ID, accounts[0].ID)
			} else {
				require.Empty(t, accounts)
			}
			diagnosis := service.DiagnoseModelAvailabilityForPlatform(scenario.ctx, &groupID, model, PlatformDeepseek)
			require.Equal(t, scenario.allowed, diagnosis.HasModelSupport)
		})
	}
}

func TestPlazaOpenCodeDeepSeekChannelModels(t *testing.T) {
	t.Parallel()

	group := &Group{ID: 24, Platform: PlatformDeepseek}
	accounts := []Account{compositePoolTestAccount(31, PlatformOpenCodeGo, group.ID, 0, map[string]any{
		"deepseek-v4-pro": "deepseek-v4-pro",
		"grok-4.7":        "grok-4.7",
	})}
	// Exercise the public alias and price lookup through the same catalog used by both plaza views.
	price := 1e-6
	channel := &Channel{
		Status: StatusActive, RestrictModels: true, BillingModelSource: BillingModelSourceRequested,
		ModelMapping: map[string]map[string]string{PlatformDeepseek: {"alias": "deepseek-v4-pro"}},
		ModelPricing: []ChannelModelPricing{{
			Platform: PlatformDeepseek, Models: []string{"alias", "grok-4.7", "deepseek-v4-flash"},
			BillingMode: BillingModeToken, InputPrice: &price, OutputPrice: &price,
		}},
	}
	svc := &ModelPlazaService{}
	models := svc.pricedGroupModels(t.Context(), group, []*Channel{channel}, accounts, nil, make(plazaDefaultPrices))
	require.Len(t, models, 1)
	require.Equal(t, "alias", models[0].Name)
	require.Equal(t, PlatformDeepseek, models[0].Platform)
	require.Equal(t, price, *models[0].Pricing.InputPrice)

	// Wildcard mappings must also be scoped to the group's model family.
	wildcard := compositePoolTestAccount(32, PlatformOpenCodeGo, group.ID, 0, map[string]any{"deepseek-*": "deepseek-*", "grok-*": "grok-*"})
	catalog := plazaAccountModels(group, []Account{wildcard}, nil)
	require.True(t, catalog.allows(group, plazaModelKey{PlatformDeepseek, "deepseek-v4-pro"}))
	require.False(t, catalog.allows(group, plazaModelKey{PlatformDeepseek, "grok-4.7"}))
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
