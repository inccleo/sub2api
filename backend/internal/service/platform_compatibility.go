package service

// OpenCode Go/Zen exposes DeepSeek models under the same catalog IDs as the
// DeepSeek platform. An OpenCode account can therefore back a DeepSeek group,
// while a DeepSeek-only account still cannot serve an OpenCode group.
//
// Keep this compatibility list explicit: it changes scheduling and snapshot
// invalidation, so every addition must have a matching upstream model family.

// servedRequestPlatforms returns the request/group platforms an account on
// accountPlatform may serve.
func servedRequestPlatforms(accountPlatform string) []string {
	switch accountPlatform {
	case PlatformOpenCodeGo:
		return []string{PlatformOpenCodeGo, PlatformDeepseek}
	default:
		return []string{accountPlatform}
	}
}

// requestPlatformAccountPlatforms returns the account platforms eligible to
// serve a request for the given request/group platform.
func requestPlatformAccountPlatforms(requestPlatform string) []string {
	switch requestPlatform {
	case PlatformDeepseek:
		return []string{PlatformDeepseek, PlatformOpenCodeGo}
	default:
		return []string{requestPlatform}
	}
}

// accountServesRequestPlatform reports whether an account platform can serve a
// request whose group platform is requestPlatform.
func accountServesRequestPlatform(accountPlatform, requestPlatform string) bool {
	if accountPlatform == requestPlatform {
		return true
	}
	return accountPlatform == PlatformOpenCodeGo && requestPlatform == PlatformDeepseek
}

// listingAccountServesPlatform reports whether an account may contribute models
// to a listing for the given group/request platform. Besides request-serving
// compatibility it also honours mixed scheduling (antigravity accounts backing
// Gemini groups).
func listingAccountServesPlatform(account *Account, platform string) bool {
	if account == nil {
		return false
	}
	if platform == "" {
		return true
	}
	return accountServesRequestPlatform(account.Platform, platform) || mixedListingAccountAllowed(platform, account)
}

// listingModelVisibleForPlatform limits what a cross-platform account may
// advertise on the group's platform. OpenCode re-exports DeepSeek under the same
// catalog IDs, so only DeepSeek-family IDs belong on a DeepSeek group.
func listingModelVisibleForPlatform(account *Account, platform, model string) bool {
	if account == nil {
		return false
	}
	if platform == "" || account.Platform == platform {
		return true
	}
	if account.Platform == PlatformOpenCodeGo && platform == PlatformDeepseek {
		detected, ok := DetectModelPlatform(model)
		return ok && detected == PlatformDeepseek
	}
	return mixedListingModelAllowed(platform, model)
}
