import type { GroupPlatform } from '@/types'

// An OpenCode Go/Zen account aggregates DeepSeek models under the same catalog
// IDs, so it can back a DeepSeek group. The reverse is not supported.
const COMPATIBLE_GROUP_PLATFORMS: Partial<Record<string, GroupPlatform[]>> = {
  opencode_go: ['deepseek']
}

export function groupPlatformsForAccountPlatform(accountPlatform: string): GroupPlatform[] {
  return [accountPlatform as GroupPlatform, ...(COMPATIBLE_GROUP_PLATFORMS[accountPlatform] ?? [])]
}

export function isGroupPlatformCompatible(accountPlatform: string, groupPlatform: GroupPlatform): boolean {
  return groupPlatform === 'composite' || groupPlatformsForAccountPlatform(accountPlatform).includes(groupPlatform)
}
